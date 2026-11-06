package importacao

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/jassg-to/e-vinha/backend/internal/carga"
)

// projetoProducaoNome é só o NOME impresso no desafio (Barreira 4) — não é o
// identificador de projeto usado para conectar (esse vive só em
// carga/producao.go). Repeti-lo aqui em texto é seguro: é público (aparece
// no runbook, no console da operadora) e nunca decide destino nenhum.
const projetoProducaoNome = "evinha-6fc89"

// versaoConferenciaAtual é o formato v2 (Architect.md §D7) — itens com
// nomes e decisão, por fonte (não mais três hashes).
const versaoConferenciaAtual = 2

// LadoConferenciaJSON é UM lado de um ItemConferenciaJSON — "planilha"
// (grupo desta carga, com nome e coordenadas) ou "existente" (pessoa já no
// catálogo, com nome e pessoaId). NUNCA tem telefone/contato (Q4i:
// exceção a "coordenada, nunca conteúdo" é só o NOME, nada além disso).
type LadoConferenciaJSON struct {
	Tipo        string   `json:"tipo"` // "planilha" | "existente"
	Nome        string   `json:"nome"`
	Coordenadas []string `json:"coordenadas,omitempty"` // só "planilha"
	PessoaID    string   `json:"pessoaId,omitempty"`    // só "existente"
}

// ItemConferenciaJSON é a forma persistida de um ItemConferencia — com os
// nomes dos dois lados (Q4i) e o campo editável `decisao`.
type ItemConferenciaJSON struct {
	Codigo  string              `json:"codigo"`
	ID      string              `json:"id"`
	Motivo  string              `json:"motivo"`
	LadoA   LadoConferenciaJSON `json:"ladoA"`
	LadoB   LadoConferenciaJSON `json:"ladoB"`
	Decisao string              `json:"decisao"`
}

// PrevistoJSON é o resumo numérico mostrado no topo da conferência — com as
// decisões PADRÃO (Architect.md §D7).
type PrevistoJSON struct {
	PessoasNovas        int `json:"pessoasNovas"`
	LigadasAExistentes  int `json:"ligadasAExistentes"`
	ContatosPreenchidos int `json:"contatosPreenchidos"`
	Colisoes            int `json:"colisoes"`
}

// ConferenciaGravada é o shape v2 persistido em
// <dados>/relatorios/conferencia-<fonte>-<ts>.json (Architect.md §D7) —
// emitido por `--simular` em TODO destino e revalidado por `--producao`
// (sem --simular).
type ConferenciaGravada struct {
	Versao          int               `json:"versao"`
	ConferenciaID   string            `json:"conferenciaId"`
	Destino         string            `json:"destino"`
	Fonte           string            `json:"fonte"`
	GeradoEm        time.Time         `json:"geradoEm"`
	HashFonte       string            `json:"hashFonte"`
	DigitalCatalogo string            `json:"digitalCatalogo"`
	ContagemModulo  ContagemModulo    `json:"contagemModulo"`
	Politica        map[string]string `json:"politica"` // BR → "aplicar"|"suspender"
	// UltimaCarga é o execucaoId apontado por
	// importacaoControle/ultimaCarga_<fonte> no momento do ensaio — "" se
	// não houver carga anterior desta fonte. As LISTAS de ids (comTelefone/
	// semTelefone) entram só no hash (ConferenciaID), nunca aqui — não são
	// conteúdo que a conferência precise mostrar.
	UltimaCarga string       `json:"ultimaCarga"`
	Previsto    PrevistoJSON `json:"previsto"`
	// Desafio é uma PRÉVIA, com as decisões padrão (Architect.md §D7,
	// harden R1-B2) — NÃO é mais o texto exato a digitar. A execução real
	// recalcula o desafio a partir da Resolucao (depois das decisões
	// aplicadas) e é ESSE texto recalculado que ConfirmarDesafio confere.
	Desafio string                `json:"desafio"`
	Itens   []ItemConferenciaJSON `json:"itens"`
}

// GerarDesafio monta o texto da Barreira 4 — derivado da carga, sem nada
// para memorizar de antemão (Architect.md §D7/§D10). Existe para as três
// fontes, sempre nomeia o reset (inclusive "apagar 0 documentos" na
// primeira carga) e não depende de data de evento.
func GerarDesafio(fonte Fonte, apagar, pessoasNovas int) string {
	return fmt.Sprintf("recarregar %s em %s · apagar %d documentos · %d pessoas novas", fonte, projetoProducaoNome, apagar, pessoasNovas)
}

