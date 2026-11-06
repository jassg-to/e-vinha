package admin

import (
	"context"
	"net/http"
	"time"

	"cloud.google.com/go/firestore"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/jassg-to/e-vinha/backend/internal/audit"
	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
	"github.com/jassg-to/e-vinha/backend/internal/pessoasmerge"
)

// VincularLogin anexa um login existente a uma Pessoa do catálogo (D4:
// "vincular é mesclar"). Resolve a Pessoa atual do login (duplicate) e delega
// ao pessoasmerge.Merge com target = pessoaID de destino — herdando de graça
// tombstone, repointing de reservas/agendamentos/membros/users (Step 18) e
// reconciliação em 3 rodadas. A união de roles (D5) e o repoint de
// users/{uid}.pessoaId acontecem dentro do próprio Merge; VincularLogin não
// abre transação própria e não grava audit separado — transações não
// aninham, e o audit é o do merge (AD-002 satisfeito lá dentro, R1-W1).
//
// Pré-checks fora de transação, antes de delegar: gate gestao=="admin" (mais
// restrito que requireCatalogo, Analyst — a união pode conceder gestao a um
// login que não o tinha), tombstone e login já pertencente à pessoa.
//
// Herda o 403 de podeConcluir quando os dois lados têm Membro e o ator não é
// secretario — comportamento documentado da consolidação de filiação
// (Architect D4), não bug.
func (s *Service) VincularLogin(ctx context.Context, pr pessoas.Principal, uid, pessoaID string) (*PessoaUsuario, error) {
	if pr.Roles["gestao"] != "admin" {
		return nil, &HTTPError{Code: http.StatusForbidden, Message: "apenas admin pode vincular logins"}
	}
	if pessoaID == "" {
		return nil, &HTTPError{Code: http.StatusBadRequest, Message: "informe pessoaId"}
	}

	userSnap, err := s.fs.Collection("users").Doc(uid).Get(ctx)
	if err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, &HTTPError{Code: http.StatusBadRequest, Message: "pessoa não encontrada"}
		}
		return nil, err
	}
	existing := snapToUserDoc(userSnap)
	if existing.PessoaID == "" {
		return nil, &HTTPError{Code: http.StatusBadRequest, Message: "pessoa não encontrada"}
	}
	if existing.PessoaID == pessoaID {
		return nil, &HTTPError{Code: http.StatusConflict, Message: "login já pertence a esta pessoa"}
	}

	targetSnap, err := s.fs.Collection(pessoas.Collection).Doc(pessoaID).Get(ctx)
	if err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, &HTTPError{Code: http.StatusBadRequest, Message: "pessoa não encontrada"}
		}
		return nil, err
	}
	if readPessoaSnapshot(targetSnap).mergedInto != "" {
		return nil, &HTTPError{Code: http.StatusBadRequest, Message: "pessoa mesclada não pode receber vínculo"}
	}

	mergeSvc := pessoasmerge.NewService(s.fs)
	payload := pessoasmerge.MergePessoasPayload{
		TargetID:    pessoaID,
		DuplicateID: existing.PessoaID,
		// A pessoa do catálogo é a identidade canônica; a pessoa do login
		// nasceu automaticamente do displayName do Google — manter o lado do
		// login trocaria o cadastro curado pelo nome cru do provedor (D4).
		Name:    pessoasmerge.OrigemTarget,
		Contact: pessoasmerge.OrigemTarget,
		// TelefoneMembro (harden R1-B2): sem isto, resolveOrigem devolve 400
		// "seletor de origem inválido" — mas SÓ quando ambos os lados têm
		// Membro, então o compilador não pega e um vínculo comum continua
		// funcionando até o dia em que colide com um login que também tem
		// filiação. Mesma justificativa de Endereco: o cadastro curado do
		// catálogo vence o nascido automaticamente do login.
		Endereco:       pessoasmerge.OrigemTarget,
		TelefoneMembro: pessoasmerge.OrigemTarget,
		AutorizaImagem: pessoasmerge.OrigemTarget,
	}
	result, err := mergeSvc.Merge(ctx, pr, payload)
	if err != nil {
		return nil, convertMergeError(err)
	}
	return s.pessoaUsuarioFromID(ctx, result.ResolvedTargetID)
}

