package membros

import (
	"context"
	"encoding/json"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata" // embute zoneinfo: LoadLocation("America/Toronto") falha em container distroless sem isto

	"cloud.google.com/go/firestore"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/jassg-to/e-vinha/backend/internal/audit"
	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

const (
	dateLayout      = "2006-01-02"
	torontoTimezone = "America/Toronto"

	PapelSecretario  = "secretario"
	orfaoPlaceholder = "(pessoa não encontrada)"
)

// MsgMembroDuplicado é a mensagem do 409 quando a pessoa já tem registro de
// membro — exportada para o importador (executor_membros.go, Architect.md
// §D13) reconhecer a colisão por comparação de mensagem, o mesmo padrão de
// almoco.MsgPessoaDuplicadaNoEvento/almoco.MsgReservaSemItem.
const MsgMembroDuplicado = "esta pessoa já possui registro de membro"

// Service detém o cliente Firestore e implementa a regra de negócio do módulo
// Membros. now é injetável para testar a virada de ano sem relógio real
// (Architect decisão 4).
type Service struct {
	fs  *firestore.Client
	now func() time.Time
}

// NewService cria um novo Service com o relógio real.
func NewService(fs *firestore.Client) *Service {
	return &Service{fs: fs, now: time.Now}
}

// requireMembros garante roles.membros presente (qualquer valor) antes de qualquer I/O.
func requireMembros(callerRoles map[string]string) error {
	if _, ok := callerRoles["membros"]; !ok {
		return &HTTPError{Code: http.StatusForbidden, Message: "acesso negado"}
	}
	return nil
}

// requireSecretario garante roles.membros == "secretario" antes de qualquer I/O
// (edição e exclusão — BR-MBR-008).
func requireSecretario(callerRoles map[string]string) error {
	if callerRoles["membros"] != PapelSecretario {
		return &HTTPError{Code: http.StatusForbidden, Message: "acesso negado"}
	}
	return nil
}

// nowToronto devolve o instante atual (injetado via s.now) convertido para
// America/Toronto. Todos os "hoje" do módulo passam por aqui (Architect Riscos §1).
func (s *Service) nowToronto() (time.Time, error) {
	loc, err := time.LoadLocation(torontoTimezone)
	if err != nil {
		return time.Time{}, err
	}
	return s.now().In(loc), nil
}

// hoje devolve a data de hoje (YYYY-MM-DD) em America/Toronto.
func (s *Service) hoje() (string, error) {
	t, err := s.nowToronto()
	if err != nil {
		return "", err
	}
	return t.Format(dateLayout), nil
}

// anoCorrente devolve o ano corrente em America/Toronto.
func (s *Service) anoCorrente() (int, error) {
	t, err := s.nowToronto()
	if err != nil {
		return 0, err
	}
	return t.Year(), nil
}

// validateDataISO garante que a string é uma data YYYY-MM-DD parseável.
func validateDataISO(data string) error {
	if _, err := time.Parse(dateLayout, data); err != nil {
		return &HTTPError{Code: http.StatusBadRequest, Message: "data inválida: use o formato AAAA-MM-DD"}
	}
	return nil
}

// anoDaData extrai o ano de uma data YYYY-MM-DD já validada. 0 se malformada.
func anoDaData(data string) int {
	t, err := time.Parse(dateLayout, data)
	if err != nil {
		return 0
	}
	return t.Year()
}

// validarAnoRenovacao checa os bounds de BR-MBR-004: retroativa livre até o
// ano de registro, antecipada limitada a 1 ano à frente do corrente. Função
// pura (sem I/O) para ser unit-testável sem emulator — chamada de dentro da
// transação de RegistrarRenovacao, mas o cálculo em si não toca Firestore.
func validarAnoRenovacao(ano, anoRegistro, anoCorrente int) error {
	if ano < anoRegistro || ano > anoCorrente+1 {
		return &HTTPError{Code: http.StatusBadRequest, Message: "ano de renovação fora do intervalo permitido"}
	}
	return nil
}

// renovacaoDuplicada checa se o ano já está coberto — pelo próprio ano de
// registro (BR-MBR-004: renovar o ano do registro é duplicata) ou por uma
// renovação já existente. Função pura, mesma justificativa de testabilidade.
func renovacaoDuplicada(renovacoes []Renovacao, ano, anoRegistro int) bool {
	if ano == anoRegistro {
		return true
	}
	for _, r := range renovacoes {
		if r.Ano == ano {
			return true
		}
	}
	return false
}

// resolveData valida (se fornecida) ou aplica o default de hoje, e rejeita
// datas futuras — comparação LEXICAL de strings YYYY-MM-DD contra o "hoje"
// formatado no mesmo helper (Architect Riscos §1 / Round 1 W1): nunca parse
// para time.Time em outra TZ.
func (s *Service) resolveData(raw *string) (string, error) {
	hoje, err := s.hoje()
	if err != nil {
		return "", err
	}
	if raw == nil {
		return hoje, nil
	}
	data := strings.TrimSpace(*raw)
	if err := validateDataISO(data); err != nil {
		return "", err
	}
	if data > hoje {
		return "", &HTTPError{Code: http.StatusBadRequest, Message: "data não pode ser futura"}
	}
	return data, nil
}

// toInt normaliza valores numéricos do Firestore (int64/float64) para int.
// Duplicado de almoco.toInt (mesmo precedente de duplicação aceita entre módulos).
func toInt(v interface{}) int {
	switch n := v.(type) {
	case int64:
		return int(n)
	case int:
		return n
	case float64:
		return int(n)
	}
	return 0
}

// parseNullableField interpreta um json.RawMessage com semântica de PATCH (AD-003):
//   - ausente (chave não enviada) → present=false, no-op
//   - "null" (JSON null explícito) → present=true, value=nil (limpar)
//   - `"valor"` → present=true, value=&string (setar)
//
// Cópia local do padrão de admin.parseRoleValue/atendimento.parseNullableField.
func parseNullableField(raw json.RawMessage) (present bool, value *string, err error) {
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

// pessoaInfo carrega os campos de identidade lidos por join com a Pessoa —
// nunca persistidos no doc do Membro (Architect decisão 3).
type pessoaInfo struct {
	Name      string
	Nicknames []string
	Contact   string
}

// pessoaInfoFromSnap extrai identidade de um snapshot de pessoas/{id}. snap ==
// nil tolera com placeholder em vez de derrubar a listagem/detalhe (Architect
// decisão 3 / Riscos §4) — é o resultado de ResolveChainSoft/ResolveChainBatch
// degradando (pessoaId vazio, Pessoa apagada de verdade, tombstone
// irrecuperável, cadeia estourada — F1, catalogo-pessoas-consistencia, A2).
// Um tombstone EXISTE (mergedInto preenchido); a leitura que hidrata este
// pacote nunca vê um tombstone diretamente porque ResolveChainSoft/Batch já
// atravessou a cadeia até o registro vivo ou degradou para nil.
func pessoaInfoFromSnap(snap *firestore.DocumentSnapshot) pessoaInfo {
	info := pessoaInfo{Nicknames: []string{}}
	if snap == nil || !snap.Exists() {
		info.Name = orfaoPlaceholder
		return info
	}
	data := snap.Data()
	if v, ok := data["name"].(string); ok {
		info.Name = v
	}
	if v, ok := data["contact"].(string); ok {
		info.Contact = v
	}
	if v, ok := data["nicknames"].([]interface{}); ok {
		for _, n := range v {
			if s, ok := n.(string); ok {
				info.Nicknames = append(info.Nicknames, s)
			}
		}
	}
	return info
}

// SnapToMembro converte um DocumentSnapshot em *Membro.
func SnapToMembro(snap *firestore.DocumentSnapshot) *Membro {
	m := &Membro{ID: snap.Ref.ID, Renovacoes: []Renovacao{}}
	data := snap.Data()
	if v, ok := data["pessoaId"].(string); ok {
		m.PessoaID = v
	}
	if v, ok := data["endereco"].(string); ok {
		m.Endereco = v
	}
	if v, ok := data["telefone"].(string); ok {
		m.Telefone = v
	}
	if v, ok := data["dataRegistro"].(string); ok {
		m.DataRegistro = v
	}
	if v, ok := data["renovacoes"].([]interface{}); ok {
		for _, item := range v {
			rm, ok := item.(map[string]interface{})
			if !ok {
				continue
			}
			r := Renovacao{}
			if av, ok := rm["ano"]; ok {
				r.Ano = toInt(av)
			}
			if dv, ok := rm["data"].(string); ok {
				r.Data = dv
			}
			if pv, ok := rm["registradaPor"].(string); ok {
				r.RegistradaPor = pv
			}
			m.Renovacoes = append(m.Renovacoes, r)
		}
	}
	if v, ok := data["autorizaImagem"].(bool); ok {
		m.AutorizaImagem = v
	}
	if v, ok := data["createdAt"].(time.Time); ok {
		m.CreatedAt = v
	}
	if v, ok := data["createdBy"].(string); ok {
		m.CreatedBy = v
	}
	if v, ok := data["updatedAt"].(time.Time); ok {
		m.UpdatedAt = v
	}
	return m
}

// renovacoesData converte []Renovacao para o shape de mapa persistido —
// camelCase explícito (não confia na conversão automática de struct do client).
func renovacoesData(rs []Renovacao) []map[string]interface{} {
	out := make([]map[string]interface{}, len(rs))
	for i, r := range rs {
		out[i] = map[string]interface{}{
			"ano":           r.Ano,
			"data":          r.Data,
			"registradaPor": r.RegistradaPor,
		}
	}
	return out
}

// MembroData monta o mapa persistido em membros/{id} (camelCase).
func MembroData(m *Membro) map[string]interface{} {
	return map[string]interface{}{
		"pessoaId":       m.PessoaID,
		"endereco":       m.Endereco,
		"telefone":       m.Telefone,
		"dataRegistro":   m.DataRegistro,
		"renovacoes":     renovacoesData(m.Renovacoes),
		"autorizaImagem": m.AutorizaImagem,
		"createdAt":      m.CreatedAt,
		"createdBy":      m.CreatedBy,
		"updatedAt":      m.UpdatedAt,
	}
}

// toView monta o MembroView filtrado por papel (BR-MBR-009). `endereco` e
// `telefone` (novo, feature contato-whatsapp-pessoa) dependem do papel:
// aparecem apenas quando callerRole == "secretario", regra uniforme em TODOS
// os caminhos de resposta, inclusive o 201 do criador — pendurar o campo
// novo no MESMO `if` que já filtra `endereco` é o que torna o filtro
// estrutural: nenhum caminho de resposta pode esquecê-lo.
//
// `contact` é incondicional desde a P8 (2026-08-07). O contato é lido da
// Pessoa, e `GET /pessoas?q=` já o entrega a qualquer chamador
// autenticado — o gate antigo era teatro que só produzia inconsistência
// entre os dois catálogos. A postura de cada um é deliberadamente
// diferente: Pessoas é operacional (nome e contato são dado de trabalho,
// usados para WhatsApp), Membros é restrito (`endereco`/`telefone`
// continuam secretário-only). `telefone` NÃO reabre esse problema — vive em
// membros/{id}, que `GET /pessoas` não serve e nunca serviu (Analyst.md
// §Restrição de privacidade, "por que a objeção da P8 não se aplica").
func toView(m *Membro, info pessoaInfo, callerRole string, anoCorrente int) *MembroView {
	renovacoes := make([]Renovacao, len(m.Renovacoes))
	copy(renovacoes, m.Renovacoes)
	sort.Slice(renovacoes, func(i, j int) bool { return renovacoes[i].Ano < renovacoes[j].Ano })

	anoRegistro := anoDaData(m.DataRegistro)
	emDia := anoRegistro == anoCorrente
	if !emDia {
		for _, r := range renovacoes {
			if r.Ano == anoCorrente {
				emDia = true
				break
			}
		}
	}

	nicknames := info.Nicknames
	if nicknames == nil {
		nicknames = []string{}
	}

	view := &MembroView{
		ID:             m.ID,
		PessoaID:       m.PessoaID,
		Name:           info.Name,
		Nicknames:      nicknames,
		DataRegistro:   m.DataRegistro,
		Renovacoes:     renovacoes,
		EmDia:          emDia,
		AutorizaImagem: m.AutorizaImagem,
		CreatedAt:      m.CreatedAt,
		CreatedBy:      m.CreatedBy,
		UpdatedAt:      m.UpdatedAt,
	}
	contact := info.Contact
	view.Contact = &contact
	if callerRole == PapelSecretario {
		endereco := m.Endereco
		view.Endereco = &endereco
		telefone := m.Telefone
		view.Telefone = &telefone
	}
	return view
}

// CreateMembro vincula um novo registro de Membro a uma Pessoa existente do
// catálogo. Unicidade de pessoaId + existência da Pessoa checadas dentro da
// transação (leitura-decisão-escrita); audit no mesmo tx.Create (AD-002,
// Architect decisão 6).
func (s *Service) CreateMembro(ctx context.Context, pr pessoas.Principal, p CreateMembroPayload) (*MembroView, error) {
	if err := requireMembros(pr.Roles); err != nil {
		return nil, err
	}

	pessoaID := strings.TrimSpace(p.PessoaID)
	if pessoaID == "" {
		return nil, &HTTPError{Code: http.StatusBadRequest, Message: "pessoa é obrigatória"}
	}
	dataRegistro, err := s.resolveData(p.DataRegistro)
	if err != nil {
		return nil, err
	}
	endereco := ""
	if p.Endereco != nil {
		endereco = strings.TrimSpace(*p.Endereco)
	}
	telefone := telefoneParaGravar(p.Telefone)
	autorizaImagem := false
	if p.AutorizaImagem != nil {
		autorizaImagem = *p.AutorizaImagem
	}
	anoCorrente, err := s.anoCorrente()
	if err != nil {
		return nil, err
	}

	var (
		novo *Membro
		info pessoaInfo
	)
	err = s.fs.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		// Todas as leituras antes de qualquer escrita (exigência do client Go).
		existing, err := tx.Documents(s.fs.Collection(Collection).Where("pessoaId", "==", pessoaID)).GetAll()
		if err != nil {
			return err
		}
		if len(existing) > 0 {
			return &HTTPError{Code: http.StatusConflict, Message: MsgMembroDuplicado}
		}
		pessoaSnap, err := tx.Get(s.fs.Collection(pessoas.Collection).Doc(pessoaID))
		if status.Code(err) == codes.NotFound {
			return &HTTPError{Code: http.StatusBadRequest, Message: "pessoa não encontrada"}
		}
		if err != nil {
			return err
		}
		if pessoas.MergedIntoFromSnap(pessoaSnap) != "" {
			return &HTTPError{Code: http.StatusBadRequest, Message: "esta pessoa foi mesclada com outra; busque novamente"}
		}
		info = pessoaInfoFromSnap(pessoaSnap)

		ref := s.fs.Collection(Collection).NewDoc()
		now := time.Now().UTC()
		novo = &Membro{
			ID:             ref.ID,
			PessoaID:       pessoaID,
			Endereco:       endereco,
			Telefone:       telefone,
			DataRegistro:   dataRegistro,
			Renovacoes:     []Renovacao{},
			AutorizaImagem: autorizaImagem,
			CreatedAt:      now,
			CreatedBy:      pr.PessoaID,
			UpdatedAt:      now,
		}
		if err := tx.Create(ref, MembroData(novo)); err != nil {
			return err
		}
		return tx.Create(s.fs.Collection(audit.Collection).NewDoc(),
			audit.Data(pr.PessoaID, pr.Nome, "membro", ref.ID, "membro criado: "+info.Name))
	})
	if err != nil {
		return nil, err
	}
	return toView(novo, info, pr.Roles["membros"], anoCorrente), nil
}