// PoliticaParaMapa converte a política efetiva (as 4 BRs) para o mapa
// string→string que vai no JSON e no documento de `importacoes` — nunca
// carga.Regra diretamente, para o JSON não depender do tipo interno do
// pacote carga.
func PoliticaParaMapa(pol carga.Politica) map[string]string {
	m := make(map[string]string, len(carga.BRsConfiguraveis))
	for _, br := range carga.BRsConfiguraveis {
		m[br] = string(pol.De(br))
	}
	return m
}

func politicaMapaIgual(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

// ladoDoGrupo monta o LadoConferenciaJSON "planilha" a partir de um grupo
// (Q4i: nome, nunca telefone).
func ladoDoGrupo(g PessoaResolvida) LadoConferenciaJSON {
	coords := make([]string, len(g.Ocorrencias))
	for i, o := range g.Ocorrencias {
		coords[i] = fmt.Sprintf("%s/%s linha %d", o.Coord.Arquivo, o.Coord.Aba, o.Coord.Linha)
	}
	return LadoConferenciaJSON{Tipo: "planilha", Nome: g.Nome, Coordenadas: coords}
}

// ladoDaExistente monta o LadoConferenciaJSON "existente" (Q4i: nome, nunca
// telefone — NomeExibicao é a única leitura do catálogo permitida aqui).
func ladoDaExistente(catalogo Catalogo, pessoaID string) LadoConferenciaJSON {
	return LadoConferenciaJSON{Tipo: "existente", Nome: catalogo.NomeExibicao(pessoaID), PessoaID: pessoaID}
}

// MontarConferenciaGravada monta o valor v2 a partir do Plano (Passo 10) e
// do Catalogo (para os nomes das existentes, Q4i) — usado tanto pelo
// ensaio (grava) quanto, implicitamente, pela execução real (que recalcula
// o Plano e compara ConferenciaID, sem precisar remontar o JSON).
func MontarConferenciaGravada(destino string, plano Plano, catalogo Catalogo) ConferenciaGravada {
	resolucaoPadrao, _ := AplicarDecisoes(plano, nil) // decisões padrão = tudo pendente; nunca erra (nenhuma aprovação = nenhuma união)

	itens := make([]ItemConferenciaJSON, len(plano.Itens))
	for i, it := range plano.Itens {
		ladoA := ladoDoLado(it.LadoA, plano, catalogo)
		ladoB := ladoDoLado(it.LadoB, plano, catalogo)
		itens[i] = ItemConferenciaJSON{
			Codigo: it.Codigo, ID: it.ID, Motivo: it.Motivo,
			LadoA: ladoA, LadoB: ladoB, Decisao: string(DecisaoPendente),
		}
	}

	ligadas := 0
	for _, chave := range resolucaoPadrao.ChaveFinalPorGrupo {
		if !strings.HasPrefix(chave, "novo:") {
			ligadas++
		}
	}

	apagar := 0
	for _, n := range plano.ContagemModulo {
		apagar += n
	}

	return ConferenciaGravada{
		Versao: versaoConferenciaAtual, ConferenciaID: plano.ConferenciaID(),
		Destino: destino, Fonte: plano.Fonte, GeradoEm: time.Now().UTC(),
		HashFonte: plano.HashFonte, DigitalCatalogo: plano.DigitalCatalogo,
		ContagemModulo: plano.ContagemModulo, Politica: plano.Politica,
		UltimaCarga: plano.UltimaCarga.ExecucaoID,
		Previsto: PrevistoJSON{
			PessoasNovas: len(resolucaoPadrao.Novas), LigadasAExistentes: ligadas,
			ContatosPreenchidos: len(resolucaoPadrao.Preenchimentos), Colisoes: len(plano.ColisoesPrevistas),
		},
		Desafio: GerarDesafio(Fonte(plano.Fonte), apagar, len(resolucaoPadrao.Novas)),
		Itens:   itens,
	}
}

func ladoDoLado(l Lado, plano Plano, catalogo Catalogo) LadoConferenciaJSON {
	if l.ehExistente() {
		return ladoDaExistente(catalogo, l.PessoaID)
	}
	return ladoDoGrupo(plano.Grupos[l.Grupo])
}

// EmitirConferencia grava o JSON (+ um .md legível ao lado) em
// <dados>/relatorios/conferencia-<fonte>-<timestamp>.json. Nunca escreve
// fora da árvore de `dados` — mesma checagem de Relatorio.Escrever.
func EmitirConferencia(dados string, c ConferenciaGravada) (caminhoJSON string, err error) {
	dir, err := AreaDeDados(dados)
	if err != nil {
		return "", err
	}
	base := fmt.Sprintf("conferencia-%s-%s", c.Fonte, c.GeradoEm.Format("2006-01-02T15-04-05"))
	caminhoJSON = filepath.Join(dir, base+".json")
	if err := caminhoDentroDeArea(caminhoJSON, dados); err != nil {
		return "", err
	}

	bytes, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return "", fmt.Errorf("importacao: montando JSON de conferência: %w", err)
	}
	if err := os.WriteFile(caminhoJSON, bytes, 0o644); err != nil {
		return "", fmt.Errorf("importacao: escrevendo conferência: %w", err)
	}

	caminhoMD := filepath.Join(dir, base+".md")
	if err := os.WriteFile(caminhoMD, []byte(renderizarConferenciaMD(c)), 0o644); err != nil {
		return "", fmt.Errorf("importacao: escrevendo resumo de conferência: %w", err)
	}

	return caminhoJSON, nil
}

