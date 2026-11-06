package admin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"time"

	"cloud.google.com/go/firestore"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/jassg-to/e-vinha/backend/internal/audit"
	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

// HTTPError carries an HTTP status code alongside an error message.
type HTTPError struct {
	Code    int
	Message string
}

func (e *HTTPError) Error() string {
	return fmt.Sprintf("%d: %s", e.Code, e.Message)
}

var (
	validGestao      = map[string]bool{"delegador": true, "admin": true}
	validAlmoco      = map[string]bool{"voluntario": true}
	validAtendimento = map[string]bool{"voluntario": true, "atendente": true}
	validMembros     = map[string]bool{"voluntario": true, "secretario": true}
)

// Service holds the Firestore client and implements admin business logic.
type Service struct {
	fs *firestore.Client
}

// NewService creates a new Service.
func NewService(fs *firestore.Client) *Service {
	return &Service{fs: fs}
}

// pessoaSnapshot é a projeção mínima de pessoas/{id} que o pacote admin
// precisa ler dentro de transações e listagens — nome, papéis, uids e o
// marcador de tombstone. Cópia local do reader (pessoas.snapToPessoa não é
// exportado — mesmo precedente de duplicação de pessoasmerge, R1-B3).
type pessoaSnapshot struct {
	id         string
	nome       string
	roles      map[string]string
	uids       []string
	mergedInto string
	// versao é o UpdateTime do doc em µs Unix (D10, realtime-painel-admin):
	// timestamp de commit do Firestore, monótono por documento.
	versao int64
}

func readPessoaSnapshot(snap *firestore.DocumentSnapshot) pessoaSnapshot {
	data := snap.Data()
	ps := pessoaSnapshot{id: snap.Ref.ID, roles: map[string]string{}, versao: snap.UpdateTime.UnixMicro()}
	if v, ok := data["name"].(string); ok {
		ps.nome = v
	}
	if v, ok := data["roles"].(map[string]interface{}); ok {
		for k, val := range v {
			if s, ok := val.(string); ok {
				ps.roles[k] = s
			}
		}
	}
	if v, ok := data["uids"].([]interface{}); ok {
		for _, u := range v {
			if s, ok := u.(string); ok {
				ps.uids = append(ps.uids, s)
			}
		}
	}
	if v, ok := data["mergedInto"].(string); ok {
		ps.mergedInto = v
	}
	return ps
}

