package importacao

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// CandidatoRegistrado é um par de pessoaId FINAL (já resolvido pela Etapa B
// + decisões da conferência) que ficou pendente — "esta pessoa e aquela
// outra talvez sejam a mesma", para a dona levar a /pessoas/merge
// (Architect.md §D12, §D6 passo 3: "candidatos a registrar"). Só ids +
// motivo, nunca nome — mesmo padrão de Ocorrencia (coordenada/id, nunca
// conteúdo). Distinto de Candidatos ([]CandidatoMesclagem, por ÍNDICE de
// grupo, pré-decisão — Etapa A).
type CandidatoRegistrado struct {
	A, B   string // pessoaId
	Motivo string
}

// EstatisticasPessoas resume a fase de pessoas de uma execução (Architect.md
// §D12, campo "pessoas").
type EstatisticasPessoas struct {
	Criadas                int
	Ligadas                int
	ContatosPreenchidos    int
	ContatosNaoPreenchidos int
	ContatosDivergentes    int
}

// EstatisticasCandidatos resume as decisões da conferência sobre os itens do
// Plano — contagens + os pares que ficaram pendentes, já como pessoaId
// final (Architect.md §D12, campo "candidatos").
type EstatisticasCandidatos struct {
	Aprovados   int
	Recusados   int
	Pendentes   int
	Registrados []CandidatoRegistrado
}

// Relatorio agrega o resultado de uma execução do importador — o suficiente
// para renderizar em Markdown e para o documento `importacoes` (Architect.md
// §D7/§D8/§D12). NENHUM campo carrega valor de célula: Recusas é
// []Ocorrencia (coordenada + motivo fechado), Candidatos referencia
// PessoaResolvida por índice, CandidatosDecisao.Registrados só tem pessoaId
// — o mecanismo de "coordenada, nunca conteúdo" vem de tipos que não TÊM
// onde guardar conteúdo, não de disciplina de quem escreve o relatório.
type Relatorio struct {
	// ContatosDivergentes: existentes com contato diferente do da planilha,
	// mantido (Architect.md §D11/§D12). pessoaId + coordenadas, sem valor.
	ContatosDivergentes []ContatoDivergente
	Destino             string
	// Fonte é a fonte desta execução (Architect.md §D1/§D12) — "" só no
	// Relatorio de um teste que não a preencheu (nunca em produção, onde
	// --fonte é obrigatória).
	Fonte       string
	Simulado    bool
	IniciadoEm  time.Time
	TerminadoEm time.Time

	// Status é o campo homônimo do documento `importacoes` (Architect.md
	// §D12): "" antes de terminar (o doc nasce com "em-andamento" direto no
	// Firestore, não aqui) → "concluida" | "concluida-com-divergencia" |
	// "falhou-antes-de-escrever" | "interrompida".
	Status string

	// ConferenciaID/DigitalCatalogo/Backup/PoliticaGuardas espelham os
	// campos homônimos do documento `importacoes` (Architect.md §D12) —
	// proveniência da execução, não dado de negócio.
	ConferenciaID   string
	DigitalCatalogo string
	Backup          string
	PoliticaGuardas map[string]string

	// Conferencia é a conferência que ESTE ensaio gerou (Architect.md §D7,
	// §D9 passo 6: "Ensaio: emite a conferência + relatório e retorna
	// aqui") — nil fora de --simular. cmd/importar/main.go é quem
	// efetivamente grava o JSON/.md em disco (via EmitirConferencia),
	// porque é ele quem resolve `--dados`/`--raiz`; Executar só monta o
	// valor (spec divergence documentada aqui: Architect.md não define o
	// mecanismo de transporte entre Executar e a escrita em disco —
	// `OpcoesExecucao` não carrega `--dados` de propósito, R1-N2).
	Conferencia *ConferenciaGravada

	// Contagens: coleção → quantidade efetivamente escrita (registros do
	// módulo, Architect.md §D12 campo "contagens").
	Contagens map[string]int

	// Apagados: coleção → quantidade apagada pelo reset (Architect.md §D3,
	// §D12 campo "apagados"). Vazio numa execução simulada (o reset não
	// roda em --simular).
	Apagados map[string]int

	// Recusas: toda Ocorrencia de recusa, de todos os arquivos.
	Recusas []Ocorrencia

	// GuardasSuspensas: BR → quantas COORDENADAS distintas a guarda teria
	// recusado (cardinalidade de conjunto, não contagem de notificação —
	// R2-F5: o mesmo par (BR, Coordenada) nunca conta duas vezes, mesmo sob
	// retry de transação).
	GuardasSuspensas map[string]int

	// Pessoas e Candidatos vêm de ResolverIdentidade; Pessoas[i].PessoaID é
	// preenchido pelo orquestrador DEPOIS de CreatePessoa.
	Pessoas    []PessoaResolvida
	Candidatos []CandidatoMesclagem

	// PessoasStats/CandidatosDecisao/Procedencia/AssumiuDe são novos em
	// Passo 18 (Architect.md §D12) — populados pela orquestração (Passo 19)
	// depois de AplicarDecisoes e da fase de pessoas; zero-value numa
	// execução que não os preencheu (ex.: os testes de unidade dos
	// executores, Passos 15-17).
	PessoasStats      EstatisticasPessoas
	CandidatosDecisao EstatisticasCandidatos
	// Procedencia é a mesma gravada por trava.GravarProcedencia (§D9 passo
	// 11b) — pessoa final de cada grupo desta execução, por estado de
	// telefone.
	Procedencia ProcedenciaCarga
	// AssumiuDe é o execucaoId da execução interrompida, se esta execução
	// assumiu uma trava (Architect.md §D8/§D12).
	AssumiuDe string

	ColunasIgnoradas []string
	LinhasDeTemplate int
	Avisos           []string
}