func renderizarConferenciaMD(c ConferenciaGravada) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Conferência — %s (%s)\n\n", c.Fonte, c.GeradoEm.Format("2006-01-02 15:04:05"))
	fmt.Fprintf(&b, "- Destino: `%s`\n", c.Destino)
	fmt.Fprintf(&b, "- Gerado em: %s\n\n", c.GeradoEm.Format(time.RFC3339))

	b.WriteString("## Resumo (com as decisões padrão)\n\n")
	fmt.Fprintf(&b, "- Pessoas novas: %d\n", c.Previsto.PessoasNovas)
	fmt.Fprintf(&b, "- Ligadas a existentes: %d\n", c.Previsto.LigadasAExistentes)
	fmt.Fprintf(&b, "- Contatos preenchidos: %d\n", c.Previsto.ContatosPreenchidos)
	fmt.Fprintf(&b, "- Colisões previstas: %d\n\n", c.Previsto.Colisoes)

	b.WriteString("## Contagem do módulo (o que será apagado)\n\n")
	colecoes := make([]string, 0, len(c.ContagemModulo))
	for col := range c.ContagemModulo {
		colecoes = append(colecoes, col)
	}
	sort.Strings(colecoes)
	for _, col := range colecoes {
		fmt.Fprintf(&b, "- `%s`: %d\n", col, c.ContagemModulo[col])
	}
	b.WriteString("\n## Política de guardas de data\n\n")
	brs := make([]string, 0, len(c.Politica))
	for br := range c.Politica {
		brs = append(brs, br)
	}
	sort.Strings(brs)
	for _, br := range brs {
		fmt.Fprintf(&b, "- `%s`: %s\n", br, c.Politica[br])
	}

	fmt.Fprintf(&b, "\n## Desafio (prévia — com as decisões padrão; o texto final é mostrado na execução)\n\n%s\n", c.Desafio)

	fmt.Fprintf(&b, "\n## Itens (%d) — edite `decisao` no JSON: \"pendente\" | \"aprovar\" | \"recusar\"\n\n", len(c.Itens))
	if len(c.Itens) == 0 {
		b.WriteString("(nenhum)\n")
	}
	for _, it := range c.Itens {
		fmt.Fprintf(&b, "- **%s** (`%s`) — %s\n", it.Codigo, it.Decisao, it.Motivo)
		fmt.Fprintf(&b, "  - planilha: %s", it.LadoA.Nome)
		if it.LadoA.Tipo == "planilha" {
			fmt.Fprintf(&b, " (%s)", strings.Join(it.LadoA.Coordenadas, "; "))
		}
		b.WriteString("\n")
		fmt.Fprintf(&b, "  - existente: %s", it.LadoB.Nome)
		if it.LadoB.Tipo == "existente" {
			fmt.Fprintf(&b, " (pessoaId=%s)", it.LadoB.PessoaID)
		}
		b.WriteString("\n")
	}

	return b.String()
}

// LerConferencia lê e faz o parse do JSON apontado por --conferido.
func LerConferencia(caminho string) (ConferenciaGravada, error) {
	bytes, err := os.ReadFile(caminho)
	if err != nil {
		return ConferenciaGravada{}, fmt.Errorf("importacao: lendo --conferido: %w", err)
	}
	var c ConferenciaGravada
	if err := json.Unmarshal(bytes, &c); err != nil {
		return ConferenciaGravada{}, fmt.Errorf("importacao: --conferido não é um JSON de conferência válido: %w", err)
	}
	return c, nil
}

