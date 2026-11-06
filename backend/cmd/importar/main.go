// Command importar é o importador de dados reais 2026
// (specs/archive/2026-09-05-importacao-dados-reais-2026, estendido por
// specs/archive/2026-09-27-importador-fonte-google-sheets e specs/archive/2026-10-06-import-modular-por-fonte).
// Binário FINO de propósito: flags, leitura de confirmação em stdin, exit
// codes, impressão. Nenhuma decisão de negócio mora aqui — tudo isso vive em
// internal/importacao, internal/googlesheets e internal/carga, testável sem
// este binário.
//
// NÃO chama godotenv.Load(), diferente de cmd/server/main.go — de propósito
// (Architect.md §Contrato de CLI): backend/.env distribui
// FIRESTORE_EMULATOR_HOST, e carregá-lo faria todo --producao rodado de
// dentro de backend/ morrer na Barreira 1 por um motivo que a operadora não
// veria. O ambiente deste binário é exatamente o que a operadora digitou,
// nada mais — inclusive EVINHA_CREDENCIAL_GOOGLE_SHEETS e
// EVINHA_CREDENCIAL_PRODUCAO, que têm de estar no ambiente da invocação.
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/jassg-to/e-vinha/backend/internal/carga"
	"github.com/jassg-to/e-vinha/backend/internal/googlesheets"
	"github.com/jassg-to/e-vinha/backend/internal/importacao"
)

// timeoutBusca é o prazo da fase de leitura da planilha (abrir o cliente +
// guarda de abas + baixar a fonte), pedido pelo Architect.md §D10: "timeout
// explícito no context da busca (60s) para que uma rede pendurada falhe em
// vez de travar sem sinal". Desde a importação por fonte (Passo 6), só UMA
// fonte é buscada por execução — o prazo continua cobrindo a fase inteira,
// não recriado por sub-passo. Erro de prazo esgotado não é *googleapi.Error,
// então cai na classe Transporte já existente (googlesheets/erros.go) —
// pt-BR, sem corpo de resposta.
const timeoutBusca = 60 * time.Second

// credencialSheetsEnv é a variável de ambiente com o caminho da credencial
// de LEITURA das planilhas — sempre exigida, em toda execução, inclusive
// --simular contra o emulador (Architect.md §D7). Vive aqui, não em
// internal/carga (que só conhece a credencial de ESCRITA) nem em
// internal/googlesheets (que não conhece nome de variável de ambiente
// nenhuma — quem decide de onde vem o caminho é sempre o chamador).
const credencialSheetsEnv = "EVINHA_CREDENCIAL_GOOGLE_SHEETS"

// emuladorHostEnvCLI espelha o nome usado por internal/carga — repetido
// aqui só para a pré-checagem local do passo 0 (Architect.md §D9), que
// duplica deliberadamente a Barreira 1 sem importar símbolo nenhum de
// internal/carga além do que já é público.
const emuladorHostEnvCLI = "FIRESTORE_EMULATOR_HOST"

// guardaDeDataFlag acumula --guarda-de-data BR-XXX=aplicar|suspender,
// repetível — a última menção de uma BR vence.
type guardaDeDataFlag struct {
	valores map[string]carga.Regra
}

func (g *guardaDeDataFlag) String() string { return "" }

func (g *guardaDeDataFlag) Set(s string) error {
	partes := strings.SplitN(s, "=", 2)
	if len(partes) != 2 {
		return fmt.Errorf("formato esperado BR-XXX-NNN=aplicar|suspender, recebido %q", s)
	}
	br, valor := strings.TrimSpace(partes[0]), strings.TrimSpace(partes[1])
	if valor != string(carga.Aplicar) && valor != string(carga.Suspender) {
		return fmt.Errorf("política %q inválida — use aplicar ou suspender", valor)
	}
	if g.valores == nil {
		g.valores = map[string]carga.Regra{}
	}
	g.valores[br] = carga.Regra(valor)
	return nil
}

func main() {
	os.Exit(run())
}

