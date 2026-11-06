package atendimento

import (
	"context"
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

// periodoLayout é o formato YYYY-MM, zero-padded — ordenação lexicográfica
// coincide com ordenação cronológica (Architect.md A3/A8).
const periodoLayout = "2006-01"

// requireAtendente garante roles.atendimento == "atendente" (o gate MAIS
// RESTRITO das duas camadas do módulo, Analyst.md §Regras) antes de
// qualquer I/O. `acao` compõe a mensagem pt-BR ("apenas atendente pode
// <ação>", §Contrato de API).
func requireAtendente(callerRoles map[string]string, acao string) error {
	if callerRoles["atendimento"] != "atendente" {
		return &HTTPError{Code: http.StatusForbidden, Message: "apenas atendente pode " + acao}
	}
	return nil
}

// ValidarTipo garante que tipo é um dos dois valores do conjunto fechado
// (irradiacao | aed) — sem acento, minúsculo, porque entra no id
// determinístico do documento (A3).
func ValidarTipo(tipo string) error {
	if !tiposValidos[tipo] {
		return &HTTPError{Code: http.StatusBadRequest, Message: "tipo inválido — use irradiacao ou aed"}
	}
	return nil
}

// ValidarPeriodo garante o formato YYYY-MM e recusa período anterior a
// `periodoAtual` (Q8: nem a criação manual nem a inscrição aceitam período
// passado). Pura — periodoAtual é computado pelo chamador via
// PeriodoAtual(now, loc), nunca time.Now() aqui (R6).
func ValidarPeriodo(periodo, periodoAtual string) error {
	if _, err := time.Parse(periodoLayout, periodo); err != nil {
		return &HTTPError{Code: http.StatusBadRequest, Message: "período inválido — use o formato AAAA-MM"}
	}
	if periodo < periodoAtual {
		return &HTTPError{Code: http.StatusBadRequest, Message: "período no passado — use o mês atual ou um mês futuro"}
	}
	return nil
}

// DocIDServico monta o id DETERMINÍSTICO do mês (A3): "{tipo}_{periodo}",
// ex. "irradiacao_2026-09". Chamar SEMPRE depois de ValidarTipo/
// ValidarPeriodo — nunca construir o path a partir de entrada não validada.
func DocIDServico(tipo, periodo string) string {
	return tipo + "_" + periodo
}

// PeriodoAtual devolve o período (YYYY-MM) do instante `now` no fuso `loc`
// (America/Toronto no caminho real). Pura, testável sem emulator — NÃO
// reusa todayToronto() (R1-N1): aquele helper chama time.Now() por dentro e
// não é injetável, o que colidiria com R6. O que se reusa dele é a
// constante torontoTimezone (service.go), não a função.
func PeriodoAtual(now time.Time, loc *time.Location) string {
	return now.In(loc).Format(periodoLayout)
}

// JanelaPeriodos devolve a lista de períodos da janela do picker/
// administração (SVC-007): o atual e os dois seguintes (3 fixos), mais um
// período extra quando `ultimoTemInscricao` é verdadeiro. Pura — aritmética
// de calendário sobre `atual`, já validado pelo chamador.
func JanelaPeriodos(atual string, ultimoTemInscricao bool) []string {
	t, err := time.Parse(periodoLayout, atual)
	if err != nil {
		// atual vem sempre de PeriodoAtual — formato garantido pelo próprio
		// pacote. Defesa: devolve janela vazia em vez de propagar panic.
		return nil
	}
	n := 3
	if ultimoTemInscricao {
		n = 4
	}
	periodos := make([]string, 0, n)
	for i := 0; i < n; i++ {
		periodos = append(periodos, t.AddDate(0, i, 0).Format(periodoLayout))
	}
	return periodos
}

// inscritosDe deriva o número de inscritos de um mês (A5): capacidade menos
// vagasRestantes — nunca contado varrendo a coleção.
func inscritosDe(capacidade, vagasRestantes int) int {
	return capacidade - vagasRestantes
}

// lotadoDe é true só para AED (hard cap, SVC-003) quando vagasRestantes<=0.
// Irradiação nunca é "lotada" — só "excedida" (soft cap).
func lotadoDe(tipo string, vagasRestantes int) bool {
	return tipo == TipoAED && vagasRestantes <= 0
}

// excedidoDe é true só para Irradiação (soft cap, SVC-002) quando
// vagasRestantes<0 — acende o [+] no picker.
func excedidoDe(tipo string, vagasRestantes int) bool {
	return tipo == TipoIrradiacao && vagasRestantes < 0
}

// capacidadePadrao devolve a capacidade default do tipo (SVC-006) quando
// nenhum mês real do mesmo tipo existe ainda: Irradiação 3, AED 2.
func capacidadePadrao(tipo string) int {
	if tipo == TipoAED {
		return capacidadePadraoAED
	}
	return capacidadePadraoIrradiacao
}

// MontarJanela monta as células (2 por período: Irradiação + AED) da janela
// do picker/administração — cada uma REAL (documento existe, dado vem de
// `reais`) ou VIRTUAL (documento não existe; capacidade vem de `herdada`,
// por tipo, A8). Pura — nenhuma consulta aqui; os dados já foram lidos pelo
// chamador (ListarJanela). Célula virtual: vagasRestantes == capacidade
// (zero inscritos), o que já resolve lotado/excedido para false por
// construção — sem tratamento especial.
func MontarJanela(periodos []string, reais []*ServicoMensal, herdada map[string]int) []PeriodoJanela {
	byKey := make(map[string]*ServicoMensal, len(reais))
	for _, sm := range reais {
		byKey[DocIDServico(sm.Tipo, sm.Periodo)] = sm
	}
	janela := make([]PeriodoJanela, 0, len(periodos))
	for _, periodo := range periodos {
		celulas := make([]ServicoMensalCelula, 0, 2)
		for _, tipo := range []string{TipoIrradiacao, TipoAED} {
			var id string
			var capacidade, vagasRestantes int
			virtual := true
			if sm, ok := byKey[DocIDServico(tipo, periodo)]; ok {
				id = sm.ID
				capacidade = sm.Capacidade
				vagasRestantes = sm.VagasRestantes
				virtual = false
			} else {
				capacidade = herdada[tipo]
				vagasRestantes = capacidade
			}
			celulas = append(celulas, ServicoMensalCelula{
				ID:             id,
				Tipo:           tipo,
				Periodo:        periodo,
				Capacidade:     capacidade,
				VagasRestantes: vagasRestantes,
				Inscritos:      inscritosDe(capacidade, vagasRestantes),
				Virtual:        virtual,
				Lotado:         lotadoDe(tipo, vagasRestantes),
				Excedido:       excedidoDe(tipo, vagasRestantes),
			})
		}
		janela = append(janela, PeriodoJanela{Periodo: periodo, Celulas: celulas})
	}
	return janela
}

// queryCapacidadeHerdada devolve só a *firestore.Query (nunca executa) — a
// herança de capacidade (A8) tem DUAS chamadoras com modos de leitura
// INCOMPATÍVEIS: a auto-criação lê DENTRO da transação (tx.Documents(q)), o
// picker lê FORA (q.Documents(ctx)). Quem decide o modo é o chamador — mesmo
// padrão de pessoasmerge.classeReferencia.consulta (R1-W2).
func queryCapacidadeHerdada(fs *firestore.Client, tipo string) firestore.Query {
	return fs.Collection(CollectionServicos).
		Where("tipo", "==", tipo).
		OrderBy("periodo", firestore.Desc).
		Limit(1)
}

// capacidadeDeSnaps é pura: a capacidade do primeiro snap (o mês real mais
// recente — maior período, Q7), ou o padrão do tipo se a lista vier vazia.
// Testável sem emulator.
func capacidadeDeSnaps(snaps []*firestore.DocumentSnapshot, tipo string) int {
	if len(snaps) == 0 {
		return capacidadePadrao(tipo)
	}
	return snapToServicoMensal(snaps[0]).Capacidade
}

// snapToServicoMensal converte um DocumentSnapshot em *ServicoMensal,
// preenchendo também os derivados (Inscritos/Lotado/Excedido, A5) — nunca
// persistidos, sempre recalculados na leitura.
func snapToServicoMensal(snap *firestore.DocumentSnapshot) *ServicoMensal {
	sm := &ServicoMensal{ID: snap.Ref.ID}
	data := snap.Data()
	if v, ok := data["tipo"].(string); ok {
		sm.Tipo = v
	}
	if v, ok := data["periodo"].(string); ok {
		sm.Periodo = v
	}
	if v, ok := data["capacidade"].(int64); ok {
		sm.Capacidade = int(v)
	}
	if v, ok := data["vagasRestantes"].(int64); ok {
		sm.VagasRestantes = int(v)
	}
	if v, ok := data["createdAt"].(time.Time); ok {
		sm.CreatedAt = v
	}
	if v, ok := data["updatedAt"].(time.Time); ok {
		sm.UpdatedAt = v
	}
	if v, ok := data["createdBy"].(string); ok {
		sm.CreatedBy = v
	}
	if v, ok := data["criadoAutomaticamente"].(bool); ok {
		sm.CriadoAutomaticamente = v
	}
	sm.Inscritos = inscritosDe(sm.Capacidade, sm.VagasRestantes)
	sm.Lotado = lotadoDe(sm.Tipo, sm.VagasRestantes)
	sm.Excedido = excedidoDe(sm.Tipo, sm.VagasRestantes)
	return sm
}

// servicoMensalData monta o mapa persistido em servicosMensais/{tipo}_
// {periodo} (camelCase). NÃO estão aqui, de propósito: inscritos/lotado/
// excedido (derivados, A5, nunca persistidos).
func servicoMensalData(sm *ServicoMensal) map[string]interface{} {
	return map[string]interface{}{
		"tipo":                  sm.Tipo,
		"periodo":               sm.Periodo,
		"capacidade":            sm.Capacidade,
		"vagasRestantes":        sm.VagasRestantes,
		"createdAt":             sm.CreatedAt,
		"updatedAt":             sm.UpdatedAt,
		"createdBy":             sm.CreatedBy,
		"criadoAutomaticamente": sm.CriadoAutomaticamente,
	}
}

// snapToInscricao converte um DocumentSnapshot em *InscricaoServicoMensal.
// Nome/Contact NÃO são lidos aqui — join vivo, populados no momento da
// resposta (Q1), nunca persistidos.
func snapToInscricao(snap *firestore.DocumentSnapshot) *InscricaoServicoMensal {
	ins := &InscricaoServicoMensal{ID: snap.Ref.ID}
	data := snap.Data()
	if v, ok := data["servicoMensalId"].(string); ok {
		ins.ServicoMensalID = v
	}
	if v, ok := data["tipo"].(string); ok {
		ins.Tipo = v
	}
	if v, ok := data["periodo"].(string); ok {
		ins.Periodo = v
	}
	if v, ok := data["pessoaId"].(string); ok {
		ins.PessoaID = v
	}
	if v, ok := data["appointmentId"].(string); ok {
		ins.AppointmentID = v
	}
	if v, ok := data["createdAt"].(time.Time); ok {
		ins.CreatedAt = v
	}
	if v, ok := data["createdBy"].(string); ok {
		ins.CreatedBy = v
	}
	if v, ok := data["updatedAt"].(time.Time); ok {
		ins.UpdatedAt = v
	}
	return ins
}

// inscricaoData monta o mapa persistido em inscricoesServicoMensal/{autoId}
// (camelCase). NÃO estão aqui, de propósito: nome/contact (join vivo, Q1).
func inscricaoData(ins *InscricaoServicoMensal) map[string]interface{} {
	return map[string]interface{}{
		"servicoMensalId": ins.ServicoMensalID,
		"tipo":            ins.Tipo,
		"periodo":         ins.Periodo,
		"pessoaId":        ins.PessoaID,
		"appointmentId":   ins.AppointmentID,
		"createdAt":       ins.CreatedAt,
		"createdBy":       ins.CreatedBy,
		"updatedAt":       ins.UpdatedAt,
	}
}

// inscricaoViewsFromSnaps resolve a identidade de um LOTE de inscrições por
// pessoas.ResolveChainBatch (R2-F4 — é listagem, nunca ResolveChainSoft, que
// seria N+1 e contraria a convenção do módulo) e monta as views ordenadas
// por nome. Compartilhado por ListarInscritosDoServico (abaixo) e
// ListarInscricoesDoAgendamento (inscricao_service.go) — mesmo pacote, zero
// duplicação. A CADEIA é atravessada até o registro vivo — tombstone exibe a
// Pessoa que absorveu, nunca cai direto no placeholder (R1-B3).
func (s *Service) inscricaoViewsFromSnaps(ctx context.Context, snaps []*firestore.DocumentSnapshot) ([]*InscricaoView, error) {
	inscricoes := make([]*InscricaoServicoMensal, 0, len(snaps))
	idSet := map[string]bool{}
	for _, snap := range snaps {
		ins := snapToInscricao(snap)
		inscricoes = append(inscricoes, ins)
		if ins.PessoaID != "" {
			idSet[ins.PessoaID] = true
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
	views := make([]*InscricaoView, 0, len(inscricoes))
	for _, ins := range inscricoes {
		nome, contact := pessoaIdentity(resolved[ins.PessoaID].Snap)
		views = append(views, &InscricaoView{
			ID:              ins.ID,
			ServicoMensalID: ins.ServicoMensalID,
			Tipo:            ins.Tipo,
			Periodo:         ins.Periodo,
			PessoaID:        ins.PessoaID,
			Nome:            nome,
			Contact:         contact,
			AppointmentID:   ins.AppointmentID,
			CreatedAt:       ins.CreatedAt,
			CreatedBy:       ins.CreatedBy,
		})
	}
	// Ordenação em GO, não na query (R2-F6): a consulta do roster não define
	// OrderBy — acrescentar um exigiria índice composto que passa no
	// emulador e quebra em produção (L-013).
	sort.Slice(views, func(i, j int) bool {
		return views[i].Nome < views[j].Nome
	})
	return views, nil
}

// detalheCriacaoServico monta a mensagem de audit da criação de um mês.
func detalheCriacaoServico(sm *ServicoMensal) string {
	origem := ""
	if sm.CriadoAutomaticamente {
		origem = " (auto-criado por inscrição)"
	}
	return fmt.Sprintf("serviço mensal criado: %s — %s (capacidade %d)%s", sm.Tipo, sm.Periodo, sm.Capacidade, origem)
}

// detalheAjusteCapacidade monta a mensagem de audit do ajuste de capacidade.
func detalheAjusteCapacidade(sm *ServicoMensal, delta int) string {
	sinal := "aumentada"
	if delta < 0 {
		sinal = "reduzida"
	}
	return fmt.Sprintf("capacidade %s: %s — %s agora %d (vagas restantes %d)", sinal, sm.Tipo, sm.Periodo, sm.Capacidade, sm.VagasRestantes)
}

// ListarJanela monta a janela do picker/administração (GET
// /servicos-mensais) — um único bloco de I/O: uma consulta de campo único
// (periodo >= atual && periodo <= ultimoPeriodoPossivel, A7) mais, uma vez
// por tipo (não por célula), a herança de capacidade para as células
// virtuais (A8).
func (s *Service) ListarJanela(ctx context.Context, callerRoles map[string]string) (*JanelaServicosMensais, error) {
	if err := requireAtendimento(callerRoles); err != nil {
		return nil, err
	}
	loc, err := time.LoadLocation(torontoTimezone)
	if err != nil {
		return nil, err
	}
	atual := PeriodoAtual(time.Now(), loc)
	// Pede sempre os 4 períodos (o extra de SVC-007) e usa 3 se o predicado
	// não bater — mais barato que uma segunda consulta condicional (A7).
	quatro := JanelaPeriodos(atual, true)
	ultimoPeriodoPossivel := quatro[len(quatro)-1]

	snaps, err := s.fs.Collection(CollectionServicos).
		Where("periodo", ">=", atual).
		Where("periodo", "<=", ultimoPeriodoPossivel).
		Documents(ctx).GetAll()
	if err != nil {
		return nil, err
	}
	reais := make([]*ServicoMensal, 0, len(snaps))
	for _, snap := range snaps {
		reais = append(reais, snapToServicoMensal(snap))
	}

	periodosFixos := quatro[:3]
	ultimoFixo := periodosFixos[2]
	temInscricaoNoUltimo := false
	for _, sm := range reais {
		if sm.Periodo == ultimoFixo && sm.VagasRestantes < sm.Capacidade {
			temInscricaoNoUltimo = true
			break
		}
	}
	periodos := periodosFixos
	if temInscricaoNoUltimo {
		periodos = quatro
	}

	herdada := map[string]int{}
	for _, tipo := range []string{TipoIrradiacao, TipoAED} {
		hsnaps, err := queryCapacidadeHerdada(s.fs, tipo).Documents(ctx).GetAll()
		if err != nil {
			return nil, err
		}
		herdada[tipo] = capacidadeDeSnaps(hsnaps, tipo)
	}

	return &JanelaServicosMensais{Periodos: MontarJanela(periodos, reais, herdada)}, nil
}

// CriarServicoMensal cria um mês manualmente (SVC-015). Gate `atendente`
// ANTES de qualquer I/O; unicidade de (tipo, periodo) garantida pelo id
// DETERMINÍSTICO (A3) e por tx.Create — NUNCA tx.Set (R2-F7): sobre um
// documento que já existe, Set resetaria vagasRestantes e órfã as
// inscrições sem erro; Create falha alto (AlreadyExists) e vira o 409 de
// SVC-016.
func (s *Service) CriarServicoMensal(ctx context.Context, pr pessoas.Principal, p CreateServicoMensalPayload) (*ServicoMensal, error) {
	if err := requireAtendente(pr.Roles, "criar mês de serviço"); err != nil {
		return nil, err
	}
	if err := ValidarTipo(p.Tipo); err != nil {
		return nil, err
	}
	loc, err := time.LoadLocation(torontoTimezone)
	if err != nil {
		return nil, err
	}
	atual := PeriodoAtual(time.Now(), loc)
	if err := ValidarPeriodo(p.Periodo, atual); err != nil {
		return nil, err
	}
	if p.Capacidade <= 0 {
		return nil, &HTTPError{Code: http.StatusBadRequest, Message: "capacidade deve ser maior que zero"}
	}

	novo := &ServicoMensal{
		Tipo:           p.Tipo,
		Periodo:        p.Periodo,
		Capacidade:     p.Capacidade,
		VagasRestantes: p.Capacidade,
		CreatedBy:      pr.PessoaID,
	}
	ref := s.fs.Collection(CollectionServicos).Doc(DocIDServico(p.Tipo, p.Periodo))

	err = s.fs.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		now := time.Now().UTC()
		novo.ID = ref.ID
		novo.CreatedAt = now
		novo.UpdatedAt = now
		// tx.Create() dentro da closure só BUFFERIZA a escrita — a
		// precondição "documento não existe" só é checada pelo SERVIDOR no
		// commit, então o AlreadyExists nunca surge AQUI dentro; surge do
		// retorno de RunTransaction, abaixo. NUNCA tx.Set (R2-F7): ver
		// comentário do tipo.
		if err := tx.Create(ref, servicoMensalData(novo)); err != nil {
			return err
		}
		return tx.Create(s.fs.Collection(audit.Collection).NewDoc(),
			audit.Data(pr.PessoaID, pr.Nome, entityTypeServicoMensal, ref.ID, detalheCriacaoServico(novo)))
	})
	if err != nil {
		if status.Code(err) == codes.AlreadyExists {
			return nil, &HTTPError{Code: http.StatusConflict, Message: "já existe serviço deste tipo neste período"}
		}
		return nil, err
	}
	novo.Inscritos = inscritosDe(novo.Capacidade, novo.VagasRestantes)
	novo.Lotado = lotadoDe(novo.Tipo, novo.VagasRestantes)
	novo.Excedido = excedidoDe(novo.Tipo, novo.VagasRestantes)
	return novo, nil
}

// AjustarCapacidade muda a capacidade de um mês existente (SVC-004/014).
// Gate `atendente` ANTES de qualquer I/O. Reduzir abaixo do número de
// inscritos é recusado informando o mínimo aceitável; ajustar para o MESMO
// valor é no-op 200 SEM audit (R2-N3, mesmo predicado de AD-045). Os dois
// sentidos escrevem capacidade E vagasRestantes juntos (R7) — o invariante
// "inscritos = capacidade − vagasRestantes" não pode quebrar num ajuste.
func (s *Service) AjustarCapacidade(ctx context.Context, pr pessoas.Principal, id string, p PatchServicoMensalPayload) (*ServicoMensal, error) {
	if err := requireAtendente(pr.Roles, "ajustar capacidade"); err != nil {
		return nil, err
	}
	if p.Capacidade <= 0 {
		return nil, &HTTPError{Code: http.StatusBadRequest, Message: "capacidade deve ser maior que zero"}
	}

	var atualizado *ServicoMensal
	err := s.fs.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		ref := s.fs.Collection(CollectionServicos).Doc(id)
		snap, err := tx.Get(ref)
		if status.Code(err) == codes.NotFound {
			return &HTTPError{Code: http.StatusNotFound, Message: "serviço mensal não encontrado"}
		}
		if err != nil {
			return err
		}
		sm := snapToServicoMensal(snap)

		if p.Capacidade == sm.Capacidade {
			atualizado = sm
			return nil
		}

		inscritos := sm.Capacidade - sm.VagasRestantes
		if p.Capacidade < inscritos {
			return &HTTPError{Code: http.StatusConflict, Message: fmt.Sprintf("capacidade mínima é %d (número de inscritos atual)", inscritos)}
		}

		delta := p.Capacidade - sm.Capacidade
		sm.Capacidade = p.Capacidade
		sm.VagasRestantes += delta
		sm.UpdatedAt = time.Now().UTC()

		if err := tx.Update(ref, []firestore.Update{
			{Path: "capacidade", Value: sm.Capacidade},
			{Path: "vagasRestantes", Value: sm.VagasRestantes},
			{Path: "updatedAt", Value: sm.UpdatedAt},
		}); err != nil {
			return err
		}
		atualizado = sm
		return tx.Create(s.fs.Collection(audit.Collection).NewDoc(),
			audit.Data(pr.PessoaID, pr.Nome, entityTypeServicoMensal, id, detalheAjusteCapacidade(sm, delta)))
	})
	if err != nil {
		return nil, err
	}
	atualizado.Inscritos = inscritosDe(atualizado.Capacidade, atualizado.VagasRestantes)
	atualizado.Lotado = lotadoDe(atualizado.Tipo, atualizado.VagasRestantes)
	atualizado.Excedido = excedidoDe(atualizado.Tipo, atualizado.VagasRestantes)
	return atualizado, nil
}

// ListarInscritosDoServico é a lista somente-leitura de quem está inscrito
// num mês (Q2) — GET /servicos-mensais/{id}/inscricoes. Gate: qualquer
// roles.atendimento (leitura é do módulo, não do atendente).
func (s *Service) ListarInscritosDoServico(ctx context.Context, callerRoles map[string]string, servicoMensalID string) ([]*InscricaoView, error) {
	if err := requireAtendimento(callerRoles); err != nil {
		return nil, err
	}
	snaps, err := s.fs.Collection(CollectionInscricoes).
		Where("servicoMensalId", "==", servicoMensalID).Documents(ctx).GetAll()
	if err != nil {
		return nil, err
	}
	return s.inscricaoViewsFromSnaps(ctx, snaps)
}
