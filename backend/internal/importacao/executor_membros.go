package importacao

import (
	"context"
	"errors"
	"fmt"

	"github.com/jassg-to/e-vinha/backend/internal/membros"
	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

// executorMembros absorve escreverMembros (executar.go) — cópia, não
// remoção (Passo 19 reescreve executar.go).
//
// NUNCA chama pessoas.Service.PreencherContatoSeVazio (AD-062, confirmação
// residual, Architect.md §D11): o telefone de Membros vem direto da linha
// da própria planilha (m.Telefone, gravado em membros.CreateMembroPayload),
// nunca do contato de Pessoa — montarPessoa (identidade.go) já ignora
// ocorrências "membros" de propósito ao decidir o Telefone de um grupo.
// TestExecutorMembros_NuncaPreencheContato prova isto por inspeção da
// Resolucao, não só por este comentário.
type executorMembros struct {
	svc *membros.Service

	crus []MembroCru

	ocorrencias []OcorrenciaIdentidade
	// idxMembro[i] é o índice em `ocorrencias` da ocorrência de crus[i] —
	// atribuído em Parsear (Architect.md §D1).
	idxMembro []int
}

// novoExecutorMembros constrói o executor de Membros com SÓ o service do
// seu módulo (Architect.md §D1).
func novoExecutorMembros(svc *membros.Service) *executorMembros {
	return &executorMembros{svc: svc}
}

func (e *executorMembros) Fonte() Fonte { return FonteMembros }

// Parsear roda ParseMembros (sem mudança de regra) e monta uma ocorrência
// de identidade por linha de membro (Papel "membro").
func (e *executorMembros) Parsear(fonte FonteLida, rel *Relatorio) error {
	parsed, err := ParseMembros(fonte.Planilha, "membros")
	if err != nil {
		return err
	}
	rel.Recusas = append(rel.Recusas, parsed.Ocorrencias...)
	rel.ColunasIgnoradas = parsed.ColunasIgnoradas
	rel.Avisos = append(rel.Avisos, parsed.Avisos...)

	e.crus = parsed.Membros
	e.idxMembro = make([]int, len(e.crus))
	for i, m := range e.crus {
		idx := len(e.ocorrencias)
		e.ocorrencias = append(e.ocorrencias, OcorrenciaIdentidade{
			Coord: m.Coord, Origem: "membros", Papel: "membro", NomeCru: m.Nome, TelefoneCru: m.Telefone,
		})
		e.idxMembro[i] = idx
	}
	return nil
}

func (e *executorMembros) Ocorrencias() []OcorrenciaIdentidade { return e.ocorrencias }

// Escrever é a cópia de escreverMembros (executar.go), adaptada à
// assinatura de executorDeFonte: pessoaIDPara() sequencial vira
// pessoaDe(idxMembro[i]); ganha verificarPosse a cada 100 escritas; e a
// colisão membros.MsgMembroDuplicado (Architect.md §D13) vira Ocorrencia de
// recusa — não aborta a carga, mesmo padrão de MsgReservaSemItem.
func (e *executorMembros) Escrever(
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

	for i, m := range e.crus {
		pessoaID := pessoaDe(e.idxMembro[i])
		dataRegistro := m.DataRegistro
		// Telefone (D6, decisão da Liz 2026-09-23): vem DIRETO da linha da
		// própria planilha de Membros, nunca da escada de identidade — ver
		// o comentário do tipo (NUNCA PreencherContatoSeVazio).
		telefone := m.Telefone
		criado, err := e.svc.CreateMembro(ctx, pr, membros.CreateMembroPayload{
			PessoaID: pessoaID, DataRegistro: &dataRegistro, Telefone: &telefone,
		})
		if err != nil {
			// Colisão de unicidade provocada pela ligação a pessoa
			// existente (Architect.md §D13): duas linhas desta carga
			// resolveram para a mesma pessoa, que já tem registro de
			// membro — recusa, não aborta a carga.
			var httpErr *membros.HTTPError
			if errors.As(err, &httpErr) && httpErr.Message == membros.MsgMembroDuplicado {
				rel.Recusas = append(rel.Recusas, NovaOcorrencia(m.Coord, MotivoMembroDuplicado, ""))
				continue
			}
			return fmt.Errorf("importacao: criando membro: %w", err)
		}
		rel.Contagens["membros"]++
		if err := contarEscrita(); err != nil {
			return err
		}

		for _, r := range m.Renovacoes {
			data := r.Data
			if _, err := e.svc.RegistrarRenovacao(ctx, pr, criado.ID, membros.RenovacaoPayload{Ano: r.Ano, Data: &data}); err != nil {
				return fmt.Errorf("importacao: registrando renovação de membro: %w", err)
			}
			rel.Contagens["renovacoes"]++
		}
	}
	return nil
}