// run devolve o exit code: 0 sucesso (mesmo com recusas — recusa é achado,
// não falha) · 1 erro fatal antes de escrever · 2 interrompida no meio
// (Architect.md §Contrato de CLI — o critério de "no meio" é
// `escritaIniciada`, §D9 passo 8; `Executar` sinaliza isso devolvendo
// `*importacao.ErroExecucaoInterrompida`).
//
// Ordem de execução (Architect.md §D9) — por FONTE (Passo 6):
//
//  0. pré-checagens LOCAIS, sem rede e sem dado (--fonte obrigatória;
//     credencial compartilhada; se --producao, Barreiras 1/2 + guardas
//     coletiva + conferido/backup; se --nuvem, a frase de confirmação já
//     digitada)
//  1. ler fontes.json → o link da fonte pedida → o Sheet ID
//  2. abrir o cliente Sheets (credencial, escopo read-only)
//  3. guarda de abas
//  4. baixar → 1 snapshot
//  5. hash do snapshot
//     ── a partir daqui, nenhuma leitura de planilha acontece ──
//  6. abrir o destino (Barreiras 1,2,3a de escrita)
//  7. Executar (trava → Barreiras 5,6 → 3b → 4 → escrita → finalização)
func run() int {
	fonteFlag := flag.String("fonte", "", "almoco|atendimento|membros — obrigatória, escolhe a fonte desta execução")
	raiz := flag.String("raiz", ".", "raiz contra a qual --dados e --fontes são resolvidos")
	dados := flag.String("dados", "dados-reais", "pasta de relatorios/ e conferencia-*.json, resolvida contra --raiz")
	fontesFlag := flag.String("fontes", "", "caminho do JSON de fontes (default: <--dados>/fontes.json)")
	nuvem := flag.Bool("nuvem", false, "conecta em test-evinha na nuvem, em vez do emulador")
	producao := flag.Bool("producao", false, "conecta no banco de produção — ver o runbook antes de usar")
	simular := flag.Bool("simular", false, "lê, resolve identidade e emite a conferência + o relatório sem escrever nada")
	guardasDeData := flag.String("guardas-de-data", string(carga.Aplicar), "aplicar|suspender — as quatro guardas de data de uma vez (recusado com --producao)")
	conferido := flag.String("conferido", "", "caminho do JSON de conferência (obrigatório com --producao sem --simular; opcional nos destinos de teste)")
	backup := flag.String("backup", "", "URI do backup prévio — registrada, NÃO verificada (obrigatória com --producao sem --simular)")
	assumirTrava := flag.String("assumir-trava", "", "execucaoId de uma execução interrompida a assumir — sem efeito com --simular")

	var guardaDeData guardaDeDataFlag
	flag.Var(&guardaDeData, "guarda-de-data", "BR-XXX-NNN=aplicar|suspender — repetível, por regra")

	flag.Parse()

	// --fonte é a PRIMEIRA checagem — antes de qualquer rede (Architect.md
	// §Contrato de CLI).
	fonte, fonteOK := importacao.FonteValida(*fonteFlag)
	if !fonteOK {
		fmt.Fprintln(os.Stderr, "importar: --fonte é obrigatória — escolha almoco, atendimento ou membros")
		return 1
	}

	if *nuvem && *producao {
		fmt.Fprintln(os.Stderr, "importar: --nuvem e --producao juntas não fazem sentido — escolha um destino")
		return 1
	}
	if *guardasDeData != string(carga.Aplicar) && *guardasDeData != string(carga.Suspender) {
		fmt.Fprintf(os.Stderr, "importar: --guardas-de-data=%q inválida — use aplicar ou suspender\n", *guardasDeData)
		return 1
	}
	guardasColetivaFoiSetada := *guardasDeData == string(carga.Suspender)

	// --- Passo 0 — pré-checagens locais, sem rede e sem dado. Nenhuma delas
	// é barreira nem a substitui: as Barreiras 1-4 continuam dentro de
	// carga/producao.go, com a mesma lógica. Isto só falha CEDO, pelo mesmo
	// motivo que aquelas falhariam depois — mas antes de baixar a planilha
	// de dado pessoal real (R1-W1/R2-F2). ---
	credencialLeitura := os.Getenv(credencialSheetsEnv)
	if credencialLeitura == "" {
		fmt.Fprintf(os.Stderr,
			"importar: %s ausente — o importador lê as planilhas por uma service account apontada "+
				"explicitamente e NUNCA cai em Application Default Credentials. Ver o runbook, seção de "+
				"pré-requisitos.\n",
			credencialSheetsEnv,
		)
		return 1
	}
	if err := importacao.GuardaCredencialCompartilhada(credencialLeitura, os.Getenv(carga.CredencialEnv)); err != nil {
		fmt.Fprintf(os.Stderr, "importar: %v\n", err)
		return 1
	}

	if *producao {
		if host := os.Getenv(emuladorHostEnvCLI); host != "" {
			fmt.Fprintf(os.Stderr,
				"importar: %s está setada (%q) — --producao exige que ela esteja AUSENTE. Rode este comando "+
					"num shell que não passou pelo `export` global do justfile.\n",
				emuladorHostEnvCLI, host,
			)
			return 1
		}
		credPathProd := os.Getenv(carga.CredencialEnv)
		if credPathProd == "" {
			fmt.Fprintf(os.Stderr,
				"importar: %s ausente — --producao exige uma credencial de service account apontada "+
					"explicitamente. Esta ferramenta NUNCA cai em Application Default Credentials.\n",
				carga.CredencialEnv,
			)
			return 1
		}
		if info, err := os.Stat(credPathProd); err != nil || info.IsDir() {
			fmt.Fprintf(os.Stderr, "importar: %s aponta para %q, que não é um arquivo legível.\n", carga.CredencialEnv, credPathProd)
			return 1
		}
		if guardasColetivaFoiSetada {
			fmt.Fprintln(os.Stderr,
				"importar: --guardas-de-data (forma coletiva) é recusada em --producao — suspenda cada guarda "+
					"nomeando-a, uma a uma, com --guarda-de-data BR-XXX=suspender",
			)
			return 1
		}
		if !*simular {
			if *conferido == "" {
				fmt.Fprintln(os.Stderr, "importar: --conferido é obrigatória com --producao sem --simular")
				return 1
			}
			if *backup == "" {
				fmt.Fprintln(os.Stderr, "importar: --backup é obrigatória com --producao sem --simular (URI registrada, não verificada)")
				return 1
			}
		}
	}

	confirmacaoNuvem := ""
	if *nuvem {
		fmt.Println("Você está prestes a subir dados reais para test-evinha, na nuvem.")
		fmt.Printf("Digite a frase exata para confirmar: %s\n> ", carga.FraseConfirmacao)
		confirmacaoNuvem = lerLinha()
		if confirmacaoNuvem != carga.FraseConfirmacao {
			fmt.Fprintln(os.Stderr, "importar: confirmação incorreta para test-evinha na nuvem")
			return 1
		}
	}

	dadosDir := resolverContraRaizCLI(*raiz, *dados)
	caminhoFontes := *fontesFlag
	if caminhoFontes == "" {
		caminhoFontes = filepath.Join(dadosDir, "fontes.json")
	} else {
		caminhoFontes = resolverContraRaizCLI(*raiz, caminhoFontes)
	}
	conferidoResolvido := ""
	if *conferido != "" {
		conferidoResolvido = resolverContraRaizCLI(*raiz, *conferido)
	}

	// --- Passos 1-5: buscar SÓ a fonte pedida, ANTES de qualquer contato
	// com o destino de escrita. Prazo de timeoutBusca (§D10) só nesta fase
	// — uma rede pendurada aqui falha em vez de travar sem sinal, e nada
	// foi escrito ainda. ---
	ctxBusca, cancelBusca := context.WithTimeout(context.Background(), timeoutBusca)
	defer cancelBusca()

	cliente, err := googlesheets.NovoCliente(ctxBusca, credencialLeitura)
	if err != nil {
		fmt.Fprintf(os.Stderr, "importar: %v\n", err)
		return 1
	}
	fonteLida, err := importacao.BuscarFonte(ctxBusca, cliente, caminhoFontes, fonte, credencialLeitura)
	if err != nil {
		fmt.Fprintf(os.Stderr, "importar: %v\n", err)
		return 1
	}
	// ───────── a partir daqui, nenhuma leitura de planilha acontece ─────────

	// ctx (sem prazo do timeoutBusca) é o que segue para a fase de escrita —
	// deliberadamente um context.Background() novo, não ctxBusca: a escrita
	// em Firestore de uma carga real pode legitimamente levar mais de 60s, e
	// o prazo da busca não deve vazar para uma fase que nada tem a ver com
	// rede pendurada na Sheets API.
	ctx := context.Background()

	switch {
	case *producao:
		return runProducao(ctx, dadosDir, fonte, fonteLida, *raiz, *simular, carga.Regra(*guardasDeData),
			guardaDeData.valores, guardasColetivaFoiSetada, conferidoResolvido, *backup, *assumirTrava)
	default:
		return runTesteOuNuvem(ctx, dadosDir, fonte, fonteLida, *nuvem, confirmacaoNuvem, *simular,
			carga.Regra(*guardasDeData), guardaDeData.valores, conferidoResolvido, *assumirTrava)
	}
}