// ValidarDecisoes valida o `decisao` de cada item do arquivo contra o
// Plano RECALCULADO (Architect.md §D7) e devolve o mapa pronto para
// AplicarDecisoes. Toda recusa nomeia o `codigo`.
func ValidarDecisoes(conf ConferenciaGravada, planoAgora Plano) (map[string]Decisao, error) {
	planoPorID := make(map[string]ItemConferencia, len(planoAgora.Itens))
	for _, it := range planoAgora.Itens {
		planoPorID[it.ID] = it
	}

	vistos := make(map[string]bool, len(conf.Itens))
	decisoes := make(map[string]Decisao, len(conf.Itens))
	for _, it := range conf.Itens {
		switch Decisao(it.Decisao) {
		case DecisaoPendente, DecisaoAprovar, DecisaoRecusar:
		default:
			return nil, fmt.Errorf("importacao: item %s: valor de decisão %q inválido — use \"pendente\", \"aprovar\" ou \"recusar\"", it.Codigo, it.Decisao)
		}
		itemPlano, existe := planoPorID[it.ID]
		if !existe {
			return nil, fmt.Errorf("importacao: item %s (id %s) não existe mais no plano recalculado — rode o ensaio de novo", it.Codigo, it.ID)
		}
		if itemPlano.Codigo != it.Codigo {
			return nil, fmt.Errorf(
				"importacao: o item de id %s tem código %s no arquivo, mas %s no plano recalculado — "+
					"código e id trocados (arquivo editado à mão?), rode o ensaio de novo", it.ID, it.Codigo, itemPlano.Codigo,
			)
		}
		vistos[it.ID] = true
		decisoes[it.ID] = Decisao(it.Decisao)
	}
	for _, it := range planoAgora.Itens {
		if !vistos[it.ID] {
			return nil, fmt.Errorf("importacao: item %s do plano recalculado não está no arquivo de decisões — rode o ensaio de novo", it.Codigo)
		}
	}
	return decisoes, nil
}

// DiagnosticarDivergencia compara a conferência gravada contra o Plano
// recalculado sob a trava (Barreira 3b, Architect.md §D7) e nomeia QUAL
// componente divergiu — nunca um "algo mudou" genérico quando dá para ser
// específico.
func DiagnosticarDivergencia(conf ConferenciaGravada, planoAgora Plano) string {
	if conf.HashFonte != planoAgora.HashFonte {
		return "a planilha mudou"
	}
	if conf.DigitalCatalogo != planoAgora.DigitalCatalogo {
		return "o catálogo de pessoas mudou desde o ensaio (pessoa criada, mesclada ou editada)"
	}
	for col, n := range planoAgora.ContagemModulo {
		if conf.ContagemModulo[col] != n {
			return fmt.Sprintf("o módulo tem %d documentos em %q agora, o ensaio viu %d", n, col, conf.ContagemModulo[col])
		}
	}
	for col, n := range conf.ContagemModulo {
		if planoAgora.ContagemModulo[col] != n {
			return fmt.Sprintf("o módulo tem %d documentos em %q agora, o ensaio viu %d", planoAgora.ContagemModulo[col], col, n)
		}
	}
	if conf.UltimaCarga != planoAgora.UltimaCarga.ExecucaoID {
		return "a última carga desta fonte mudou desde o ensaio"
	}
	return "o importador mudou desde o ensaio"
}