// ListMembros retorna todos os membros ordenados por nome, com identidade
// via join em lote com Pessoa (1 RPC — Architect decisão 3).
func (s *Service) ListMembros(ctx context.Context, callerRoles map[string]string) ([]*MembroView, error) {
	if err := requireMembros(callerRoles); err != nil {
		return nil, err
	}
	anoCorrente, err := s.anoCorrente()
	if err != nil {
		return nil, err
	}

	snaps, err := s.fs.Collection(Collection).Documents(ctx).GetAll()
	if err != nil {
		return nil, err
	}
	membros := make([]*Membro, 0, len(snaps))
	for _, snap := range snaps {
		membros = append(membros, SnapToMembro(snap))
	}

	// Join em lote ATRAVESSANDO A CADEIA de mesclagem (F1, A3): ResolveChainBatch
	// resolve por RODADAS — uma leitura em lote por nível de cadeia presente no
	// conjunto, nunca uma leitura por membro. Membro.PessoaID nunca é vazio
	// (diferente de Agendamento/Reserva), mas idList ainda filtra por segurança.
	idList := make([]string, 0, len(membros))
	for _, m := range membros {
		if m.PessoaID != "" {
			idList = append(idList, m.PessoaID)
		}
	}
	resolved, err := pessoas.ResolveChainBatch(func(batchIDs []string) ([]*firestore.DocumentSnapshot, error) {
		refs := make([]*firestore.DocumentRef, len(batchIDs))
		for i, id := range batchIDs {
			refs[i] = s.fs.Collection(pessoas.Collection).Doc(id)
		}
		return s.fs.GetAll(ctx, refs)
	}, idList)
	if err != nil {
		return nil, err
	}

	callerRole := callerRoles["membros"]
	views := make([]*MembroView, len(membros))
	for i, m := range membros {
		info := pessoaInfoFromSnap(resolved[m.PessoaID].Snap)
		views[i] = toView(m, info, callerRole, anoCorrente)
	}
	sort.Slice(views, func(i, j int) bool { return views[i].Name < views[j].Name })
	return views, nil
}

