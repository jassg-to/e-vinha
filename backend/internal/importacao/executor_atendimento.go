package importacao

import (
	"context"
	"fmt"

	"github.com/jassg-to/e-vinha/backend/internal/atendimento"
	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

// executorAtendimento absorve escreverAgendamentosAF/escreverPasses
// (executar.go) — cópia, não remoção (Passo 19 reescreve executar.go).
//
// Mudança de comportamento (Architect.md §D1, Q7a): o atendente vira uma
// ocorrência de identidade (Papel "atendente") e entra na escada de
// correspondência como qualquer outra pessoa, em vez de ser criado por
// nome cru a cada execução (o `atendentePorNome`/`pessoasSvc.CreatePessoa`
// de escreverAgendamentosAF não têm equivalente aqui). O agendamento
// continua SEM referenciar o atendente
// (PlannedVolunteerPessoaID/ActualVolunteerPessoaID ficam nil — o
// importador não concede papel, R8): a ocorrência do atendente só serve
// para ele virar uma Pessoa correspondida no catálogo.
type executorAtendimento struct {
	svc *atendimento.Service

	agendamentos []AgendamentoAF
	passes       []PasseAvulso

	ocorrencias []OcorrenciaIdentidade
	// idxAtendido[i]/idxAtendente[i] são os índices em `ocorrencias` da
	// ocorrência "atendido"/"atendente" de agendamentos[i] — atribuídos em
	// Parsear (Architect.md §D1). idxAtendente[i] == -1 quando a linha não
	// tem atendente.
	idxAtendido  []int
	idxAtendente []int
	// idxPasse[i] é o índice em `ocorrencias` da ocorrência "passe" de
	// passes[i].
	idxPasse []int
}

// novoExecutorAtendimento constrói o executor de Atendimento com SÓ o
// service do seu módulo (Architect.md §D1).
func novoExecutorAtendimento(svc *atendimento.Service) *executorAtendimento {
	return &executorAtendimento{svc: svc}
}

func (e *executorAtendimento) Fonte() Fonte { return FonteAtendimento }

// Parsear roda ParseAtendimentoAF + ParseAtendimentoPasse (sem mudança de
// regra, exceto CoordAtendente — atendimento.go, harden R2-B4) e monta as
// ocorrências de identidade: uma "atendido" por agendamento, uma
// "atendente" por agendamento com Atendente != "" (na coordenada do
// atendente, não a do agendamento), e uma "passe" por passe avulso.
func (e *executorAtendimento) Parsear(fonte FonteLida, rel *Relatorio) error {
	agendamentos, ocorrenciasAF, err := ParseAtendimentoAF(fonte.Planilha, "atendimento", "AF 2026")
	if err != nil {
		return err
	}
	rel.Recusas = append(rel.Recusas, ocorrenciasAF...)

	passes, ocorrenciasPasse, err := ParseAtendimentoPasse(fonte.Planilha, "atendimento", "Passe 2026")
	if err != nil {
		return err
	}
	rel.Recusas = append(rel.Recusas, ocorrenciasPasse...)

	e.agendamentos = agendamentos
	e.passes = passes

	e.idxAtendido = make([]int, len(agendamentos))
	e.idxAtendente = make([]int, len(agendamentos))
	for i, a := range agendamentos {
		idx := len(e.ocorrencias)
		e.ocorrencias = append(e.ocorrencias, OcorrenciaIdentidade{
			Coord: a.Coord, Origem: "atendimento", Papel: "atendido", NomeCru: a.NomeAtendido, TelefoneCru: a.Whatsapp,
		})
		e.idxAtendido[i] = idx

		if a.Atendente == "" {
			e.idxAtendente[i] = -1
			continue
		}
		idxAtendente := len(e.ocorrencias)
		e.ocorrencias = append(e.ocorrencias, OcorrenciaIdentidade{
			Coord: a.CoordAtendente, Origem: "atendimento", Papel: "atendente", NomeCru: a.Atendente,
		})
		e.idxAtendente[i] = idxAtendente
	}

	e.idxPasse = make([]int, len(passes))
	for i, p := range passes {
		idx := len(e.ocorrencias)
		e.ocorrencias = append(e.ocorrencias, OcorrenciaIdentidade{
			Coord: p.Coord, Origem: "atendimento", Papel: "passe", NomeCru: p.NomeAtendido,
		})
		e.idxPasse[i] = idx
	}
	return nil
}

func (e *executorAtendimento) Ocorrencias() []OcorrenciaIdentidade { return e.ocorrencias }

// Escrever é a cópia de escreverAgendamentosAF + escreverPasses
// (executar.go), adaptada à assinatura de executorDeFonte: pessoaIDPara()
// sequencial vira pessoaDe(idxAtendido[i])/pessoaDe(idxPasse[i]); a criação
// de pessoa do atendente por nome cru SAI (o atendente já foi criado/ligado
// pela fase de pessoas, como qualquer resolvida — a ocorrência em
// Ocorrencias() já garante isso); ganha verificarPosse a cada 100 escritas
// de módulo (agendamento + passe juntos, Architect.md §D1/§D8).
func (e *executorAtendimento) Escrever(
	ctx context.Context, pr pessoas.Principal, pessoaDe func(int) string, verificarPosse func() error,
	obs *observadorDeGuarda, rel *Relatorio,
) error {
	escritas := 0
	contarEscrita := func() error {
		escritas++
		if verificarPosse != nil && escritas%100 == 0 {
			return verificarPosse()
		}
		return nil
	}

	for i, a := range e.agendamentos {
		pessoaID := pessoaDe(e.idxAtendido[i])
		obs.ObservarCoordenada(a.Coord)

		var slot *string
		if !a.Walkin && a.Slot != "" {
			s := a.Slot
			slot = &s
		}
		var notes *string
		if a.Notes != "" {
			notes = &a.Notes
		}
		if a.HorarioForcado {
			rel.Avisos = append(rel.Avisos, fmt.Sprintf(
				"%s/%q linha %d: sem horário reconhecível — slot %s atribuído (AD-055)",
				a.Coord.Arquivo, a.Coord.Aba, a.Coord.Linha, slotForcadoSemHorario,
			))
		}
		criado, err := e.svc.CreateAgendamento(ctx, pr, atendimento.CreateAgendamentoPayload{
			Date: a.Data, Slot: slot, Walkin: a.Walkin, Notes: notes, PessoaID: pessoaID,
			// PlannedVolunteerPessoaID/ActualVolunteerPessoaID ficam nil de
			// propósito: o importador nunca concede papel (Analyst.md R8).
		})
		if err != nil {
			return fmt.Errorf("importacao: criando agendamento em %s: %w", a.Data, err)
		}
		rel.Contagens["agendamentos"]++
		if err := contarEscrita(); err != nil {
			return err
		}

		if a.Status != "" && a.Status != "agendado" && a.Status != "walk-in" {
			status := a.Status
			if _, err := e.svc.UpdateAgendamento(ctx, pr, criado.ID, atendimento.UpdateAgendamentoPayload{
				Status: &status,
			}); err != nil {
				return fmt.Errorf("importacao: aplicando status em agendamento de %s: %w", a.Data, err)
			}
		}
	}

	for i, p := range e.passes {
		pessoaID := pessoaDe(e.idxPasse[i])
		if _, err := e.svc.RegistrarPasse(ctx, pr, atendimento.CreatePassePayload{
			PessoaID: pessoaID, SessionDate: p.SessionDate,
		}); err != nil {
			return fmt.Errorf("importacao: registrando passe em %s: %w", p.SessionDate, err)
		}
		rel.Contagens["passes"]++
		if err := contarEscrita(); err != nil {
			return err
		}
	}
	return nil
}
