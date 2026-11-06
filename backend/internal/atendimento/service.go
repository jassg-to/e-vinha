package atendimento

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strings"
	"time"
	_ "time/tzdata" // embute zoneinfo: LoadLocation("America/Toronto") falha em container distroless sem isto

	"cloud.google.com/go/firestore"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/jassg-to/e-vinha/backend/internal/audit"
	"github.com/jassg-to/e-vinha/backend/internal/carga"
	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

const (
	collection       = Collection
	dateLayout       = "2006-01-02"
	torontoTimezone  = "America/Toronto"
	walkinWindowDays = 15 // BR-AF-AGD-004: walk-in aceita data de até 15 dias no passado
)

// Service detém o cliente Firestore e implementa a regra de negócio de agendamentos.
//
// O gancho BR-AF-AGD-009 (bloqueio de `realizado`→outro status, e de troca/
// remoção do voluntário efetivo, quando há inscrição de serviço mensal
// vinculada) está implementado dentro de UpdateAgendamento — ver o bloco
// logo após a resolução do voluntário, antes do bloco de slot (af-servicos-
// mensais, Architect.md A9).
//
// O que a af-recepcao-base deixara de fora já ESTÁ implementado desde a #8b
// (af-agendamentos-atendente): emergenciais, os dois campos de voluntário e o
// travamento pós-atendimento (BR-AF-AGD-013).
type Service struct {
	fs *firestore.Client

	// politica é a política de suspensão da guarda de data configurável
	// BR-AF-AGD-004 (Architect.md §D4, specs/archive/2026-09-05-importacao-dados-reais-2026).
	// Zero value = tudo aplicado = comportamento de produção.
	politica carga.Politica
}

// NewService cria um novo Service.
func NewService(fs *firestore.Client) *Service {
	return &Service{fs: fs}
}

// DefinirPoliticaDeData instala a política de guardas de data
// (BR-AF-AGD-004) para o caminho de carga histórica. Assinatura de interface
// (carga.Autorizacao, não *carga.Autorizacao — R1-B3), igual a
// almoco.Service.DefinirPoliticaDeData. O binário do servidor nunca chega
// aqui; chamar com a == nil é bug de programação.
func (s *Service) DefinirPoliticaDeData(a carga.Autorizacao, p carga.Politica) {
	if a == nil {
		panic("atendimento: política de data exige autorização de destino")
	}
	s.politica = p
}

// requireAtendimento garante roles.atendimento presente (qualquer valor) antes de qualquer I/O.
func requireAtendimento(callerRoles map[string]string) error {
	if _, ok := callerRoles["atendimento"]; !ok {
		return &HTTPError{Code: http.StatusForbidden, Message: "acesso negado"}
	}
	return nil
}

// todayToronto retorna a data de hoje (YYYY-MM-DD) no fuso America/Toronto.
func todayToronto() (string, error) {
	loc, err := time.LoadLocation(torontoTimezone)
	if err != nil {
		return "", err
	}
	return time.Now().In(loc).Format(dateLayout), nil
}

// walkinWindowFloor devolve a data-piso da janela de walk-in (hoje-15d, TZ Toronto).
func walkinWindowFloor() (string, error) {
	loc, err := time.LoadLocation(torontoTimezone)
	if err != nil {
		return "", err
	}
	return time.Now().In(loc).AddDate(0, 0, -walkinWindowDays).Format(dateLayout), nil
}

// SPEC DIVERGENCE (tasks.md Passo 2 escreve `lockBoundary`/`isLockedAt` em
// minúscula): os dois helpers puros são EXPORTADOS porque todo teste do repo
// vive em pacote externo (`package atendimento_test`) — sem exportar, a spec
// pede "fronteiras testáveis sem emulator" e o teste não alcança a função.
// Mesmo precedente de pessoas.FoldName/CanonPhone e pessoas.UnionRoles, puros
// e exportados pelo mesmo motivo. Nenhum caller fora do pacote os usa.
//
// LockBoundary devolve o instante em que um agendamento com voluntário efetivo
// trava: 00:00 do dia `date + 2`, fuso America/Toronto (BR-AF-AGD-013, com a
// interpretação decidida pela dona em 2026-07-09 — editável durante todo `date`
// e todo `date + 1`, garantindo ≥24h de janela após qualquer momento da sessão).
//
// Função pura (só depende de `date`), testável sem emulator.
//
// DST: time.Date normaliza Day()+2 e resolve o offset pelo fuso, então o
// resultado é sempre a meia-noite CIVIL de date+2 — inclusive nos dias de
// transição, quando o dia anterior teve 23h ou 25h. A troca em Toronto acontece
// às 02:00 local, então a meia-noite nunca é um horário inexistente ou ambíguo.
func LockBoundary(date string) (time.Time, error) {
	loc, err := time.LoadLocation(torontoTimezone)
	if err != nil {
		return time.Time{}, err
	}
	d, err := time.ParseInLocation(dateLayout, date, loc)
	if err != nil {
		return time.Time{}, err
	}
	return time.Date(d.Year(), d.Month(), d.Day()+2, 0, 0, 0, 0, loc), nil
}

// IsLockedAt calcula o campo derivado `locked` de um agendamento num instante
// dado. Pura: o service passa time.Now(), os testes passam a fronteira.
//
//   - sem voluntário efetivo → nunca trava, mesmo `realizado` (BR-AF-AGD-014)
//   - emergencial com voluntário efetivo → trava IMEDIATA (BR-AF-AGD-006); a
//     trava é propriedade do emergencial, não do momento da criação
//   - regular com voluntário efetivo → trava a partir de LockBoundary(date)
//
// Travado não significa imutável: significa que só o próprio voluntário efetivo
// edita (o gate de titularidade fica no UpdateAgendamento).
func IsLockedAt(ag *Agendamento, now time.Time) bool {
	if ag.ActualVolunteerPessoaID == "" {
		return false
	}
	if ag.IsEmergency {
		return true
	}
	boundary, err := LockBoundary(ag.Date)
	if err != nil {
		// Data ilegível num documento já gravado (impossível pelo write path,
		// que valida o formato). Falha FECHADA: há voluntário efetivo e não dá
		// para provar que a janela de correção ainda está aberta.
		return true
	}
	return !now.Before(boundary)
}

// rolesFromSnap extrai o mapa roles de um snapshot de pessoas/{id}. Nil-safe:
// snapshot ausente/tombstone devolve mapa vazio. Cópia local do type-assertion
// de pessoas.snapToPessoa (não exportado) — mesma duplicação aceita entre
// módulos de pessoaIdentity/orfaoPlaceholder.
func rolesFromSnap(snap *firestore.DocumentSnapshot) map[string]string {
	roles := map[string]string{}
	if snap == nil || !snap.Exists() {
		return roles
	}
	if v, ok := snap.Data()["roles"].(map[string]interface{}); ok {
		for k, val := range v {
			if str, ok := val.(string); ok {
				roles[k] = str
			}
		}
	}
	return roles
}