// GetMembro retorna um membro pelo id, com identidade via join com Pessoa.
func (s *Service) GetMembro(ctx context.Context, callerRoles map[string]string, id string) (*MembroView, error) {
	if err := requireMembros(callerRoles); err != nil {
		return nil, err
	}
	anoCorrente, err := s.anoCorrente()
	if err != nil {
		return nil, err
	}
	snap, err := s.fs.Collection(Collection).Doc(id).Get(ctx)
	if status.Code(err) == codes.NotFound {
		return nil, &HTTPError{Code: http.StatusNotFound, Message: "membro não encontrado"}
	}
	if err != nil {
		return nil, err
	}
	m := SnapToMembro(snap)
	// ResolveChainSoft atravessa a cadeia de mesclagem até o registro vivo —
	// tombstone irrecuperável e cadeia estourada degradam para o placeholder
	// em vez de mostrar o nome congelado do registro absorvido (F1, A2).
	_, pessoaSnap, err := pessoas.ResolveChainSoft(func(id string) (*firestore.DocumentSnapshot, error) {
		return s.fs.Collection(pessoas.Collection).Doc(id).Get(ctx)
	}, m.PessoaID)
	if err != nil {
		return nil, err
	}
	info := pessoaInfoFromSnap(pessoaSnap)
	return toView(m, info, callerRoles["membros"], anoCorrente), nil
}