// NovoRelatorio inicia um Relatorio no início da execução.
func NovoRelatorio(destino string, simulado bool) *Relatorio {
	return &Relatorio{
		Destino:          destino,
		Simulado:         simulado,
		IniciadoEm:       time.Now(),
		Contagens:        map[string]int{},
		GuardasSuspensas: map[string]int{},
	}
}

// GuardaSuspensa implementa carga.Observador — conta por COORDENADA, não por
// notificação (R2-F5). O orquestrador informa a coordenada em voo via
// ObservarCoordenada antes de cada chamada de service; sem uma coordenada em
// voo, o aviso é ignorado (nunca deveria acontecer fora de um bug de
// programação — o comentário existe para não silenciar em produção com um
// panic).
type observadorDeGuarda struct {
	relatorio       *Relatorio
	coordenadaEmVoo Coordenada
	vistos          map[string]map[Coordenada]struct{}
}

// NovoObservador cria o Observador que o orquestrador instala em
// almoco.Service/atendimento.Service via DefinirPoliticaDeData.
func NovoObservador(r *Relatorio) *observadorDeGuarda {
	return &observadorDeGuarda{relatorio: r, vistos: map[string]map[Coordenada]struct{}{}}
}

// ObservarCoordenada anuncia qual coordenada está "em voo" antes da próxima
// chamada de service — é o que permite ao Observador saber A QUE linha um
// aviso de guarda suspensa se refere, sem que o código de domínio precise
// conhecer o conceito de Coordenada.
func (o *observadorDeGuarda) ObservarCoordenada(c Coordenada) {
	o.coordenadaEmVoo = c
}

// GuardaSuspensa é chamado por carga.Politica.Suspensa. Conta por
// (BR, Coordenada) — duas notificações da mesma dupla colapsam em uma.
func (o *observadorDeGuarda) GuardaSuspensa(br string) {
	if o.vistos[br] == nil {
		o.vistos[br] = map[Coordenada]struct{}{}
	}
	if _, ja := o.vistos[br][o.coordenadaEmVoo]; ja {
		return
	}
	o.vistos[br][o.coordenadaEmVoo] = struct{}{}
	o.relatorio.GuardasSuspensas[br] = len(o.vistos[br])
}

// AreaDeDados devolve o diretório de artefatos (<dados>/relatorios/),
// criando-o se não existir, e recusando qualquer caminho fora da árvore de
// `dados` (Architect.md §D1/§D8, R1-B5: caminho resolvido absoluto, não
// prefixo de string).
func AreaDeDados(dados string) (string, error) {
	dadosAbs, err := filepath.Abs(dados)
	if err != nil {
		return "", fmt.Errorf("importacao: resolvendo --dados: %w", err)
	}
	relatorios := filepath.Join(dadosAbs, "relatorios")
	if err := os.MkdirAll(relatorios, 0o755); err != nil {
		return "", fmt.Errorf("importacao: criando %s: %w", relatorios, err)
	}
	return relatorios, nil
}

// caminhoDentroDeArea confirma que um caminho de artefato está DENTRO da
// árvore de `raizPermitida`, comparando caminhos absolutos resolvidos — nunca
// por prefixo de string (Architect.md §D8, R1-B5).
func caminhoDentroDeArea(caminho, raizPermitida string) error {
	caminhoAbs, err := filepath.Abs(caminho)
	if err != nil {
		return err
	}
	raizAbs, err := filepath.Abs(raizPermitida)
	if err != nil {
		return err
	}
	rel, err := filepath.Rel(raizAbs, caminhoAbs)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return fmt.Errorf("importacao: recusa escrever %q fora da área de dados %q", filepath.Base(caminho), raizAbs)
	}
	return nil
}