// voluntarioInvalido é a mensagem única de rejeição de voluntário: Pessoa
// inexistente, tombstone ou sem roles.atendimento == "atendente" caem todas
// aqui (BR-AF-AGD-006/011/012). Não distingue os casos de propósito — quem
// preenche o campo escolhe de um picker que só lista atendentes válidas.
const voluntarioInvalido = "voluntário inválido — selecione uma pessoa com papel de atendente"

// resolveVoluntarioCriacao valida, DENTRO da transação, que pessoaID
// referencia uma Pessoa VIVA com roles.atendimento == "atendente", e devolve
// o nome dela. Usada só por CreateAgendamento — REJEITA tombstone (D16
// intacto, A5b/A6): o id vem de um picker que acabou de buscar, então
// tombstone é sinal de corrida, e pedir nova busca é a resposta certa.
//
// DIVIDIDA de um único resolveVoluntario (R2-B1, R2-B2 do Architect.md): a
// função era compartilhada com UpdateAgendamento, e afrouxá-la faria a
// CRIAÇÃO passar a aceitar voluntário mesclado — revogando por efeito
// colateral a assimetria criação-rejeita/edição-resolve que a spec declara
// intacta (AD-045/AD-046) e que A5b protege no módulo vizinho (almoco). A
// irmã de edição é resolveVoluntarioEdicao, logo abaixo — comportamento
// deliberadamente diferente, não a mesma função com nome mais preciso.
//
// O nome devolvido é para a RESPOSTA (e para a mensagem de erro da trava) —
// nunca para agendamentoData. O documento persiste só o id; o nome é join vivo,
// como name/contact do atendido desde a P7 (Architect.md §Abordagem 3).
//
// Chamar sempre no bloco de LEITURAS da transação, antes de qualquer escrita.
func (s *Service) resolveVoluntarioCriacao(tx *firestore.Transaction, pessoaID string) (string, error) {
	snap, err := tx.Get(s.fs.Collection(pessoas.Collection).Doc(pessoaID))
	if status.Code(err) == codes.NotFound {
		return "", &HTTPError{Code: http.StatusBadRequest, Message: voluntarioInvalido}
	}
	if err != nil {
		return "", err
	}
	if pessoas.MergedIntoFromSnap(snap) != "" {
		return "", &HTTPError{Code: http.StatusBadRequest, Message: voluntarioInvalido}
	}
	if rolesFromSnap(snap)["atendimento"] != "atendente" {
		return "", &HTTPError{Code: http.StatusBadRequest, Message: voluntarioInvalido}
	}
	nome, _ := pessoaIdentity(snap)
	return nome, nil
}

// resolveVoluntarioEdicao é a irmã de EDIÇÃO de resolveVoluntarioCriacao —
// usada só por UpdateAgendamento, só no campo TOCADO pelo patch (a cura, A4,
// cuida dos campos NÃO tocados — os dois nunca disputam o mesmo campo).
// RESOLVE a cadeia de mesclagem até o registro vivo (nunca rejeita tombstone
// — F2, A6) e valida roles.atendimento == "atendente" NA CANÔNICA.
//
// Devolve (idCanônico, nome, error): o CHAMADOR é responsável por atribuir o
// id canônico de volta a ag.PlannedVolunteerPessoaID/ActualVolunteerPessoaID
// ANTES de agendamentoData — a assinatura de resolveVoluntario (antes da
// divisão) era (string, error), só o nome, e o blocker F2 renasceria dentro
// do próprio conserto dele: validaria na canônica e persistiria o id morto
// (R2-B2). Devolver o id é o que torna essa recorrência impossível.
//
// ErrCadeiaCorrompida mapeia para 500 "cadeia de mesclagem corrompida",
// mesmo mapeamento que resolveVinculoChain já usa nos dois módulos — não
// inventar um terceiro (R2-N4).
func (s *Service) resolveVoluntarioEdicao(tx *firestore.Transaction, pessoaID string) (canonicalID, nome string, err error) {
	canonicalID, snap, err := resolveVinculoChain(func(id string) (*firestore.DocumentSnapshot, error) {
		return tx.Get(s.fs.Collection(pessoas.Collection).Doc(id))
	}, pessoaID)
	if err != nil {
		return "", "", err
	}
	if rolesFromSnap(snap)["atendimento"] != "atendente" {
		return "", "", &HTTPError{Code: http.StatusBadRequest, Message: voluntarioInvalido}
	}
	nome, _ = pessoaIdentity(snap)
	return canonicalID, nome, nil
}

// nomeVoluntarioTx faz o JOIN do nome, sem revalidar o papel — para o
// voluntário que já estava gravado no documento. A validação de
// roles.atendimento == "atendente" acontece na ESCRITA do campo; papel
// revogado depois não invalida o dado histórico nem destrava o registro
// (BR-AF-AGD-016, sem override admin). ResolveChainSoft atravessa a cadeia
// de mesclagem até o registro vivo — pessoaID vazio, tombstone
// irrecuperável e cadeia estourada degradam igualmente para o placeholder
// (F1/F2, A6). É o join que monta o nome dentro da mensagem de 403 da trava
// (R1-B3) — sem isto, o conserto do F2 nasceria com o próprio F1 dentro: a
// mensagem continuaria nomeando o registro absorvido.
//
// Devolve também o id CANÔNICO (Passo 10, A4): é a mesma resolução de cadeia
// que os dois chamadores de UpdateAgendamento usam para curar de carona o
// campo de voluntário NÃO tocado pelo patch — reaproveitar evita uma segunda
// leitura transacional do mesmo documento. O chamador da mensagem de trava
// ignora o id com `_`.
func (s *Service) nomeVoluntarioTx(tx *firestore.Transaction, pessoaID string) (canonicalID, nome string, err error) {
	if pessoaID == "" {
		return "", "", nil
	}
	canonicalID, snap, err := pessoas.ResolveChainSoft(func(id string) (*firestore.DocumentSnapshot, error) {
		return tx.Get(s.fs.Collection(pessoas.Collection).Doc(id))
	}, pessoaID)
	if err != nil {
		return "", "", err
	}
	nome, _ = pessoaIdentity(snap)
	return canonicalID, nome, nil
}

// validateDateFormat garante que a string é uma data YYYY-MM-DD parseável.
func validateDateFormat(date string) error {
	if _, err := time.Parse(dateLayout, date); err != nil {
		return &HTTPError{Code: http.StatusBadRequest, Message: "data inválida: use o formato AAAA-MM-DD"}
	}
	return nil
}