// runTesteOuNuvem cobre o emulador (default) e --nuvem — as duas formas de
// destino de TESTE (Architect.md §D3 da spec-mãe). A confirmação de --nuvem
// já foi lida e validada no passo 0; carga.Abrir a revalida (duplicação
// deliberada, mesmo idioma da Barreira 1/2 de produção). `--conferido` é
// OPCIONAL aqui (Architect.md §D7/§Contrato de CLI): se vier, passa pelas
// mesmas checagens de produção (sem a janela de tempo) via
// ValidarConferenciaLocal; se não vier, todas as decisões ficam pendentes.
func runTesteOuNuvem(ctx context.Context, dadosDir string, fonte importacao.Fonte, fonteLida importacao.FonteLida,
	nuvem bool, confirmacaoNuvem string, simular bool,
	coletiva carga.Regra, overrides map[string]carga.Regra, conferidoResolvido, assumirTrava string) int {

	client, token, err := carga.Abrir(ctx, carga.Opcoes{Nuvem: nuvem, Confirmacao: confirmacaoNuvem})
	if err != nil {
		fmt.Fprintf(os.Stderr, "importar: %v\n", err)
		return 1
	}
	defer client.Close()

	opts := importacao.OpcoesExecucao{
		Fonte: fonte, Simular: simular, PoliticaColetiva: coletiva, PoliticaOverrides: overrides,
		AssumirTrava: assumirTrava,
	}

	if !simular && conferidoResolvido != "" {
		politicaAgora, err := carga.ConstruirPolitica(coletiva, overrides, nil)
		if err != nil {
			fmt.Fprintf(os.Stderr, "importar: %v\n", err)
			return 1
		}
		conf, err := importacao.ValidarConferenciaLocal(conferidoResolvido, fonte, carga.DestinoDe(token), fonteLida.Hash, politicaAgora)
		if err != nil {
			fmt.Fprintf(os.Stderr, "importar: %v\n", err)
			return 1
		}
		opts.Conferencia = &conf
	}

	rel, err := importacao.Executar(ctx, client, token, opts, fonteLida)
	if err != nil {
		return finalizarErro(err)
	}

	if simular {
		if emitirErr := emitirConferenciaDoEnsaio(rel, dadosDir); emitirErr != nil {
			fmt.Fprintf(os.Stderr, "importar: %v\n", emitirErr)
			return 1
		}
	}

	return finalizarRelatorio(rel, dadosDir)
}