// resolverECurar roda DENTRO de uma tx já aberta pelo chamador e resolve a
// identidade viva de um login, curando o que estiver obsoleto — compartilhada
// por SyncUser (login) e ReresolveSessao (re-resolução sob demanda), D3.
// Toda leitura vem antes de toda escrita (regra da tx Go).
//
// Três consertos, todos condicionais e todos na MESMA tx do chamador:
//  1. Ponteiro obsoleto — pessoaId leva a tombstone → tx.Update(users/{uid}, pessoaId = canônico).
//  2. Vínculo ausente — uid ∉ pessoas/{canônico}.uids → tx.Update(pessoas/{id}, uids ∪ {uid}).
//     Não é detalhe: ponteiro certo + login fora de uids é o edge case em que o
//     backend autoriza mas a rule de pessoas (uid in resource.data.uids) nega
//     a leitura — a pessoa fica presa com um ponteiro "correto".
//  3. Audit — se (1) ou (2) escreveu, um audit.Data(...) na mesma tx (AD-002).
//
// Nada obsoleto ⇒ zero escritas, zero audit. Cadeia que não termina em
// registro vivo ⇒ curou=false, out=nil, sem erro: cada chamador decide (o
// login cria Pessoa nova, a re-resolução responde 409).
//
// SessaoDoc.LastLoginAt sai com o valor LIDO de users/{uid}, NUNCA now — os
// dois chamadores querem coisas diferentes (SyncUser sobrescreve com now
// depois; ReresolveSessao devolve como veio) e o helper não pode escolher por
// eles (R1-W3): se carimbasse now, /auth/reresolve responderia um
// lastLoginAt que não está no banco.
func (s *Service) resolverECurar(ctx context.Context, tx *firestore.Transaction, uid string, existing *UserDoc) (out *SessaoDoc, curou bool, err error) {
	canonicalID, pessoaSnap, err := pessoas.ResolveChain(func(id string) (*firestore.DocumentSnapshot, error) {
		return tx.Get(s.fs.Collection(pessoas.Collection).Doc(id))
	}, existing.PessoaID)
	if err != nil {
		if errors.Is(err, pessoas.ErrPessoaNaoEncontrada) || errors.Is(err, pessoas.ErrCadeiaCorrompida) {
			return nil, false, nil
		}
		return nil, false, err
	}

	ps := readPessoaSnapshot(pessoaSnap)
	ponteiroObsoleto := canonicalID != existing.PessoaID
	vinculoAusente := true
	for _, u := range ps.uids {
		if u == uid {
			vinculoAusente = false
			break
		}
	}

	if !ponteiroObsoleto && !vinculoAusente {
		return &SessaoDoc{UID: uid, PessoaID: canonicalID, Nome: ps.nome, Roles: ps.roles, CreatedAt: existing.CreatedAt, LastLoginAt: existing.LastLoginAt}, false, nil
	}

	now := time.Now().UTC()
	if ponteiroObsoleto {
		if err := tx.Update(s.fs.Collection("users").Doc(uid), []firestore.Update{
			{Path: "pessoaId", Value: canonicalID},
		}); err != nil {
			return nil, false, err
		}
	}
	if vinculoAusente {
		if err := tx.Update(pessoaSnap.Ref, []firestore.Update{
			{Path: "uids", Value: append(append([]string{}, ps.uids...), uid)},
			{Path: "updatedAt", Value: now},
		}); err != nil {
			return nil, false, err
		}
	}

	action := fmt.Sprintf("reconciliação de login: pessoa %q (origem %s) curada — ponteiro=%v vínculo=%v",
		ps.nome, existing.PessoaID, ponteiroObsoleto, vinculoAusente)
	if err := tx.Create(s.fs.Collection(audit.Collection).NewDoc(),
		audit.Data(canonicalID, ps.nome, "pessoa", canonicalID, action)); err != nil {
		return nil, false, err
	}

	return &SessaoDoc{UID: uid, PessoaID: canonicalID, Nome: ps.nome, Roles: ps.roles, CreatedAt: existing.CreatedAt, LastLoginAt: existing.LastLoginAt}, true, nil
}