// isWednesday checa o dia-da-semana de uma data YYYY-MM-DD (BR-AF-AGD-001).
// Date-only: parse em UTC é suficiente — não há componente de hora a deslocar
// entre fusos (mesma justificativa do proximityWindow do almoco).
func isWednesday(date string) (bool, error) {
	t, err := time.Parse(dateLayout, date)
	if err != nil {
		return false, err
	}
	return t.Weekday() == time.Wednesday, nil
}

// parseNullableField interpreta um json.RawMessage com semântica de PATCH (AD-003):
//   - ausente (chave não enviada) → present=false, no-op
//   - "null" (JSON null explícito) → present=true, value=nil (limpar)
//   - `"valor"` → present=true, value=&string (setar)
//
// Cópia local do padrão de admin.parseRoleValue — duplicação aceita entre
// módulos (mesmo padrão de InjectCallerRoles). almoco também ganhou o próprio
// clone desde a P10 (json.RawMessage por campo é o idioma do repo, AD-003).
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

// slotOrder dá a posição de ordenação de um slot na lista do dia: os 4 fixos em
// ordem cronológica, depois vazio/walk-in ao fim.
func slotOrder(slot string) int {
	switch slot {
	case Slot1810:
		return 0
	case Slot1835:
		return 1
	case Slot1900:
		return 2
	case Slot1930:
		return 3
	default:
		return 4
	}
}

// orfaoPlaceholder é exibido quando a Pessoa vinculada não é encontrada
// (tombstone irrecuperável ou pessoaId vazio) — mesmo precedente de
// membros.orfaoPlaceholder (duplicação aceita entre módulos).
const orfaoPlaceholder = "(pessoa não encontrada)"

// pessoaIdentity extrai name/contact de um snapshot de pessoas/{id}. Nil-safe:
// snap==nil (pessoaId vazio) ou !snap.Exists() (tombstone) devolvem o
// placeholder em vez de propagar erro — mesmo idioma de
// membros.pessoaInfoFromSnap (backend/internal/membros/service.go).
func pessoaIdentity(snap *firestore.DocumentSnapshot) (name, contact string) {
	if snap == nil || !snap.Exists() {
		return orfaoPlaceholder, ""
	}
	data := snap.Data()
	if v, ok := data["name"].(string); ok {
		name = v
	}
	if v, ok := data["contact"].(string); ok {
		contact = v
	}
	return name, contact
}

// resolveVinculoChain delega a pessoas.ResolveChain (D1 — dono único da cadeia
// de mesclagem) e mapeia os sentinelas para o HTTPError do atendimento. Mesmo
// padrão de pessoasmerge.resolveTombstoneChain e almoco.resolveVinculoChain
// (CriticReview R1-A1): pessoas.ResolveChain espera get func(id string)
// (*firestore.DocumentSnapshot, error), não tx.Get(*firestore.DocumentRef) cru.
func resolveVinculoChain(get func(id string) (*firestore.DocumentSnapshot, error), id string) (canonicalID string, snap *firestore.DocumentSnapshot, err error) {
	canonicalID, snap, err = pessoas.ResolveChain(get, id)
	if err != nil {
		if errors.Is(err, pessoas.ErrPessoaNaoEncontrada) {
			return "", nil, &HTTPError{Code: http.StatusBadRequest, Message: "pessoa não encontrada"}
		}
		if errors.Is(err, pessoas.ErrCadeiaCorrompida) {
			return "", nil, &HTTPError{Code: http.StatusInternalServerError, Message: "cadeia de mesclagem corrompida"}
		}
		return "", nil, err
	}
	return canonicalID, snap, nil
}

// snapToAgendamento converte um DocumentSnapshot em *Agendamento. name/contact e
// os dois *VolunteerName não são lidos aqui — são populados por pessoaIdentity()
// no momento da resposta (join vivo, nunca snapshot persistido). `locked`
// tampouco: é calculado por IsLockedAt().
func snapToAgendamento(snap *firestore.DocumentSnapshot) *Agendamento {
	a := &Agendamento{ID: snap.Ref.ID}
	data := snap.Data()
	if v, ok := data["date"].(string); ok {
		a.Date = v
	}
	if v, ok := data["slot"].(string); ok {
		a.Slot = v
	}
	if v, ok := data["status"].(string); ok {
		a.Status = v
	}
	if v, ok := data["notes"].(string); ok {
		a.Notes = v
	}
	if v, ok := data["pessoaId"].(string); ok {
		a.PessoaID = v
	}
	if v, ok := data["createdAt"].(time.Time); ok {
		a.CreatedAt = v
	}
	if v, ok := data["createdBy"].(string); ok {
		a.CreatedBy = v
	}
	if v, ok := data["updatedAt"].(time.Time); ok {
		a.UpdatedAt = v
	}
	if v, ok := data["isEmergency"].(bool); ok {
		a.IsEmergency = v
	}
	if v, ok := data["plannedVolunteerPessoaId"].(string); ok {
		a.PlannedVolunteerPessoaID = v
	}
	if v, ok := data["actualVolunteerPessoaId"].(string); ok {
		a.ActualVolunteerPessoaID = v
	}
	return a
}

// agendamentoData monta o mapa persistido em agendamentos/{id} (camelCase).
//
// Fonte da verdade do que é persistido. NÃO estão aqui, de propósito:
// name/contact (join com pessoaId desde a P7), plannedVolunteerName/
// actualVolunteerName (join com os ids de voluntário, #8b) e locked
// (calculado por IsLockedAt). Dois campos novos de voluntário, não quatro.
func agendamentoData(a *Agendamento) map[string]interface{} {
	return map[string]interface{}{
		"date":                     a.Date,
		"slot":                     a.Slot,
		"status":                   a.Status,
		"notes":                    a.Notes,
		"pessoaId":                 a.PessoaID,
		"createdAt":                a.CreatedAt,
		"createdBy":                a.CreatedBy,
		"updatedAt":                a.UpdatedAt,
		"isEmergency":              a.IsEmergency,
		"plannedVolunteerPessoaId": a.PlannedVolunteerPessoaID,
		"actualVolunteerPessoaId":  a.ActualVolunteerPessoaID,
	}
}