// convertMergeError traduz *pessoasmerge.HTTPError para *admin.HTTPError —
// mesmo Code/Message, tipo local — porque writeServiceError faz type
// assertion em *admin.HTTPError, e VincularLogin delega ao merge de outro
// pacote (D4).
func convertMergeError(err error) error {
	if he, ok := err.(*pessoasmerge.HTTPError); ok {
		return &HTTPError{Code: he.Code, Message: he.Message}
	}
	return err
}

// DesvincularLogin devolve um login à condição de identidade separada e sem
// acesso (D6). Como sempre haverá pessoaId, o login que sai não pode ficar
// órfão: a mesma tx remove o uid de pessoas/{antiga}.uids, cria
// pessoas/{nova} com roles:{} (nome vindo do displayName do login), reaponta
// users/{uid}.pessoaId para ela e grava o audit. O usuário cai na tela de
// espera (BR-AUTH-010) até que alguém lhe conceda acesso de novo. Registros
// criados antes seguem apontando a pessoa antiga — autoria é histórica
// (Analyst), nada é reescrito.
//
// Proteção do último admin (D7) vale aqui também: rejeita 409 se este for o
// último login vinculado de uma pessoa-admin e não sobrar nenhuma outra
// pessoa-admin com login — senão a pessoa continua "admin" mas ninguém
// consegue logar como ela, deixando o sistema adminless com a proteção
// "satisfeita".
func (s *Service) DesvincularLogin(ctx context.Context, pr pessoas.Principal, uid string) (*PessoaUsuario, error) {
	if pr.Roles["gestao"] != "admin" {
		return nil, &HTTPError{Code: http.StatusForbidden, Message: "apenas admin pode vincular logins"}
	}

	var novaPessoaID string
	err := s.fs.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		userRef := s.fs.Collection("users").Doc(uid)
		userSnap, err := tx.Get(userRef)
		if err != nil {
			return err
		}
		existing := snapToUserDoc(userSnap)
		if existing.PessoaID == "" {
			return &HTTPError{Code: http.StatusBadRequest, Message: "pessoa não encontrada"}
		}

		antigaRef := s.fs.Collection(pessoas.Collection).Doc(existing.PessoaID)
		antigaSnap, err := tx.Get(antigaRef)
		if err != nil {
			return err
		}
		antiga := readPessoaSnapshot(antigaSnap)

		// Última-admin: leitura ANTES de qualquer escrita (regra de tx do
		// Firestore Go). Só precisa da query de admins quando este é o único
		// login da pessoa E ela é admin — senão a pessoa segue com outro
		// login vinculado e continua contando como admin normalmente.
		ultimoLoginDeAdmin := antiga.roles["gestao"] == "admin" && len(antiga.uids) == 1
		var adminSnaps []*firestore.DocumentSnapshot
		if ultimoLoginDeAdmin {
			adminSnaps, err = tx.Documents(
				s.fs.Collection(pessoas.Collection).Where("roles.gestao", "==", "admin"),
			).GetAll()
			if err != nil {
				return err
			}
			otherAdmins := 0
			for _, as := range adminSnaps {
				if as.Ref.ID == antiga.id {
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

		remainingUIDs := make([]string, 0, len(antiga.uids))
		for _, u := range antiga.uids {
			if u != uid {
				remainingUIDs = append(remainingUIDs, u)
			}
		}
		if err := tx.Update(antigaRef, []firestore.Update{{Path: "uids", Value: remainingUIDs}}); err != nil {
			return err
		}

		novaRef := s.fs.Collection(pessoas.Collection).NewDoc()
		now := time.Now().UTC()
		novaPessoa := &pessoas.Pessoa{
			ID:        novaRef.ID,
			Name:      existing.DisplayName,
			NameFold:  pessoas.FoldName(existing.DisplayName),
			Nicknames: []string{},
			UIDs:      []string{uid},
			Roles:     map[string]string{},
			CreatedAt: now,
			CreatedBy: novaRef.ID,
			UpdatedAt: now,
		}
		if err := tx.Create(novaRef, pessoas.PessoaData(novaPessoa)); err != nil {
			return err
		}
		if err := tx.Update(userRef, []firestore.Update{{Path: "pessoaId", Value: novaRef.ID}}); err != nil {
			return err
		}
		if err := tx.Create(s.fs.Collection(audit.Collection).NewDoc(),
			audit.Data(pr.PessoaID, pr.Nome, "pessoa", novaRef.ID, "login desvinculado: "+existing.DisplayName)); err != nil {
			return err
		}

		novaPessoaID = novaRef.ID
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.pessoaUsuarioFromID(ctx, novaPessoaID)
}