// SyncUser cria ou atualiza users/{uid} e garante que ele está vinculado a uma
// Pessoa (D1) — nunca existe login sem Pessoa. Quatro caminhos, todos na
// mesma tx (idempotente por uid — duas chamadas concorrentes para o mesmo
// uid inexistente colidem na mesma tx Firestore, Riscos §2):
//
//   - uid inédito: cria pessoas/{novo} + users/{uid} apontando pra ela.
//     Bootstrap gestao:"admin" se a coleção users está vazia (BR-AUTH-008).
//   - uid existente, pessoaId válido e vivo: resolverECurar garante o
//     vínculo (D3.2) e lastLoginAt é atualizado.
//   - uid existente, pessoaId válido mas tombstone (o bug que a P6 fecha):
//     resolverECurar segue a cadeia até o registro vivo, cura o ponteiro e o
//     vínculo, na mesma tx (D4).
//   - uid existente, pessoaId ausente ou cadeia sem registro vivo: CURA
//     criando Pessoa nova com roles:{} — o caminho de login cura, o de
//     autorização nega (Architect Riscos §3).
func (s *Service) SyncUser(ctx context.Context, uid, displayName, email, photoURL string) (*SessaoDoc, error) {
	var out *SessaoDoc

	err := s.fs.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		userRef := s.fs.Collection("users").Doc(uid)
		userSnap, err := tx.Get(userRef)
		if err != nil && status.Code(err) != codes.NotFound {
			return err
		}
		now := time.Now().UTC()

		if status.Code(err) == codes.NotFound {
			// uid inédito — checar bootstrap ANTES de qualquer escrita (regra
			// de tx do Firestore Go: toda leitura precede toda escrita).
			colSnap, err := tx.Documents(s.fs.Collection("users")).GetAll()
			if err != nil {
				return err
			}
			roles := map[string]string{}
			if len(colSnap) == 0 {
				roles["gestao"] = "admin"
			}

			pessoaRef := s.fs.Collection(pessoas.Collection).NewDoc()
			novaPessoa := &pessoas.Pessoa{
				ID:        pessoaRef.ID,
				Name:      displayName,
				NameFold:  pessoas.FoldName(displayName),
				Nicknames: []string{},
				UIDs:      []string{uid},
				Roles:     roles,
				CreatedAt: now,
				CreatedBy: pessoaRef.ID,
				UpdatedAt: now,
			}
			if err := tx.Create(pessoaRef, pessoas.PessoaData(novaPessoa)); err != nil {
				return err
			}
			if err := tx.Set(userRef, map[string]interface{}{
				"uid":         uid,
				"displayName": displayName,
				"email":       email,
				"photoURL":    photoURL,
				"pessoaId":    pessoaRef.ID,
				"createdAt":   now,
				"lastLoginAt": now,
			}); err != nil {
				return err
			}
			out = &SessaoDoc{UID: uid, PessoaID: pessoaRef.ID, Nome: novaPessoa.Name, Roles: roles, CreatedAt: now, LastLoginAt: now}
			return nil
		}

		existing := snapToUserDoc(userSnap)
		if existing.PessoaID != "" {
			// D4: resolverECurar atravessa a cadeia — cobre tanto o caso vivo
			// (comum) quanto o tombstone (o bug que a P6 fecha), na mesma tx.
			curado, _, rerr := s.resolverECurar(ctx, tx, uid, existing)
			if rerr != nil {
				return rerr
			}
			if curado != nil {
				if err := tx.Update(userRef, []firestore.Update{{Path: "lastLoginAt", Value: now}}); err != nil {
					return err
				}
				curado.LastLoginAt = now // R1-W3: SyncUser é quem carimba, não o helper
				out = curado
				return nil
			}
			// Cadeia sem registro vivo (pessoaId órfão/corrompido) → cura abaixo.
		}

		// pessoaId ausente ou órfão: cura criando Pessoa nova com roles:{},
		// nome vindo do displayName do login (mesmo padrão do desvínculo, D6).
		pessoaRef := s.fs.Collection(pessoas.Collection).NewDoc()
		novaPessoa := &pessoas.Pessoa{
			ID:        pessoaRef.ID,
			Name:      existing.DisplayName,
			NameFold:  pessoas.FoldName(existing.DisplayName),
			Nicknames: []string{},
			UIDs:      []string{uid},
			Roles:     map[string]string{},
			CreatedAt: now,
			CreatedBy: pessoaRef.ID,
			UpdatedAt: now,
		}
		if err := tx.Create(pessoaRef, pessoas.PessoaData(novaPessoa)); err != nil {
			return err
		}
		if err := tx.Update(userRef, []firestore.Update{
			{Path: "pessoaId", Value: pessoaRef.ID},
			{Path: "lastLoginAt", Value: now},
		}); err != nil {
			return err
		}
		out = &SessaoDoc{UID: uid, PessoaID: pessoaRef.ID, Nome: novaPessoa.Name, Roles: novaPessoa.Roles, CreatedAt: existing.CreatedAt, LastLoginAt: now}
		return nil
	})

	if err != nil {
		return nil, err
	}
	return out, nil
}

// pessoasRefBatchSize é o tamanho de lote para o fatiamento de fs.GetAll
// (R3, realtime-painel-admin): o Client.GetAll manda todos os refs num único
// BatchGetDocuments sem fatiar sozinho, então o fatiamento é a nossa proteção
// contra um request grande demais. Com N ≤ 50 logins (AD-005) isso é um lote só.
const pessoasRefBatchSize = 100