// runProducao cobre --producao, nos dois modos (--simular e execução real).
// --conferido/--backup, quando exigidos, já foram checados no passo 0.
func runProducao(ctx context.Context, dadosDir string, fonte importacao.Fonte, fonteLida importacao.FonteLida, raiz string,
	simular bool, coletiva carga.Regra, overrides map[string]carga.Regra, guardasColetiva bool,
	conferidoResolvido, backup, assumirTrava string) int {

	if simular {
		client, token, err := carga.AbrirProducaoParaSimular(ctx, carga.OpcoesProducaoSimular{GuardasColetiva: guardasColetiva})
		if err != nil {
			fmt.Fprintf(os.Stderr, "importar: %v\n", err)
			return 1
		}
		defer client.Close()

		rel, err := importacao.Executar(ctx, client, token, importacao.OpcoesExecucao{
			Fonte: fonte, Simular: true, PoliticaColetiva: coletiva, PoliticaOverrides: overrides,
		}, fonteLida)
		if err != nil {
			return finalizarErro(err)
		}

		if emitirErr := emitirConferenciaDoEnsaio(rel, dadosDir); emitirErr != nil {
			fmt.Fprintf(os.Stderr, "importar: %v\n", emitirErr)
			return 1
		}
		return finalizarRelatorio(rel, dadosDir)
	}

	// Execução real. fonteLida já foi buscada de novo NESTA invocação
	// (passos 1-5, em run()) — é isto que "captura o estado de agora" para
	// a Barreira 3a (Architect.md §D8): MontarOpcoesProducao não toca disco
	// nem planilha, só recebe fonteLida.Hash já pronto.
	politicaAgora, err := carga.ConstruirPolitica(coletiva, overrides, nil)
	if err != nil {
		fmt.Fprintf(os.Stderr, "importar: %v\n", err)
		return 1
	}
	opcoesProducao, opcoesExec, err := montarExecucaoProducao(
		conferidoResolvido, fonte, fonteLida.Hash, politicaAgora, guardasColetiva, backup,
		coletiva, overrides, assumirTrava, lerLinha,
	)
	if err != nil {
		fmt.Fprintf(os.Stderr, "importar: %v\n", err)
		return 1
	}

	client, token, err := carga.AbrirProducao(ctx, opcoesProducao)
	if err != nil {
		fmt.Fprintf(os.Stderr, "importar: %v\n", err)
		return 1
	}
	defer client.Close()

	rel, err := importacao.Executar(ctx, client, token, opcoesExec, fonteLida)
	if err != nil {
		return finalizarErro(err)
	}

	return finalizarRelatorio(rel, dadosDir)
}