// CreateAgendamento cria um agendamento regular ou walk-in. Valida antes de
// qualquer I/O; a contagem de capacidade do slot roda dentro da transação
// (leitura+decisão+escrita atômicas) e o audit vai no mesmo tx.Create (AD-002).
func (s *Service) CreateAgendamento(ctx context.Context, pr pessoas.Principal, p CreateAgendamentoPayload) (*Agendamento, error) {
	if err := requireAtendimento(pr.Roles); err != nil {
		return nil, err
	}

	pessoaID := strings.TrimSpace(p.PessoaID)
	if pessoaID == "" {
		return nil, &HTTPError{Code: http.StatusBadRequest, Message: "pessoa é obrigatória"}
	}
	if err := validateDateFormat(p.Date); err != nil {
		return nil, err
	}

	// "" (string vazia explícita) e ausente são o mesmo: sem voluntário.
	plannedID, actualID := "", ""
	if p.PlannedVolunteerPessoaID != nil {
		plannedID = strings.TrimSpace(*p.PlannedVolunteerPessoaID)
	}
	if p.ActualVolunteerPessoaID != nil {
		actualID = strings.TrimSpace(*p.ActualVolunteerPessoaID)
	}

	if p.Emergency && p.Walkin {
		return nil, &HTTPError{Code: http.StatusBadRequest, Message: "um atendimento não pode ser emergencial e encaixe ao mesmo tempo"}
	}
	// actualVolunteer exige status resultante `realizado`, e emergencial é o
	// único ramo de criação que nasce realizado — regular nasce `agendado` e
	// encaixe nasce `walk-in`. Nos dois casos o campo entra depois, por PATCH.
	if actualID != "" && !p.Emergency {
		return nil, &HTTPError{Code: http.StatusBadRequest, Message: "voluntário efetivo só pode ser informado em atendimento emergencial"}
	}

	novo := &Agendamento{
		Date:                     p.Date,
		CreatedBy:                pr.PessoaID,
		PessoaID:                 pessoaID,
		IsEmergency:              p.Emergency,
		PlannedVolunteerPessoaID: plannedID,
		ActualVolunteerPessoaID:  actualID,
	}
	if p.Notes != nil {
		novo.Notes = *p.Notes
	}

	switch {
	case p.Emergency:
		// BR-AF-AGD-005: qualquer data (só o formato é validado, acima —
		// inclusive futura, leitura literal da BR), nunca com slot, nasce
		// realizado e fora da capacidade de (date, slot).
		if p.Slot != nil && *p.Slot != "" {
			return nil, &HTTPError{Code: http.StatusBadRequest, Message: "atendimento emergencial não tem horário de sessão"}
		}
		novo.Slot = ""
		novo.Status = StatusRealizado
	case p.Walkin:
		// BR-AF-AGD-004: sem slot, qualquer dia da semana, [hoje-15d, hoje].
		floor, err := walkinWindowFloor()
		if err != nil {
			return nil, err
		}
		today, err := todayToronto()
		if err != nil {
			return nil, err
		}
		// BR-AF-AGD-004 — suspendível pelo caminho de carga histórica, mas
		// SÓ no ramo do passado (Architect.md §D4, R2-F6). O limite futuro
		// (p.Date > today) NUNCA é suspensível: os dois ramos moram no mesmo
		// `if` original, e suspender o `if` inteiro faria a carga histórica
		// aceitar data futura também — inclusive em produção.
		if (p.Date < floor && !s.politica.Suspensa("BR-AF-AGD-004")) || p.Date > today {
			return nil, &HTTPError{Code: http.StatusBadRequest, Message: "walk-in aceita datas de até 15 dias atrás até hoje"}
		}
		novo.Slot = ""
		novo.Status = StatusWalkin
	default:
		// BR-AF-AGD-001/002: quarta-feira + um dos 4 slots fixos.
		wed, err := isWednesday(p.Date)
		if err != nil {
			return nil, err
		}
		if !wed {
			return nil, &HTTPError{Code: http.StatusBadRequest, Message: "agendamento regular só pode ser criado para uma quarta-feira"}
		}
		if p.Slot == nil || !validSlots[*p.Slot] {
			return nil, &HTTPError{Code: http.StatusBadRequest, Message: "slot inválido — use 18:10, 18:35, 19:00 ou 19:30"}
		}
		novo.Slot = *p.Slot
		novo.Status = StatusAgendado
	}

	err := s.fs.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		// Todas as LEITURAS antes de qualquer escrita (exigência do client Go do
		// Firestore em transação). Valida o vínculo com o catálogo — obrigatório,
		// roda sempre (não é mais condicional a PessoaID != "").
		pessoaSnap, err := tx.Get(s.fs.Collection(pessoas.Collection).Doc(novo.PessoaID))
		if status.Code(err) == codes.NotFound {
			return &HTTPError{Code: http.StatusBadRequest, Message: "pessoa não encontrada"}
		}
		if err != nil {
			return err
		}
		// Assimetria intencional com UpdateAgendamento (~L772): aqui na criação o
		// id vem de um picker que acabou de buscar, então tombstone é sinal de
		// corrida — rejeitar e pedir nova busca é a resposta certa. Na edição o
		// id vem de um registro antigo e rejeitar viraria beco sem saída
		// (CriticReview Fase 3, Risco §1, opção (a) — condição: as duas metades
		// se citam; mesmo padrão do almoco em reserva_service.go).
		if pessoas.MergedIntoFromSnap(pessoaSnap) != "" {
			return &HTTPError{Code: http.StatusBadRequest, Message: "esta pessoa foi mesclada com outra; busque novamente"}
		}
		novo.Name, novo.Contact = pessoaIdentity(pessoaSnap)

		// Voluntários: mesmo bloco de LEITURAS que a Pessoa do atendido. O nome
		// resolvido alimenta a resposta e o audit — nunca agendamentoData.
		if novo.PlannedVolunteerPessoaID != "" {
			novo.PlannedVolunteerName, err = s.resolveVoluntarioCriacao(tx, novo.PlannedVolunteerPessoaID)
			if err != nil {
				return err
			}
		}
		if novo.ActualVolunteerPessoaID != "" {
			novo.ActualVolunteerName, err = s.resolveVoluntarioCriacao(tx, novo.ActualVolunteerPessoaID)
			if err != nil {
				return err
			}
		}

		ref := s.fs.Collection(collection).NewDoc()
		novo.ID = ref.ID
		now := time.Now().UTC()
		novo.CreatedAt = now
		novo.UpdatedAt = now

		if err := tx.Create(ref, agendamentoData(novo)); err != nil {
			return err
		}
		return tx.Create(s.fs.Collection(audit.Collection).NewDoc(),
			audit.Data(pr.PessoaID, pr.Nome, "agendamento", ref.ID, detalheCriacao(novo)))
	})
	if err != nil {
		return nil, err
	}
	novo.Locked = IsLockedAt(novo, time.Now())
	return novo, nil
}

// detalheCriacao monta a mensagem de audit da criação. Os nomes vêm do join da
// transação (nunca de campo persistido) — mesmo motivo pelo qual o audit da
// edição já usa ag.Name em vez de um snapshot antigo.
func detalheCriacao(a *Agendamento) string {
	tipo := "agendamento criado: "
	if a.IsEmergency {
		tipo = "atendimento emergencial criado: "
	}
	detalhe := tipo + a.Name + " (" + a.Date + ")"
	if a.PlannedVolunteerName != "" {
		detalhe += " — voluntário planejado: " + a.PlannedVolunteerName
	}
	if a.ActualVolunteerName != "" {
		detalhe += " — voluntário efetivo: " + a.ActualVolunteerName
	}
	return detalhe
}