// listarPessoasUsuario monta a lista de PessoaUsuario SEM checar permissão —
// quem chama decide o gate (ListUsers aplica o de hoje; o hub do stream
// recalcula sem gate próprio, D3/D6). Lê users inteira, agrupa por pessoaId e
// busca só as pessoas apontadas por ≥1 login via fs.GetAll (D6): a leitura
// cai de ~N + catálogo inteiro para ~2N por recálculo, importante porque o
// hub recalcula a cada conexão/rotação. Pula ponteiro para doc inexistente
// (!snap.Exists()) ou tombstone (mergedInto). Ordem por Nome, desempatando
// por PessoaID (R1-N1: sort.Slice é instável, e duas pessoas de mesmo nome
// trocariam de lugar a cada push).
func (s *Service) listarPessoasUsuario(ctx context.Context) ([]*PessoaUsuario, error) {
	userSnaps, err := s.fs.Collection("users").Documents(ctx).GetAll()
	if err != nil {
		return nil, err
	}
	loginsByPessoa := map[string][]LoginInfo{}
	var pessoaIDs []string
	seen := map[string]bool{}
	for _, snap := range userSnaps {
		u := snapToUserDoc(snap)
		if u.PessoaID == "" {
			continue
		}
		loginsByPessoa[u.PessoaID] = append(loginsByPessoa[u.PessoaID], LoginInfo{
			UID: u.UID, DisplayName: u.DisplayName, Email: u.Email, PhotoURL: u.PhotoURL,
			CreatedAt: u.CreatedAt, LastLoginAt: u.LastLoginAt,
		})
		if !seen[u.PessoaID] {
			seen[u.PessoaID] = true
			pessoaIDs = append(pessoaIDs, u.PessoaID)
		}
	}

	result := make([]*PessoaUsuario, 0, len(pessoaIDs))
	for start := 0; start < len(pessoaIDs); start += pessoasRefBatchSize {
		end := start + pessoasRefBatchSize
		if end > len(pessoaIDs) {
			end = len(pessoaIDs)
		}
		refs := make([]*firestore.DocumentRef, 0, end-start)
		for _, id := range pessoaIDs[start:end] {
			refs = append(refs, s.fs.Collection(pessoas.Collection).Doc(id))
		}
		snaps, err := s.fs.GetAll(ctx, refs)
		if err != nil {
			return nil, err
		}
		for _, snap := range snaps {
			if !snap.Exists() {
				continue
			}
			ps := readPessoaSnapshot(snap)
			if ps.mergedInto != "" {
				continue
			}
			result = append(result, &PessoaUsuario{
				PessoaID: ps.id, Nome: ps.nome, Roles: ps.roles,
				Logins: loginsByPessoa[ps.id], Versao: ps.versao,
			})
		}
	}

	sort.SliceStable(result, func(i, j int) bool {
		if result[i].Nome != result[j].Nome {
			return result[i].Nome < result[j].Nome
		}
		return result[i].PessoaID < result[j].PessoaID
	})
	return result, nil
}

// ListUsers devolve PessoaUsuario[] agrupado por pessoa — uma linha por
// pessoa com os logins vinculados dentro, deixando explícito que os papéis
// editados ali valem para todos eles. Tombstones (mergedInto preenchido)
// ficam fora, assim como Pessoas do catálogo sem nenhum login vinculado
// (não são "usuários"). Requires roles.gestao presente (qualquer valor).
func (s *Service) ListUsers(ctx context.Context, callerRoles map[string]string) ([]*PessoaUsuario, error) {
	if _, ok := callerRoles["gestao"]; !ok {
		return nil, &HTTPError{Code: http.StatusForbidden, Message: "acesso negado"}
	}
	return s.listarPessoasUsuario(ctx)
}

// loginsForPessoa lista os logins (users/{uid}) vinculados a uma Pessoa —
// igualdade single-field em pessoaId, sem índice composto.
func (s *Service) loginsForPessoa(ctx context.Context, pessoaID string) ([]LoginInfo, error) {
	snaps, err := s.fs.Collection("users").Where("pessoaId", "==", pessoaID).Documents(ctx).GetAll()
	if err != nil {
		return nil, err
	}
	logins := make([]LoginInfo, 0, len(snaps))
	for _, snap := range snaps {
		u := snapToUserDoc(snap)
		logins = append(logins, LoginInfo{
			UID: u.UID, DisplayName: u.DisplayName, Email: u.Email, PhotoURL: u.PhotoURL,
			CreatedAt: u.CreatedAt, LastLoginAt: u.LastLoginAt,
		})
	}
	return logins, nil
}