// RegistrarRenovacao grava o fato de uma renovação anual (BR-MBR-003/004).
// Fato aditivo, não edição — qualquer papel de roles.membros pode registrar
// (Architect decisão 7). Transação: leituras (membro + pessoa) antes de
// qualquer escrita (Round 1 B2); duplicata relida do snapshot, nunca do payload.
func (s *Service) RegistrarRenovacao(ctx context.Context, pr pessoas.Principal, id string, p RenovacaoPayload) (*MembroView, error) {
	if err := requireMembros(pr.Roles); err != nil {
		return nil, err
	}
	data, err := s.resolveData(p.Data)
	if err != nil {
		return nil, err
	}
	anoCorrente, err := s.anoCorrente()
	if err != nil {
		return nil, err
	}

	var (
		updated *Membro
		info    pessoaInfo
	)
	err = s.fs.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		ref := s.fs.Collection(Collection).Doc(id)
		snap, err := tx.Get(ref)
		if status.Code(err) == codes.NotFound {
			return &HTTPError{Code: http.StatusNotFound, Message: "membro não encontrado"}
		}
		if err != nil {
			return err
		}
		m := SnapToMembro(snap)

		// ResolveChainSoft atravessa a cadeia de mesclagem até o registro vivo
		// — tombstone irrecuperável e cadeia estourada degradam para o
		// placeholder em vez de mostrar o nome congelado do registro absorvido
		// (F1, A2). canonID alimenta a cura de carona abaixo (A4).
		canonID, pessoaSnap, err := pessoas.ResolveChainSoft(func(id string) (*firestore.DocumentSnapshot, error) {
			return tx.Get(s.fs.Collection(pessoas.Collection).Doc(id))
		}, m.PessoaID)
		if err != nil {
			return err
		}
		info = pessoaInfoFromSnap(pessoaSnap)

		anoRegistro := anoDaData(m.DataRegistro)
		if err := validarAnoRenovacao(p.Ano, anoRegistro, anoCorrente); err != nil {
			return err
		}
		if renovacaoDuplicada(m.Renovacoes, p.Ano, anoRegistro) {
			return &HTTPError{Code: http.StatusConflict, Message: "renovação já registrada para este ano"}
		}

		m.Renovacoes = append(m.Renovacoes, Renovacao{Ano: p.Ano, Data: data, RegistradaPor: pr.PessoaID})
		m.UpdatedAt = time.Now().UTC()
		// Cura de carona (F1/A4): tx.Set do documento inteiro já acontece por
		// outro motivo — zero escrita adicional. Guarda de não-vazio (R1-B1):
		// cadeia irrecuperável (canonID=="") nunca apaga o vínculo.
		curou := canonID != "" && canonID != m.PessoaID
		if curou {
			m.PessoaID = canonID
		}
		if err := tx.Set(ref, MembroData(m)); err != nil {
			return err
		}
		updated = m
		msg := "renovação registrada: " + info.Name + " " + strconv.Itoa(p.Ano)
		if curou {
			msg += pessoas.SufixoCuraVinculo
		}
		return tx.Create(s.fs.Collection(audit.Collection).NewDoc(),
			audit.Data(pr.PessoaID, pr.Nome, "membro", id, msg))
	})
	if err != nil {
		return nil, err
	}
	return toView(updated, info, pr.Roles["membros"], anoCorrente), nil
}