// ListAgendamentos retorna os agendamentos de uma data — ou de `date` em diante
// quando fromOnward=true (a tela principal da recepção, que mostra hoje + futuros).
// Ordenado por date, depois slot (vazios/walk-in ao fim), depois createdAt.
// Não filtra cancelados — a recepção precisa vê-los; a UI os estiliza distinto.
// Query de campo único (`==` ou `>=` em `date`) — servida por index automático,
// sem composite (AD-038).
func (s *Service) ListAgendamentos(ctx context.Context, callerRoles map[string]string, date string, fromOnward bool) ([]*Agendamento, error) {
	if err := requireAtendimento(callerRoles); err != nil {
		return nil, err
	}
	op := "=="
	if fromOnward {
		op = ">="
	}
	snaps, err := s.fs.Collection(collection).Where("date", op, date).Documents(ctx).GetAll()
	if err != nil {
		return nil, err
	}
	agendamentos := make([]*Agendamento, 0, len(snaps))
	for _, snap := range snaps {
		agendamentos = append(agendamentos, snapToAgendamento(snap))
	}

	// Join em lote com pessoas ATRAVESSANDO A CADEIA de mesclagem (F1, A3) —
	// mas ao contrário de Membro.PessoaID (nunca vazio), Agendamento.PessoaID
	// pode ser "" em dado legado pré-P7, e os dois ids de voluntário são
	// opcionais por natureza. Três referências por agendamento, deduplicadas
	// num MESMO conjunto (o mesmo atendente aparece em vários registros do
	// dia) e resolvidas de uma vez por ResolveChainBatch — uma leitura em
	// lote por nível de cadeia presente no conjunto, nunca uma por documento.
	idSet := map[string]bool{}
	for _, a := range agendamentos {
		for _, id := range []string{a.PessoaID, a.PlannedVolunteerPessoaID, a.ActualVolunteerPessoaID} {
			if id != "" {
				idSet[id] = true
			}
		}
	}
	idList := make([]string, 0, len(idSet))
	for id := range idSet {
		idList = append(idList, id)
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
	// nomeVoluntario devolve "" para id vazio (sem voluntário) e o placeholder
	// para id que não resolve (tombstone irrecuperável/cadeia estourada) — ao
	// contrário de Name/Contact do atendido, onde "" também cai no placeholder
	// porque o vínculo é obrigatório. Guard `if id == ""` PRESERVADO (R2-N2):
	// sem ele, ResolveChainBatch colapsaria "sem voluntário" e "voluntário
	// irrecuperável" no mesmo par vazio, e todo agendamento sem voluntário
	// passaria a exibir o placeholder nos dois campos.
	nomeVoluntario := func(id string) string {
		if id == "" {
			return ""
		}
		nome, _ := pessoaIdentity(resolved[id].Snap)
		return nome
	}
	agora := time.Now()
	for _, a := range agendamentos {
		a.Name, a.Contact = pessoaIdentity(resolved[a.PessoaID].Snap)
		a.PlannedVolunteerName = nomeVoluntario(a.PlannedVolunteerPessoaID)
		a.ActualVolunteerName = nomeVoluntario(a.ActualVolunteerPessoaID)
		a.Locked = IsLockedAt(a, agora)
	}

	sort.Slice(agendamentos, func(i, j int) bool {
		if agendamentos[i].Date != agendamentos[j].Date {
			return agendamentos[i].Date < agendamentos[j].Date
		}
		oi, oj := slotOrder(agendamentos[i].Slot), slotOrder(agendamentos[j].Slot)
		if oi != oj {
			return oi < oj
		}
		return agendamentos[i].CreatedAt.Before(agendamentos[j].CreatedAt)
	})
	return agendamentos, nil
}

// ListAtendentes devolve as Pessoas com roles.atendimento == "atendente",
// ordenadas por nome, para os pickers de voluntário.
//
// Query em `pessoas`, não em `users`: desde AD-041 users/{uid} é só ponteiro por
// pessoaId e não carrega roles. Igualdade em subcampo de map é servida por index
// automático (sem composite) — mesmo idioma já em produção em
// admin/vinculo_service.go, que conta admins com Where("roles.gestao","==","admin").
//
// Gate: qualquer roles.atendimento. Expõe só quem é atendente do próprio módulo
// de quem pergunta, nunca o mapa de papéis de ninguém — consistente com AD-043
// (Architect.md §Risco 7b). Tombstones são filtrados: uma Pessoa mesclada não
// pode ser escolhida como voluntária.
func (s *Service) ListAtendentes(ctx context.Context, pr pessoas.Principal) ([]*Atendente, error) {
	if err := requireAtendimento(pr.Roles); err != nil {
		return nil, err
	}
	snaps, err := s.fs.Collection(pessoas.Collection).
		Where("roles.atendimento", "==", "atendente").Documents(ctx).GetAll()
	if err != nil {
		return nil, err
	}
	atendentes := make([]*Atendente, 0, len(snaps))
	for _, snap := range snaps {
		if pessoas.MergedIntoFromSnap(snap) != "" {
			continue
		}
		nome, _ := pessoaIdentity(snap)
		atendentes = append(atendentes, &Atendente{PessoaID: snap.Ref.ID, Nome: nome})
	}
	// Ordenação em Go, não na query: OrderBy("name") junto do Where em
	// roles.atendimento exigiria composite index.
	sort.Slice(atendentes, func(i, j int) bool {
		return atendentes[i].Nome < atendentes[j].Nome
	})
	return atendentes, nil
}

// UpdateAgendamento aplica um patch parcial. Revalida quarta-feira + slot
// válido (BR-AF-AGD-001/002) sempre que o estado RESULTANTE conta para o
// slot (slot != "" && status != cancelado) — cobre mudança de date, de slot
// e o caminho cancelado→ativo. Capacidade do (date, slot) NÃO é mais
// validada aqui: BR-AF-AGD-003 virou aviso de UI (AD-072).
func (s *Service) UpdateAgendamento(ctx context.Context, pr pessoas.Principal, id string, p UpdateAgendamentoPayload) (*Agendamento, error) {
	if err := requireAtendimento(pr.Roles); err != nil {
		return nil, err
	}

	if p.Date != nil {
		if err := validateDateFormat(*p.Date); err != nil {
			return nil, err
		}
	}
	if p.Status != nil && !validStatus[*p.Status] {
		return nil, &HTTPError{Code: http.StatusBadRequest, Message: "status inválido"}
	}

	notesPresent, notesValue, err := parseNullableField(p.Notes)
	if err != nil {
		return nil, &HTTPError{Code: http.StatusBadRequest, Message: "valor inválido para notes"}
	}
	slotPresent, slotValue, err := parseNullableField(p.Slot)
	if err != nil {
		return nil, &HTTPError{Code: http.StatusBadRequest, Message: "valor inválido para slot"}
	}
	if slotPresent && slotValue != nil && !validSlots[*slotValue] {
		return nil, &HTTPError{Code: http.StatusBadRequest, Message: "slot inválido — use 18:10, 18:35, 19:00 ou 19:30"}
	}
	plannedPresent, plannedValue, err := parseNullableField(p.PlannedVolunteerPessoaID)
	if err != nil {
		return nil, &HTTPError{Code: http.StatusBadRequest, Message: "valor inválido para plannedVolunteerPessoaId"}
	}
	actualPresent, actualValue, err := parseNullableField(p.ActualVolunteerPessoaID)
	if err != nil {
		return nil, &HTTPError{Code: http.StatusBadRequest, Message: "valor inválido para actualVolunteerPessoaId"}
	}
	// pessoaId (P10): a EXCEÇÃO entre os RawMessage deste PATCH — ausente=no-op
	// (preserva o vínculo), mas null/"" NÃO limpa; pessoaId é obrigatório desde a
	// P7. Validado PRÉ-transação (mesmo padrão de slot/status inválidos): rejeita
	// a remoção sem tocar Firestore. A resolução de cadeia (id válido → canônica)
	// só acontece dentro da tx — ver bloco pós-trava abaixo (R1-A2/S2).
	pessoaPresent, pessoaValue, err := parseNullableField(p.PessoaID)
	if err != nil {
		return nil, &HTTPError{Code: http.StatusBadRequest, Message: "valor inválido para pessoaId"}
	}
	if pessoaPresent && (pessoaValue == nil || strings.TrimSpace(*pessoaValue) == "") {
		return nil, &HTTPError{Code: http.StatusBadRequest, Message: "pessoa é obrigatória"}
	}
	// "Setado explicitamente" = presente no patch COM valor não-vazio. É esse
	// predicado que separa o 400 do auto-clear quando o status resultante sai
	// de `realizado` (Architect.md §Regras do PATCH 3): null e "" são pedidos
	// de limpeza, nunca conflito.
	actualSetExplicito := actualPresent && actualValue != nil && strings.TrimSpace(*actualValue) != ""

	var updated *Agendamento
	err = s.fs.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		ref := s.fs.Collection(collection).Doc(id)
		snap, err := tx.Get(ref)
		if status.Code(err) == codes.NotFound {
			return &HTTPError{Code: http.StatusNotFound, Message: "agendamento não encontrado"}
		}
		if err != nil {
			return err
		}
		ag := snapToAgendamento(snap)
		// statusOriginal é capturado AQUI, logo após snapToAgendamento e
		// ANTES de qualquer mutação em `ag` (R3.1/A9 Passo 7): o código
		// muta a struct no lugar (ag.Status = *p.Status, ~L926), e capturar
		// depois compararia o valor novo com ele mesmo — o gancho AGD-009
		// nunca dispararia. Falha silenciosa mais provável desta mordida.
		statusOriginal := ag.Status

		// Join com a Pessoa vinculada — roda incondicionalmente (mesmo para
		// PessoaID == "", dado legado pré-P7) para que name/contact reflitam
		// sempre o mesmo placeholder que ListAgendamentos mostraria para o
		// mesmo registro. ResolveChainSoft atravessa a cadeia de mesclagem até
		// o registro vivo — id vazio, tombstone irrecuperável e cadeia
		// estourada degradam igualmente para o placeholder (F1, A2). Sem isto,
		// um atendido mesclado mostraria o nome congelado do registro
		// absorvido em vez do canônico.
		// canonicalPessoaID alimenta a cura do atendido no ramo sem pessoaId no
		// corpo (A4, Passo 10, abaixo) — capturado aqui porque é a mesma
		// resolução da cadeia que já serve o join de exibição, zero leitura
		// extra.
		canonicalPessoaID, pessoaSnap, err := pessoas.ResolveChainSoft(func(id string) (*firestore.DocumentSnapshot, error) {
			return tx.Get(s.fs.Collection(pessoas.Collection).Doc(id))
		}, ag.PessoaID)
		if err != nil {
			return err
		}
		ag.Name, ag.Contact = pessoaIdentity(pessoaSnap)

		// Id CANÔNICO do voluntário efetivo, resolvido no bloco de LEITURAS —
		// acima do gate, preservando a ordem posicional que a P10 fixou (F2,
		// A6). SOFT, não hard: um voluntário efetivo cuja cadeia não resolve
		// não pode transformar a edição num erro — degrada para "" (R6), o
		// mesmo comportamento de hoje para um campo vazio: ninguém é titular
		// por aquele id, então o gate abaixo segue para a comparação normal.
		canonicalActualVolunteerID, _, err := pessoas.ResolveChainSoft(func(id string) (*firestore.DocumentSnapshot, error) {
			return tx.Get(s.fs.Collection(pessoas.Collection).Doc(id))
		}, ag.ActualVolunteerPessoaID)
		if err != nil {
			return err
		}

		// GATE DE TRAVA — avaliado sobre o documento PRÉ-PATCH, antes de
		// qualquer regra resultante (BR-AF-AGD-013/014). O sujeito é a PESSOA
		// do ator, não o login (AD-041): dois logins Firebase da mesma pessoa
		// compartilham a titularidade da trava, que é o comportamento certo.
		// Travado não impede o próprio voluntário efetivo de editar — inclusive
		// de limpar o próprio campo e destravar o registro (BR-AF-AGD-014).
		// Comparação é contra o id CANÔNICO (F2): um voluntário efetivo cujo
		// registro foi absorvido continua sendo a mesma pessoa — pr.PessoaID
		// (já canônico, ResolvePrincipal segue a cadeia) tem de bater com o
		// canônico do lado do agendamento, nunca com o id morto persistido.
		if IsLockedAt(ag, time.Now()) && pr.PessoaID != canonicalActualVolunteerID {
			_, dono, err := s.nomeVoluntarioTx(tx, ag.ActualVolunteerPessoaID)
			if err != nil {
				return err
			}
			return &HTTPError{Code: http.StatusForbidden, Message: "atendimento travado — apenas " + dono + " pode editá-lo"}
		}

		// Resolução do vínculo (P10) — RESTRIÇÃO POSICIONAL, não estilística
		// (CriticReview R1-A2/S2): este bloco vai SEMPRE abaixo do gate de trava
		// acima, nunca ao lado do join pré-existente de name/contact (linhas 711-723,
		// que roda ANTES da trava). Colar aqui em vez de lá garante que um
		// pessoaId inexistente num agendamento travado devolve 403 (trava) e não
		// 400 (validação de pessoa) — e não vaza a existência do id para quem não
		// é o voluntário efetivo (S2). Validação de remoção já aconteceu pré-tx
		// (Passo 6); aqui só troca válida chega. pessoaTrocada é calculado ANTES
		// da atribuição a ag.PessoaID — trocar para a mesma Pessoa não menciona
		// nada no audit (mesmo predicado do Passo 3 no almoco).
		//
		// Assimetria intencional com CreateAgendamento (~L486): lá um pessoaId
		// mesclado é REJEITADO (400) — aqui `resolveVinculoChain` ABSORVE (resolve
		// pra canônica). CriticReview Fase 3, Risco §1, opção (a): na criação o id
		// vem de um picker que acabou de buscar, tombstone é corrida; na edição o
		// id vem de um registro antigo, e rejeitar transformaria "consertar o
		// vínculo" em beco sem saída — o objetivo declarado desta mordida.
		// pessoaCurada é DISTINTA de pessoaTrocada (R7, mesmo predicado do
		// almoco): true só quando o ramo SEM pessoaId no corpo regravou o
		// atendido de carona (A4), nunca quando a operadora pediu a troca.
		pessoaTrocada := false
		pessoaCurada := false
		if pessoaPresent {
			canonicalID, pessoaNovaSnap, err := resolveVinculoChain(func(id string) (*firestore.DocumentSnapshot, error) {
				return tx.Get(s.fs.Collection(pessoas.Collection).Doc(id))
			}, strings.TrimSpace(*pessoaValue))
			if err != nil {
				return err
			}
			pessoaTrocada = canonicalID != ag.PessoaID
			ag.PessoaID = canonicalID
			// Re-resolve name/contact a partir da Pessoa NOVA (campos derivados,
			// types.go:72-73) — sem isto a resposta do PATCH volta com o nome da
			// Pessoa antiga (Architect §Risco 5); só integration test pega, porque
			// o refetch() do Passo 23 mascara o defeito na UI.
			ag.Name, ag.Contact = pessoaIdentity(pessoaNovaSnap)
		} else {
			// Cura de carona do atendido (F1/A4): o ramo sem pessoaId no corpo
			// (no-op de vínculo) grava o documento de qualquer forma via tx.Set
			// abaixo — regrava o canônico só quando resolveu para algo diferente
			// do persistido (guarda de não-vazio, R1-B1: cadeia irrecuperável
			// nunca apaga o vínculo obrigatório). canonicalPessoaID vem da MESMA
			// resolução que já alimentou ag.Name/ag.Contact acima — zero leitura
			// extra.
			if canonicalPessoaID != "" && canonicalPessoaID != ag.PessoaID {
				ag.PessoaID = canonicalPessoaID
				pessoaCurada = true
			}
		}

		if notesPresent {
			if notesValue == nil {
				ag.Notes = ""
			} else {
				ag.Notes = *notesValue
			}
		}
		if slotPresent {
			if slotValue == nil {
				ag.Slot = ""
			} else {
				ag.Slot = *slotValue
			}
		}
		if p.Date != nil {
			ag.Date = *p.Date
		}
		if p.Status != nil {
			ag.Status = *p.Status
		}
		if plannedPresent {
			ag.PlannedVolunteerPessoaID = ""
			if plannedValue != nil {
				ag.PlannedVolunteerPessoaID = strings.TrimSpace(*plannedValue)
			}
		}
		if actualPresent {
			ag.ActualVolunteerPessoaID = ""
			if actualValue != nil {
				ag.ActualVolunteerPessoaID = strings.TrimSpace(*actualValue)
			}
		}

		// --- Regras por ESTADO RESULTANTE (AD-038) ---

		// isEmergency é imutável (nem existe no payload); o emergencial nunca
		// ganha slot. Rejeição EXPLÍCITA, não por acidente: sem ela, setar slot
		// num emergencial cairia nas validações de quarta-feira/capacidade do
		// regular e devolveria a mensagem errada (Architect.md §Risco 3).
		if ag.IsEmergency && ag.Slot != "" {
			return &HTTPError{Code: http.StatusBadRequest, Message: "atendimento emergencial não tem horário de sessão"}
		}
		// Voluntário efetivo só existe com status resultante `realizado`
		// (BR-AF-AGD-012). Setado explicitamente no mesmo patch que tira o
		// registro de `realizado` → 400; senão, auto-clear silencioso — o campo
		// registra quem realizou, e sem realização não há voluntário efetivo.
		// Limpa UM campo, não dois: o nome não é persistido, some pelo join.
		autoLimpou := false
		if ag.ActualVolunteerPessoaID != "" && ag.Status != StatusRealizado {
			if actualSetExplicito {
				return &HTTPError{Code: http.StatusBadRequest, Message: "voluntário efetivo só pode ser registrado em atendimento realizado"}
			}
			ag.ActualVolunteerPessoaID = ""
			autoLimpou = true
		}

		// Nomes dos voluntários: revalida o papel só no campo TOCADO por este
		// patch e resolve para a CANÔNICA (F2, A6) — o que já estava gravado
		// leva apenas o join tolerante (nomeVoluntarioTx). Ainda dentro do
		// bloco de leituras — nenhuma escrita aconteceu. resolveVoluntarioEdicao
		// devolve o id canônico, atribuído de volta ao campo AQUI, ANTES de
		// agendamentoData (R2-B2) — é isso, e não a validação, que impede o
		// campo de continuar guardando um registro morto. A cura (A4, Passo 10)
		// cuida dos campos NÃO tocados pelo patch; os dois nunca escrevem o
		// mesmo campo.
		if plannedPresent && ag.PlannedVolunteerPessoaID != "" {
			var plannedCanonicalID string
			plannedCanonicalID, ag.PlannedVolunteerName, err = s.resolveVoluntarioEdicao(tx, ag.PlannedVolunteerPessoaID)
			if err == nil {
				ag.PlannedVolunteerPessoaID = plannedCanonicalID
			}
		} else {
			// Cura de carona do voluntário planejado NÃO tocado pelo patch
			// (F2/A4, Passo 10): nomeVoluntarioTx devolve o id canônico da MESMA
			// resolução que já monta o nome — zero leitura extra. Guarda de
			// não-vazio (R1-B1): id vazio (sem voluntário) nunca "cura" nada.
			var plannedCanonicalID string
			plannedCanonicalID, ag.PlannedVolunteerName, err = s.nomeVoluntarioTx(tx, ag.PlannedVolunteerPessoaID)
			if err == nil && plannedCanonicalID != "" && plannedCanonicalID != ag.PlannedVolunteerPessoaID {
				ag.PlannedVolunteerPessoaID = plannedCanonicalID
				pessoaCurada = true
			}
		}
		if err != nil {
			return err
		}
		if actualSetExplicito && ag.ActualVolunteerPessoaID != "" {
			var actualCanonicalID string
			actualCanonicalID, ag.ActualVolunteerName, err = s.resolveVoluntarioEdicao(tx, ag.ActualVolunteerPessoaID)
			if err == nil {
				ag.ActualVolunteerPessoaID = actualCanonicalID
			}
		} else {
			// Cura de carona do voluntário efetivo NÃO tocado pelo patch
			// (F2/A4, Passo 10) — mesmo raciocínio do planejado acima.
			var actualCanonicalID string
			actualCanonicalID, ag.ActualVolunteerName, err = s.nomeVoluntarioTx(tx, ag.ActualVolunteerPessoaID)
			if err == nil && actualCanonicalID != "" && actualCanonicalID != ag.ActualVolunteerPessoaID {
				ag.ActualVolunteerPessoaID = actualCanonicalID
				pessoaCurada = true
			}
		}
		if err != nil {
			return err
		}

		// GANCHO BR-AF-AGD-009 (af-servicos-mensais, Architect.md A9) — a
		// PRIMEIRA posição onde os DOIS predicados são computáveis: `ag.Status`
		// já recebeu o patch (~L926 acima) e `ag.ActualVolunteerPessoaID` já é
		// o canônico RESULTANTE (a resolução/cura logo acima). Vive DEPOIS do
		// gate de trava (~L851: quem não pode editar não descobre, pela
		// diferença entre 403 e 409, que este atendimento gerou
		// encaminhamento) e ANTES do bloco de slot (a recusa deste gancho é
		// sobre o HISTÓRICO do registro — não corrigível editando o corpo —
		// enquanto o 409 de slot é sobre um campo que o operador pode
		// corrigir; mandar arrumar o slot de um PATCH que ia ser recusado de
		// qualquer jeito é o pior dos dois erros de ordem).
		//
		// saiuDeRealizado compara o status ORIGINAL (capturado logo após
		// snapToAgendamento, ~L806, ANTES de qualquer mutação) contra o
		// resultante. mexeuNoVoluntario é escopado a `actualPresent` — NUNCA
		// ao predicado mais estrito usado acima para decidir o 400 de
		// "voluntário só em realizado" (R2-F1): aquele predicado exige valor
		// não-vazio, então um PATCH que REMOVE o voluntário
		// (actualVolunteerPessoaId: null, status continuando `realizado`)
		// escaparia das duas guardas com ele — contra a Q4 do Analyst
		// ("trocar OU remover"). `actualPresent` fecha o furo sem perder a
		// cura de carona (que roda só quando actualPresent == false, nunca
		// lida como troca da operadora).
		saiuDeRealizado := statusOriginal == StatusRealizado && ag.Status != StatusRealizado
		mexeuNoVoluntario := actualPresent && ag.ActualVolunteerPessoaID != canonicalActualVolunteerID
		if saiuDeRealizado || mexeuNoVoluntario {
			// Uma consulta serve os DOIS predicados (é a mesma pergunta:
			// "este agendamento tem inscrição de serviço mensal vinculada?"),
			// roda no máximo uma vez, condicional aos predicados (nunca em
			// toda edição de agendamento). Campo "appointmentId" (R1-B1) — a
			// grafia com "agendamento" em vez de "appointment" devolveria
			// vazio sem erro e o gancho nunca dispararia. Inscrição cancelada
			// deixa de EXISTIR (Q3), então
			// "existe inscrição vinculada" é pergunta simples de existência,
			// sem filtro de estado que um caminho novo possa esquecer.
			vinculadas, err := tx.Documents(s.fs.Collection(CollectionInscricoes).
				Where("appointmentId", "==", id)).GetAll()
			if err != nil {
				return err
			}
			if len(vinculadas) > 0 {
				return &HTTPError{Code: http.StatusConflict, Message: MsgInscricaoVinculada}
			}
		}

		if ag.Slot != "" && ag.Status != StatusCancelado {
			wed, err := isWednesday(ag.Date)
			if err != nil {
				return err
			}
			if !wed {
				return &HTTPError{Code: http.StatusBadRequest, Message: "agendamento com slot só pode ter data de quarta-feira"}
			}
			if !validSlots[ag.Slot] {
				return &HTTPError{Code: http.StatusBadRequest, Message: "slot inválido — use 18:10, 18:35, 19:00 ou 19:30"}
			}
		}

		ag.UpdatedAt = time.Now().UTC()
		if err := tx.Set(ref, agendamentoData(ag)); err != nil {
			return err
		}
		updated = ag
		return tx.Create(s.fs.Collection(audit.Collection).NewDoc(),
			audit.Data(pr.PessoaID, pr.Nome, "agendamento", id, detalheEdicao(ag, plannedPresent, actualPresent, autoLimpou, pessoaTrocada, pessoaCurada)))
	})
	if err != nil {
		return nil, err
	}
	updated.Locked = IsLockedAt(updated, time.Now())
	return updated, nil
}