// pessoaUsuarioFromID monta a resposta PessoaUsuario para uma pessoa —
// pessoas/{id} + os logins vinculados a ela. Leitura simples (não-tx), usada
// depois que uma mutação já commitou, ou quando o payload não pede mutação.
func (s *Service) pessoaUsuarioFromID(ctx context.Context, pessoaID string) (*PessoaUsuario, error) {
	snap, err := s.fs.Collection(pessoas.Collection).Doc(pessoaID).Get(ctx)
	if err != nil {
		return nil, err
	}
	ps := readPessoaSnapshot(snap)
	logins, err := s.loginsForPessoa(ctx, pessoaID)
	if err != nil {
		return nil, err
	}
	return &PessoaUsuario{PessoaID: ps.id, Nome: ps.nome, Roles: ps.roles, Logins: logins, Versao: ps.versao}, nil
}

// parseRoleValue interprets a json.RawMessage role field:
// - empty (key absent) → present=false, no-op
// - "null" (explicit JSON null) → present=true, value=nil (remove)
// - `"voluntario"` etc. → present=true, value=&string (set)
func parseRoleValue(raw json.RawMessage) (present bool, value *string, err error) {
	if len(raw) == 0 {
		return false, nil, nil
	}
	if string(raw) == "null" {
		return true, nil, nil
	}
	var s string
	if err = json.Unmarshal(raw, &s); err != nil {
		return true, nil, err
	}
	return true, &s, nil
}