// montarExecucaoProducao monta, para a execução real em --producao, tanto as
// opções da Barreira 3a (carga.OpcoesProducao) quanto as OpcoesExecucao —
// estas COM a Conferencia lida do --conferido, sem a qual Executar não aplica
// decisões item a item, Barreira 3b nem desafio recalculado (EvalReport
// finding 1). Função pura (sem rede nem Firestore) para ser testável.
func montarExecucaoProducao(
	conferidoResolvido string, fonte importacao.Fonte, hashAtual string, politicaAgora carga.Politica,
	guardasColetiva bool, backup string, coletiva carga.Regra, overrides map[string]carga.Regra,
	assumirTrava string, lerDesafio func() string,
) (carga.OpcoesProducao, importacao.OpcoesExecucao, error) {
	opcoesProducao, conf, err := importacao.MontarOpcoesProducao(
		conferidoResolvido, fonte, hashAtual, politicaAgora, guardasColetiva, backup,
	)
	if err != nil {
		return carga.OpcoesProducao{}, importacao.OpcoesExecucao{}, err
	}
	return opcoesProducao, importacao.OpcoesExecucao{
		Fonte: fonte, PoliticaColetiva: coletiva, PoliticaOverrides: overrides, AssumirTrava: assumirTrava,
		Backup:      backup,
		Conferencia: &conf,
		// ConfirmarDesafio recebe o desafio RECALCULADO da Resolucao
		// (Architect.md §D7/§D9 passo 8, harden R1-B2) — nunca o texto do
		// JSON (que é só prévia com as decisões padrão).
		ConfirmarDesafio: func(desafio string) error {
			fmt.Printf("Confirme digitando exatamente:\n%s\n> ", desafio)
			return carga.ConferirDesafio(desafio, lerDesafio())
		},
	}, nil
}

// emitirConferenciaDoEnsaio grava o JSON+.md da conferência que Executar
// montou (Simular: true) — em TODO destino, não só produção (Architect.md
// §D7: "Emitir sempre deixa a dona ensaiar o fluxo de decisões no emulador e
// em test-evinha").
func emitirConferenciaDoEnsaio(rel *importacao.Relatorio, dadosDir string) error {
	if rel.Conferencia == nil {
		return fmt.Errorf("importar: ensaio não produziu conferência — bug de programação (Executar deveria sempre montar uma em --simular)")
	}
	caminhoConf, err := importacao.EmitirConferencia(dadosDir, *rel.Conferencia)
	if err != nil {
		return err
	}
	fmt.Printf("Conferência emitida em %s — leia antes de executar de verdade.\n", caminhoConf)
	return nil
}

// finalizarErro imprime o erro e devolve o exit code certo: 2 se Executar
// sinalizou que a escrita já tinha começado (ErroExecucaoInterrompida,
// Architect.md §Contrato de CLI), 1 em qualquer outro caso.
func finalizarErro(err error) int {
	fmt.Fprintf(os.Stderr, "importar: %v\n", err)
	var interrompida *importacao.ErroExecucaoInterrompida
	if errors.As(err, &interrompida) {
		return 2
	}
	return 1
}

func finalizarRelatorio(rel *importacao.Relatorio, dadosDir string) int {
	caminho, err := importacao.EscreverRelatorio(rel, dadosDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "importar: escrevendo relatório: %v\n", err)
		return 1
	}
	fmt.Printf("Relatório escrito em %s\n", caminho)
	fmt.Printf("Contagens: %+v\n", rel.Contagens)
	if len(rel.Recusas) > 0 {
		fmt.Printf("%d recusa(s) — ver relatório para detalhes\n", len(rel.Recusas))
	}
	for _, aviso := range rel.Avisos {
		fmt.Printf("aviso: %s\n", aviso)
	}
	return 0
}

func resolverContraRaizCLI(raiz, caminho string) string {
	if filepath.IsAbs(caminho) {
		return caminho
	}
	return filepath.Join(raiz, caminho)
}

func lerLinha() string {
	linha, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	return strings.TrimRight(linha, "\r\n")
}