// detalheEdicao monta a mensagem de audit da edição. Menciona os voluntários só
// quando o patch os tocou (ou quando o auto-clear agiu) — a mesma mutação
// auditada que causou a limpeza registra a limpeza (AD-002). pessoaTrocada (P10)
// segue o mesmo princípio: só aparece quando o vínculo de fato mudou — trocar
// para a mesma Pessoa é no-op silencioso no audit. pessoaCurada (F1/A4, Passo
// 10) é DISTINTA de pessoaTrocada: true só quando algum campo (atendido ou
// voluntário) foi regravado de carona para o canônico, nunca quando a
// operadora pediu a troca — as duas viram frases/sufixo separados, nunca uma
// no lugar da outra (R7).
func detalheEdicao(a *Agendamento, plannedPresent, actualPresent, autoLimpou, pessoaTrocada, pessoaCurada bool) string {
	detalhe := "agendamento editado: " + a.Name + " — status " + a.Status
	if pessoaTrocada {
		detalhe += " — pessoa trocada: " + a.Name
	}
	if plannedPresent {
		if a.PlannedVolunteerPessoaID == "" {
			detalhe += " — voluntário planejado removido"
		} else {
			detalhe += " — voluntário planejado: " + a.PlannedVolunteerName
		}
	}
	switch {
	case autoLimpou:
		detalhe += " — voluntário efetivo limpo automaticamente (status ≠ realizado)"
	case actualPresent && a.ActualVolunteerPessoaID == "":
		detalhe += " — voluntário efetivo removido"
	case actualPresent:
		detalhe += " — voluntário efetivo: " + a.ActualVolunteerName
	}
	if pessoaCurada {
		detalhe += pessoas.SufixoCuraVinculo
	}
	return detalhe
}