// UpdateMembro aplica um patch parcial (endereco, autorizaImagem — só
// secretario, BR-MBR-008). pessoaId/dataRegistro/renovacoes não são editáveis
// (Architect). Batch (não transação): Get prévio do membro (404) e da Pessoa
// (nome do audit); janela de race entre check e batch é aceita (Architect
// "Regras do PATCH" / Round 1 W3).
//
// NÃO cura o pessoaId (A4, catalogo-pessoas-consistencia): a leitura da
// Pessoa acontece FORA de transação, e curar a partir de uma leitura
// não-transacional é escrever sobre um estado que pode ter mudado entre a
// leitura e o `batch.Commit` — exatamente o tipo de corrida que a cura
// (que já é uma reescrita silenciosa por natureza, R3) não pode arriscar. A
// janela de race já aceita aqui (Round 1 W3) vale para o NOME do audit, uma
// leitura só-exibição; não vale para reescrever um vínculo persistido. Só
// RegistrarRenovacao cura (dentro de RunTransaction, tx.Set de documento
// inteiro já acontece por outro motivo).
func (s *Service) UpdateMembro(ctx context.Context, pr pessoas.Principal, id string, p UpdateMembroPayload) (*MembroView, error) {
	if err := requireSecretario(pr.Roles); err != nil {
		return nil, err
	}
	enderecoPresent, enderecoValue, err := parseNullableField(p.Endereco)
	if err != nil {
		return nil, &HTTPError{Code: http.StatusBadRequest, Message: "valor inválido para endereco"}
	}
	telefonePresent, telefoneValue, err := parseNullableField(p.Telefone)
	if err != nil {
		return nil, &HTTPError{Code: http.StatusBadRequest, Message: "valor inválido para telefone"}
	}
	anoCorrente, err := s.anoCorrente()
	if err != nil {
		return nil, err
	}

	snap, err := s.fs.Collection(Collection).Doc(id).Get(ctx)
	if status.Code(err) == codes.NotFound {
		return nil, &HTTPError{Code: http.StatusNotFound, Message: "membro não encontrado"}
	}
	if err != nil {
		return nil, err
	}
	m := SnapToMembro(snap)
	// ResolveChainSoft atravessa a cadeia de mesclagem até o registro vivo —
	// tombstone irrecuperável e cadeia estourada degradam para o placeholder
	// em vez de mostrar o nome congelado do registro absorvido (F1, A2). A
	// frase de audit abaixo ("membro atualizado: "+info.Name) usa este nome —
	// mesmo defeito que R1-B3 pegou em atendimento.nomeVoluntarioTx.
	_, pessoaSnap, err := pessoas.ResolveChainSoft(func(id string) (*firestore.DocumentSnapshot, error) {
		return s.fs.Collection(pessoas.Collection).Doc(id).Get(ctx)
	}, m.PessoaID)
	if err != nil {
		return nil, err
	}
	info := pessoaInfoFromSnap(pessoaSnap)

	if !enderecoPresent && !telefonePresent && p.AutorizaImagem == nil {
		// Nenhum campo presente → 200 com o doc atual (espelha PatchRoles).
		return toView(m, info, pr.Roles["membros"], anoCorrente), nil
	}

	if enderecoPresent {
		if enderecoValue == nil {
			m.Endereco = ""
		} else {
			m.Endereco = strings.TrimSpace(*enderecoValue)
		}
	}
	if telefonePresent {
		m.Telefone = telefoneParaGravar(telefoneValue)
	}
	if p.AutorizaImagem != nil {
		m.AutorizaImagem = *p.AutorizaImagem
	}
	m.UpdatedAt = time.Now().UTC()

	ref := s.fs.Collection(Collection).Doc(id)
	batch := s.fs.Batch()
	batch.Set(ref, MembroData(m))
	batch.Create(s.fs.Collection(audit.Collection).NewDoc(),
		audit.Data(pr.PessoaID, pr.Nome, "membro", id, "membro atualizado: "+info.Name))
	if _, err := batch.Commit(ctx); err != nil {
		return nil, err
	}
	return toView(m, info, pr.Roles["membros"], anoCorrente), nil
}