// PatchRoles atualiza os papéis de uma Pessoa (D1 — fonte única; a mudança
// vale, estruturalmente, para todos os logins vinculados a ela). Regras de
// permissão preservadas, reancoradas na pessoa:
//   - ator precisa de roles.gestao presente (qualquer valor)
//   - mexer em roles.gestao de terceiros exige roles.gestao == "admin"
//   - exceção: auto-rebaixamento (pr.PessoaID == pessoaID, gestao → null) é
//     permitido em qualquer nível
//   - delegador só mexe em almoco/atendimento/membros que ele próprio possui
//
// Proteção do último admin (D7) conta PESSOAS com roles.gestao=="admin" **e**
// len(uids) > 0 — tombstones e pessoas sem login vinculado não contam: uma
// pessoa-admin sem ninguém capaz de logar como ela deixaria o sistema
// adminless com a proteção "satisfeita". Mutação + audit na mesma tx (AD-002).
func (s *Service) PatchRoles(ctx context.Context, pr pessoas.Principal, pessoaID string, payload RolesPayload) (*PessoaUsuario, error) {
	callerGestao, hasGestao := pr.Roles["gestao"]
	if !hasGestao {
		return nil, &HTTPError{Code: http.StatusForbidden, Message: "acesso negado"}
	}

	gestaoPresent, gestaoValue, err := parseRoleValue(payload.Gestao)
	if err != nil {
		return nil, &HTTPError{Code: http.StatusBadRequest, Message: "valor inválido para roles.gestao"}
	}
	almocoPresent, almocoValue, err := parseRoleValue(payload.Almoco)
	if err != nil {
		return nil, &HTTPError{Code: http.StatusBadRequest, Message: "valor inválido para roles.almoco"}
	}
	atendimentoPresent, atendimentoValue, err := parseRoleValue(payload.Atendimento)
	if err != nil {
		return nil, &HTTPError{Code: http.StatusBadRequest, Message: "valor inválido para roles.atendimento"}
	}
	membrosPresent, membrosValue, err := parseRoleValue(payload.Membros)
	if err != nil {
		return nil, &HTTPError{Code: http.StatusBadRequest, Message: "valor inválido para roles.membros"}
	}

	if gestaoPresent && gestaoValue != nil {
		if !validGestao[*gestaoValue] {
			return nil, &HTTPError{Code: http.StatusBadRequest, Message: fmt.Sprintf("valor inválido para roles.gestao: %q", *gestaoValue)}
		}
	}
	if almocoPresent && almocoValue != nil {
		if !validAlmoco[*almocoValue] {
			return nil, &HTTPError{Code: http.StatusBadRequest, Message: fmt.Sprintf("valor inválido para roles.almoco: %q", *almocoValue)}
		}
	}
	if atendimentoPresent && atendimentoValue != nil {
		if !validAtendimento[*atendimentoValue] {
			return nil, &HTTPError{Code: http.StatusBadRequest, Message: fmt.Sprintf("valor inválido para roles.atendimento: %q", *atendimentoValue)}
		}
	}
	if membrosPresent && membrosValue != nil {
		if !validMembros[*membrosValue] {
			return nil, &HTTPError{Code: http.StatusBadRequest, Message: fmt.Sprintf("valor inválido para roles.membros: %q", *membrosValue)}
		}
	}

	if gestaoPresent {
		selfDemote := pr.PessoaID == pessoaID && gestaoValue == nil
		if callerGestao != "admin" && !selfDemote {
			return nil, &HTTPError{Code: http.StatusForbidden, Message: "apenas admin pode alterar roles.gestao"}
		}
	}
	if callerGestao == "delegador" {
		if almocoPresent {
			if _, ok := pr.Roles["almoco"]; !ok {
				return nil, &HTTPError{Code: http.StatusForbidden, Message: "delegador não possui roles.almoco"}
			}
		}
		if atendimentoPresent {
			if _, ok := pr.Roles["atendimento"]; !ok {
				return nil, &HTTPError{Code: http.StatusForbidden, Message: "delegador não possui roles.atendimento"}
			}
		}
		if membrosPresent {
			if _, ok := pr.Roles["membros"]; !ok {
				return nil, &HTTPError{Code: http.StatusForbidden, Message: "delegador não possui roles.membros"}
			}
		}
	}

	if !gestaoPresent && !almocoPresent && !atendimentoPresent && !membrosPresent {
		return s.pessoaUsuarioFromID(ctx, pessoaID)
	}

	err = s.fs.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		pessoaRef := s.fs.Collection(pessoas.Collection).Doc(pessoaID)
		snap, err := tx.Get(pessoaRef)
		if err != nil {
			return err
		}
		target := readPessoaSnapshot(snap)
		if target.mergedInto != "" {
			return &HTTPError{Code: http.StatusBadRequest, Message: "pessoa não encontrada"}
		}

		// Last-admin protection: if demoting the target out of "admin", confirm
		// another admin (pessoa com login vinculado) remains. Leitura ANTES de
		// qualquer escrita (regra de tx do Firestore Go).
		if gestaoPresent && target.roles["gestao"] == "admin" {
			newIsAdmin := gestaoValue != nil && *gestaoValue == "admin"
			if !newIsAdmin {
				adminSnaps, err := tx.Documents(
					s.fs.Collection(pessoas.Collection).Where("roles.gestao", "==", "admin"),
				).GetAll()
				if err != nil {
					return err
				}
				otherAdmins := 0
				for _, as := range adminSnaps {
					if as.Ref.ID == pessoaID {
						continue
					}
					other := readPessoaSnapshot(as)
					if other.mergedInto != "" || len(other.uids) == 0 {
						continue
					}
					otherAdmins++
				}
				if otherAdmins == 0 {
					return &HTTPError{Code: http.StatusConflict, Message: "não é possível remover o último admin"}
				}
			}
		}

		updates := []firestore.Update{}
		auditActions := []string{}

		if gestaoPresent {
			old := target.roles["gestao"]
			if old == "" {
				old = "null"
			}
			if gestaoValue == nil {
				updates = append(updates, firestore.Update{Path: "roles.gestao", Value: firestore.Delete})
				auditActions = append(auditActions, fmt.Sprintf("roles.gestao: %s → null", old))
			} else {
				updates = append(updates, firestore.Update{Path: "roles.gestao", Value: *gestaoValue})
				auditActions = append(auditActions, fmt.Sprintf("roles.gestao: %s → %s", old, *gestaoValue))
			}
		}
		if almocoPresent {
			old := target.roles["almoco"]
			if old == "" {
				old = "null"
			}
			if almocoValue == nil {
				updates = append(updates, firestore.Update{Path: "roles.almoco", Value: firestore.Delete})
				auditActions = append(auditActions, fmt.Sprintf("roles.almoco: %s → null", old))
			} else {
				updates = append(updates, firestore.Update{Path: "roles.almoco", Value: *almocoValue})
				auditActions = append(auditActions, fmt.Sprintf("roles.almoco: %s → %s", old, *almocoValue))
			}
		}
		if atendimentoPresent {
			old := target.roles["atendimento"]
			if old == "" {
				old = "null"
			}
			if atendimentoValue == nil {
				updates = append(updates, firestore.Update{Path: "roles.atendimento", Value: firestore.Delete})
				auditActions = append(auditActions, fmt.Sprintf("roles.atendimento: %s → null", old))
			} else {
				updates = append(updates, firestore.Update{Path: "roles.atendimento", Value: *atendimentoValue})
				auditActions = append(auditActions, fmt.Sprintf("roles.atendimento: %s → %s", old, *atendimentoValue))
			}
		}
		if membrosPresent {
			old := target.roles["membros"]
			if old == "" {
				old = "null"
			}
			if membrosValue == nil {
				updates = append(updates, firestore.Update{Path: "roles.membros", Value: firestore.Delete})
				auditActions = append(auditActions, fmt.Sprintf("roles.membros: %s → null", old))
			} else {
				updates = append(updates, firestore.Update{Path: "roles.membros", Value: *membrosValue})
				auditActions = append(auditActions, fmt.Sprintf("roles.membros: %s → %s", old, *membrosValue))
			}
		}

		if err := tx.Update(pessoaRef, updates); err != nil {
			return err
		}
		for _, action := range auditActions {
			if err := tx.Create(s.fs.Collection(audit.Collection).NewDoc(), audit.Data(pr.PessoaID, pr.Nome, "pessoa", pessoaID, action)); err != nil {
				return err
			}
		}
		return nil
	})

	if err != nil {
		return nil, err
	}
	return s.pessoaUsuarioFromID(ctx, pessoaID)
}