// MontarOpcoesProducao é a "revalidação" da Barreira 3a (Architect.md §D7):
// carrega o --conferido e monta o carga.OpcoesProducao que AbrirProducao
// compara — toda a DECISÃO de aceitar/recusar mora em carga.AbrirProducao
// (testado em carga/producao_test.go), não aqui. Confere `fonte` e
// `versao` — checagens que só fazem sentido aqui, porque carga.AbrirProducao
// não conhece o conceito de fonte.
//
// `hashAtual` já vem PRONTO (sha256 do snapshot da FONTE lido AGORA, via
// FonteLida.Hash) — esta função NÃO toca planilha nem disco (R2-F1).
//
// Devolve também a ConferenciaGravada lida: é ela que o chamador DEVE passar a
// OpcoesExecucao.Conferencia, senão decisões, Barreira 3b e desafio recalculado
// não valem (EvalReport finding 1).
//
// Deixa de devolver o desafio esperado (harden R1-B2): a execução real
// recalcula o desafio a partir da Resolucao, depois das decisões aplicadas
// — não do JSON, que é só prévia.
func MontarOpcoesProducao(
	caminhoConferido string,
	fonte Fonte,
	hashAtual string,
	politicaAgora carga.Politica,
	guardasColetiva bool,
	backup string,
) (carga.OpcoesProducao, ConferenciaGravada, error) {
	conf, err := LerConferencia(caminhoConferido)
	if err != nil {
		return carga.OpcoesProducao{}, ConferenciaGravada{}, err
	}
	if conf.Versao != versaoConferenciaAtual {
		return carga.OpcoesProducao{}, ConferenciaGravada{}, fmt.Errorf(
			"importacao: --conferido está na versão %d, esta versão do importador espera %d — rode o ensaio de novo",
			conf.Versao, versaoConferenciaAtual,
		)
	}
	if conf.Fonte != string(fonte) {
		return carga.OpcoesProducao{}, ConferenciaGravada{}, fmt.Errorf(
			"importacao: --conferido é da fonte %q, mas --fonte pedida nesta execução é %q — rode o ensaio de novo com a fonte certa",
			conf.Fonte, fonte,
		)
	}

	politicaAgoraRegra := make(map[string]carga.Regra, len(carga.BRsConfiguraveis))
	for _, br := range carga.BRsConfiguraveis {
		politicaAgoraRegra[br] = politicaAgora.De(br)
	}

	return carga.OpcoesProducao{
		Conferencia: carga.Conferencia{
			Destino:      conf.Destino,
			GeradoEm:     conf.GeradoEm,
			HashesFontes: map[string]string{string(fonte): conf.HashFonte},
			Politica:     politicaMapaParaRegra(conf.Politica),
			Desafio:      conf.Desafio,
		},
		HashesAtuais:    map[string]string{string(fonte): hashAtual},
		PoliticaAgora:   politicaAgoraRegra,
		GuardasColetiva: guardasColetiva,
		Backup:          backup,
	}, conf, nil
}

// politicaMapaParaRegra converte de volta o mapa persistido (string→string)
// para map[string]carga.Regra, para comparação com carga.OpcoesProducao.PoliticaAgora.
func politicaMapaParaRegra(m map[string]string) map[string]carga.Regra {
	r := make(map[string]carga.Regra, len(m))
	for br, v := range m {
		r[br] = carga.Regra(v)
	}
	return r
}

// ValidarConferenciaLocal roda as MESMAS checagens de MontarOpcoesProducao
// (versão, fonte, destino, hashFonte, política) SEM a janela de tempo —
// para os destinos de teste, onde `--conferido` é opcional mas, quando
// vem, passa pelas mesmas barreiras (Architect.md §D7, exceto a idade da
// conferência, que só protege produção).
func ValidarConferenciaLocal(caminhoConferido string, fonte Fonte, destino string, hashAtual string, politicaAgora carga.Politica) (ConferenciaGravada, error) {
	conf, err := LerConferencia(caminhoConferido)
	if err != nil {
		return ConferenciaGravada{}, err
	}
	if conf.Versao != versaoConferenciaAtual {
		return ConferenciaGravada{}, fmt.Errorf(
			"importacao: --conferido está na versão %d, esta versão do importador espera %d — rode o ensaio de novo",
			conf.Versao, versaoConferenciaAtual,
		)
	}
	if conf.Fonte != string(fonte) {
		return ConferenciaGravada{}, fmt.Errorf(
			"importacao: --conferido é da fonte %q, mas --fonte pedida nesta execução é %q", conf.Fonte, fonte,
		)
	}
	if conf.Destino != destino {
		return ConferenciaGravada{}, fmt.Errorf(
			"importacao: --conferido é do destino %q, mas esta execução é em %q", conf.Destino, destino,
		)
	}
	if conf.HashFonte != hashAtual {
		return ConferenciaGravada{}, fmt.Errorf("importacao: a planilha mudou desde o ensaio — rode `importar --simular` de novo")
	}
	politicaAgoraMapa := PoliticaParaMapa(politicaAgora)
	if !politicaMapaIgual(conf.Politica, politicaAgoraMapa) {
		return ConferenciaGravada{}, fmt.Errorf(
			"importacao: a política de guardas de data pedida agora é diferente da conferida na simulação — " +
				"rode o ensaio de novo com as mesmas flags --guarda-de-data",
		)
	}
	return conf, nil
}