// DeleteMembro remove o registro (renovações embutidas vão junto). Pessoa
// vinculada permanece intacta no catálogo. Batch: Get prévio (404 + nome do
// audit) + delete + audit (Architect "Regras do DELETE").
func (s *Service) DeleteMembro(ctx context.Context, pr pessoas.Principal, id string) error {
	if err := requireSecretario(pr.Roles); err != nil {
		return err
	}
	ref := s.fs.Collection(Collection).Doc(id)
	snap, err := ref.Get(ctx)
	if status.Code(err) == codes.NotFound {
		return &HTTPError{Code: http.StatusNotFound, Message: "membro não encontrado"}
	}
	if err != nil {
		return err
	}
	m := SnapToMembro(snap)
	// ResolveChainSoft atravessa a cadeia de mesclagem até o registro vivo —
	// tombstone irrecuperável e cadeia estourada degradam para o placeholder
	// em vez de mostrar o nome congelado do registro absorvido (F1, A2). A
	// frase de audit abaixo ("membro excluído: "+info.Name) usa este nome —
	// mesmo defeito que R1-B3 pegou em atendimento.nomeVoluntarioTx.
	_, pessoaSnap, err := pessoas.ResolveChainSoft(func(id string) (*firestore.DocumentSnapshot, error) {
		return s.fs.Collection(pessoas.Collection).Doc(id).Get(ctx)
	}, m.PessoaID)
	if err != nil {
		return err
	}
	info := pessoaInfoFromSnap(pessoaSnap)

	batch := s.fs.Batch()
	batch.Delete(ref)
	batch.Create(s.fs.Collection(audit.Collection).NewDoc(),
		audit.Data(pr.PessoaID, pr.Nome, "membro", id, "membro excluído: "+info.Name))
	_, err = batch.Commit(ctx)
	return err
}

// telefoneParaGravar é o valor de `membros.telefone` a persistir: mesma regra
// de normalização de pessoas.contact (E.164 quando é telefone canonizável,
// senão só trim; nil/vazio -> ""). Função pura, testável sem emulador
// (telefone-padrao-busca-final D2).
func telefoneParaGravar(v *string) string {
	if v == nil {
		return ""
	}
	return pessoas.NormalizarContato(*v)
}