// GetAudit returns audit entries filtered by actorPessoaId or targetId.
// Requires roles.gestao == "admin".
func (s *Service) GetAudit(ctx context.Context, callerRoles map[string]string, actorPessoaID, targetID string) ([]*AuditEntry, error) {
	if callerRoles["gestao"] != "admin" {
		return nil, &HTTPError{Code: http.StatusForbidden, Message: "acesso negado"}
	}

	q := s.fs.Collection(audit.Collection).OrderBy("timestamp", firestore.Desc)

	if actorPessoaID != "" {
		q = s.fs.Collection(audit.Collection).
			Where("actorPessoaId", "==", actorPessoaID).
			OrderBy("timestamp", firestore.Desc)
	} else if targetID != "" {
		q = s.fs.Collection(audit.Collection).
			Where("targetId", "==", targetID).
			OrderBy("timestamp", firestore.Desc)
	}

	snaps, err := q.Documents(ctx).GetAll()
	if err != nil {
		return nil, err
	}

	entries := make([]*AuditEntry, 0, len(snaps))
	for _, snap := range snaps {
		e := &AuditEntry{ID: snap.Ref.ID}
		snap.DataTo(e)
		entries = append(entries, e)
	}
	return entries, nil
}

// snapToUserDoc converts a Firestore DocumentSnapshot to a UserDoc.
func snapToUserDoc(snap *firestore.DocumentSnapshot) *UserDoc {
	doc := &UserDoc{UID: snap.Ref.ID}
	data := snap.Data()

	if v, ok := data["displayName"].(string); ok {
		doc.DisplayName = v
	}
	if v, ok := data["email"].(string); ok {
		doc.Email = v
	}
	if v, ok := data["photoURL"].(string); ok {
		doc.PhotoURL = v
	}
	if v, ok := data["pessoaId"].(string); ok {
		doc.PessoaID = v
	}
	if v, ok := data["createdAt"].(time.Time); ok {
		doc.CreatedAt = v
	}
	if v, ok := data["lastLoginAt"].(time.Time); ok {
		doc.LastLoginAt = v
	}
	return doc
}