// Escrever grava o relatório em <dados>/relatorios/importacao-<timestamp>.md.
// Recusa escrever fora da árvore de `dados` (checagem em caminho absoluto).
// TotalDocumentos soma as contagens de todas as coleções — usado só para
// montar o desafio da Barreira 4 (GerarDesafio).
func (r *Relatorio) TotalDocumentos() int {
	total := 0
	for _, n := range r.Contagens {
		total += n
	}
	return total
}

func (r *Relatorio) Escrever(dados string) (string, error) {
	dir, err := AreaDeDados(dados)
	if err != nil {
		return "", err
	}
	nome := fmt.Sprintf("importacao-%s.md", r.IniciadoEm.Format("2006-01-02T15-04-05"))
	caminho := filepath.Join(dir, nome)
	if err := caminhoDentroDeArea(caminho, dados); err != nil {
		return "", err
	}
	if err := os.WriteFile(caminho, []byte(r.Renderizar()), 0o644); err != nil {
		return "", fmt.Errorf("importacao: escrevendo relatório: %w", err)
	}
	return caminho, nil
}

// Renderizar produz o Markdown do relatório — pt-BR, sem NENHUM valor de
// célula (Architect.md §D8). O teste que prova isso é redacao_test.go.
func (r *Relatorio) Renderizar() string {
	var b strings.Builder

	fmt.Fprintf(&b, "# Relatório de importação — %s\n\n", r.IniciadoEm.Format("2006-01-02 15:04:05"))
	fmt.Fprintf(&b, "- Destino: `%s`\n", r.Destino)
	if r.Fonte != "" {
		fmt.Fprintf(&b, "- Fonte: `%s`\n", r.Fonte)
	}
	if r.Status != "" {
		fmt.Fprintf(&b, "- Status: `%s`\n", r.Status)
	}
	if r.AssumiuDe != "" {
		fmt.Fprintf(&b, "- Assumiu a trava de: `%s`\n", r.AssumiuDe)
	}
	if r.Simulado {
		b.WriteString("- **Simulação — nada foi escrito.**\n")
	}
	fmt.Fprintf(&b, "- Iniciado em: %s\n", r.IniciadoEm.Format(time.RFC3339))
	if !r.TerminadoEm.IsZero() {
		fmt.Fprintf(&b, "- Terminado em: %s\n", r.TerminadoEm.Format(time.RFC3339))
	}
	b.WriteString("\n")

	b.WriteString("## Contagens por coleção\n\n")
	colecoes := make([]string, 0, len(r.Contagens))
	for c := range r.Contagens {
		colecoes = append(colecoes, c)
	}
	sort.Strings(colecoes)
	if len(colecoes) == 0 {
		b.WriteString("(nenhuma escrita)\n")
	}
	for _, c := range colecoes {
		fmt.Fprintf(&b, "- `%s`: %d\n", c, r.Contagens[c])
	}
	b.WriteString("\n")

	b.WriteString("## Apagados (reset do módulo)\n\n")
	apagadas := make([]string, 0, len(r.Apagados))
	for c := range r.Apagados {
		apagadas = append(apagadas, c)
	}
	sort.Strings(apagadas)
	if len(apagadas) == 0 {
		b.WriteString("(nenhum — simulação ou primeira carga da fonte)\n")
	}
	for _, c := range apagadas {
		fmt.Fprintf(&b, "- `%s`: %d\n", c, r.Apagados[c])
	}
	b.WriteString("\n")

	b.WriteString("## Pessoas (criadas/ligadas)\n\n")
	fmt.Fprintf(&b, "- Criadas: %d\n", r.PessoasStats.Criadas)
	fmt.Fprintf(&b, "- Ligadas a existentes: %d\n", r.PessoasStats.Ligadas)
	b.WriteString("\n")

	b.WriteString("## Contatos\n\n")
	fmt.Fprintf(&b, "- Preenchidos: %d\n", r.PessoasStats.ContatosPreenchidos)
	fmt.Fprintf(&b, "- Não preenchidos (já tinham contato): %d\n", r.PessoasStats.ContatosNaoPreenchidos)
	fmt.Fprintf(&b, "- Divergentes (contato existente diferente do da planilha, mantido): %d\n", r.PessoasStats.ContatosDivergentes)
	for _, d := range r.ContatosDivergentes {
		fmt.Fprintf(&b, "  - pessoaId=%s —", d.PessoaID)
		for _, c := range d.Coordenadas {
			fmt.Fprintf(&b, " %s/%s linha %d;", c.Arquivo, c.Aba, c.Linha)
		}
		b.WriteString("\n")
	}
	b.WriteString("\n")

	b.WriteString("## Decisões da conferência\n\n")
	fmt.Fprintf(&b, "- Aprovadas: %d\n", r.CandidatosDecisao.Aprovados)
	fmt.Fprintf(&b, "- Recusadas: %d\n", r.CandidatosDecisao.Recusados)
	fmt.Fprintf(&b, "- Pendentes: %d\n", r.CandidatosDecisao.Pendentes)
	if len(r.CandidatosDecisao.Registrados) == 0 {
		b.WriteString("- Candidatos a mesclagem registrados: (nenhum)\n")
	} else {
		fmt.Fprintf(&b, "- Candidatos a mesclagem registrados (leve a `/pessoas/merge`):\n")
		for _, c := range r.CandidatosDecisao.Registrados {
			fmt.Fprintf(&b, "  - pessoaId=%s ↔ pessoaId=%s — %s\n", c.A, c.B, c.Motivo)
		}
	}
	b.WriteString("\n")

	b.WriteString("## Recusas\n\n")
	if len(r.Recusas) == 0 {
		b.WriteString("(nenhuma)\n")
	} else {
		porMotivo := map[string][]Ocorrencia{}
		for _, o := range r.Recusas {
			porMotivo[o.Motivo] = append(porMotivo[o.Motivo], o)
		}
		motivos := make([]string, 0, len(porMotivo))
		for m := range porMotivo {
			motivos = append(motivos, m)
		}
		sort.Strings(motivos)
		for _, m := range motivos {
			ocs := porMotivo[m]
			fmt.Fprintf(&b, "- **%s** — %d linha(s)\n", m, len(ocs))
			for _, o := range ocs {
				linha := fmt.Sprintf("%s/%s linha %d", o.Coord.Arquivo, o.Coord.Aba, o.Coord.Linha)
				if o.Coord.Coluna != "" {
					linha += " coluna " + o.Coord.Coluna
				}
				if o.BR != "" {
					linha += " (" + o.BR + ")"
				}
				fmt.Fprintf(&b, "  - %s\n", linha)
			}
		}
	}
	b.WriteString("\n")

	b.WriteString("## Guardas de data suspensas\n\n")
	if len(r.GuardasSuspensas) == 0 {
		b.WriteString("(nenhuma — política efetiva é \"aplicar\" para todas as guardas configuráveis)\n")
	} else {
		brs := make([]string, 0, len(r.GuardasSuspensas))
		for br := range r.GuardasSuspensas {
			brs = append(brs, br)
		}
		sort.Strings(brs)
		for _, br := range brs {
			fmt.Fprintf(&b, "- `%s`: %d linha(s) que teria(m) recusado\n", br, r.GuardasSuspensas[br])
		}
	}
	b.WriteString("\n")

	b.WriteString("## Candidatos a mesclagem\n\n")
	if len(r.Candidatos) == 0 {
		b.WriteString("(nenhum)\n")
	} else {
		for _, c := range r.Candidatos {
			fmt.Fprintf(&b, "- %s:\n", c.Motivo)
			for _, idx := range c.Grupo {
				if idx < 0 || idx >= len(r.Pessoas) {
					continue
				}
				p := r.Pessoas[idx]
				id := p.PessoaID
				if id == "" {
					id = "(não escrita — simulação)"
				}
				fmt.Fprintf(&b, "  - pessoaId=%s, %d ocorrência(s)\n", id, len(p.Ocorrencias))
				for _, o := range p.Ocorrencias {
					fmt.Fprintf(&b, "    - %s/%s linha %d\n", o.Coord.Arquivo, o.Coord.Aba, o.Coord.Linha)
				}
			}
		}
	}
	b.WriteString("\n")

	b.WriteString("## Colunas sem destino (ignoradas)\n\n")
	if len(r.ColunasIgnoradas) == 0 {
		b.WriteString("(nenhuma)\n")
	} else {
		colunas := append([]string{}, r.ColunasIgnoradas...)
		sort.Strings(colunas)
		for _, c := range colunas {
			fmt.Fprintf(&b, "- %s\n", c)
		}
	}
	b.WriteString("\n")

	fmt.Fprintf(&b, "## Linhas de template puladas\n\n%d (não são recusa — grade pré-impressa nunca preenchida)\n\n", r.LinhasDeTemplate)

	b.WriteString("## Avisos\n\n")
	if len(r.Avisos) == 0 {
		b.WriteString("(nenhum)\n")
	} else {
		for _, a := range r.Avisos {
			fmt.Fprintf(&b, "- %s\n", a)
		}
	}

	return b.String()
}
