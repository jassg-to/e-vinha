package importacao

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"cloud.google.com/go/firestore"
	"google.golang.org/api/iterator"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/jassg-to/e-vinha/backend/internal/almoco"
	"github.com/jassg-to/e-vinha/backend/internal/atendimento"
	"github.com/jassg-to/e-vinha/backend/internal/carga"
	"github.com/jassg-to/e-vinha/backend/internal/membros"
	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

// collectionImportacoes é o nome da coleção de registros de execução —
// id passa a ser NewDoc() (auto), não mais determinístico (Architect.md
// §Modelo de dados, R2-F2/AD-048 agora arbitrados por trava.go).
const collectionImportacoes = "importacoes"

// --- Barreiras 5 e 6, por fonte (Architect.md §D10) — o seam que as torna
// testáveis sem emulador (R2-F3). ---

// SondaDeAlvo é a interface MÍNIMA que as Barreiras 5 e 6 precisam:
// contagem por agregação (nunca `GetAll`, que num banco vivo leria a
// coleção inteira) e o retrato das coleções de topo. sondaFirestore é o
// adaptador fino sobre *firestore.Client (sem decisão, exercitado pelo
// teste de integração); verificarAlvo carrega TODA a decisão e é testada
// com um fake de struct.
type SondaDeAlvo interface {
	Contar(ctx context.Context, colecao string, collectionGroup bool) (int, error)
	ColecoesDeTopo(ctx context.Context) (map[string]int, error)
}

type sondaFirestore struct{ fs *firestore.Client }

func (s sondaFirestore) Contar(ctx context.Context, colecao string, collectionGroup bool) (int, error) {
	return contadorFirestore{fs: s.fs}.Contar(ctx, colecao, collectionGroup)
}

// ColecoesDeTopo devolve, por AGREGAÇÃO (Count()) — nunca GetAll, que num
// banco vivo leria o `audit` inteiro (Architect.md §D10) — a contagem de
// cada coleção de topo que tem pelo menos 1 documento.
func (s sondaFirestore) ColecoesDeTopo(ctx context.Context) (map[string]int, error) {
	resultado := map[string]int{}
	iter := s.fs.Collections(ctx)
	for {
		col, err := iter.Next()
		if err == iterator.Done {
			break
		}
		if err != nil {
			return nil, err
		}
		n, err := s.Contar(ctx, col.ID, false)
		if err != nil {
			return nil, err
		}
		if n > 0 {
			resultado[col.ID] = n
		}
	}
	return resultado, nil
}

// EstadoAntes é o retrato factual do "antes" que a Barreira 6 grava
// (Architect.md §D10): contagem por coleção de TODOS os descritores
// (não só o da fonte desta execução — as outras duas fontes também
// aparecem, para o relatório poder provar "não toquei nelas" comparando
// com o depois), `pessoas` e as coleções de topo com conteúdo.
type EstadoAntes struct {
	ContagensModulos map[string]int
	Pessoas          int
	ColecoesDeTopo   map[string]int
}

// verificarAlvo implementa as Barreiras 5 e 6, por fonte (Architect.md
// §D10). Pura em relação a I/O — toda decisão mora aqui; a leitura em si
// vem de SondaDeAlvo. Testável com um fake de struct, sem emulador. Não há
// mais "cinco coleções vazias" (Q10, harden R2-W10: a carga não exige mais
// alvo vazio) — em produção, toda coleção de topo com conteúdo tem de
// pertencer ao conjunto CONHECIDO (colecoesDeTopoConhecidas, modulo.go);
// coleção desconhecida aborta antes de qualquer escrita.
func verificarAlvo(ctx context.Context, sonda SondaDeAlvo, destino string, fonte Fonte) (EstadoAntes, error) {
	estado := EstadoAntes{ContagensModulos: map[string]int{}}
	for _, descs := range DescritoresPorFonte {
		for _, d := range descs {
			n, err := sonda.Contar(ctx, d.Colecao, d.CollectionGroup)
			if err != nil {
				return EstadoAntes{}, err
			}
			estado.ContagensModulos[d.Colecao] = n
		}
	}

	n, err := sonda.Contar(ctx, pessoas.Collection, false)
	if err != nil {
		return EstadoAntes{}, err
	}
	estado.Pessoas = n

	topo, err := sonda.ColecoesDeTopo(ctx)
	if err != nil {
		return EstadoAntes{}, err
	}
	estado.ColecoesDeTopo = topo

	if destino == "producao" {
		conhecidas := colecoesDeTopoConhecidas()
		for nome, n := range topo {
			if n > 0 && !conhecidas[nome] {
				return EstadoAntes{}, fmt.Errorf(
					"importacao: em produção (fonte %s), a coleção de topo %q não está no conjunto conhecido do "+
						"importador — aborta antes de qualquer escrita. Veja o runbook, seção de reset", fonte, nome,
				)
			}
		}
	}

	return estado, nil
}

// --- Ator sintético (Architect.md §D11) ---

// nomeAtorSintetico é o `name` da Pessoa do ator — usado por ResolverAtor
// (ator.go) para reconhecer um legado (`ehNomeAtorSintetico(name) &&
// createdBy == ""`) e por CarregarCatalogo (catalogo.go) para excluí-lo do
// índice de correspondência.
//
// telefone-padrao-busca-final (2026-11-28, decisão da Liz): a Pessoa sintética
// passou a ser o ator de qualquer ferramenta de sistema (importador e migração
// de contatos), então o nome deixou de falar só de carga histórica. Bancos já
// existentes têm a Pessoa com o nome antigo (nomeAtorSinteticoLegado): ambos os
// nomes são reconhecidos por ehNomeAtorSintetico, e a migração de contatos a
// renomeia. Audits antigos mantêm o actorNome histórico (snapshot).
const nomeAtorSintetico = "Migrações de sistema"

// nomeAtorSinteticoLegado é o nome que a Pessoa sintética tinha antes do renome.
const nomeAtorSinteticoLegado = "Importação de dados reais (carga histórica)"

// NomeAtorSintetico é o nome atual da Pessoa sintética, para a migração de
// contatos renomear uma Pessoa legada.
const NomeAtorSintetico = nomeAtorSintetico

// ehNomeAtorSintetico reconhece o nome atual e o legado — ÚNICO ponto que
// decide "esta Pessoa é o ator sintético" (ator.go e catalogo.go), para as duas
// listas de nomes nunca divergirem.
func ehNomeAtorSintetico(name string) bool {
	return name == nomeAtorSintetico || name == nomeAtorSinteticoLegado
}

// EhNomeAtorSinteticoLegado diz se name é o nome anterior ao renome.
func EhNomeAtorSinteticoLegado(name string) bool { return name == nomeAtorSinteticoLegado }

// bootstrapAtor cria a Pessoa do ator sintético NA ORDEM que a
// circularidade exige (Architect.md §D11, R1-W3): monta o Principal com
// PessoaID vazio e os quatro papéis SÓ EM MEMÓRIA, cria a Pessoa (que nasce
// com createdBy=""), e SÓ ENTÃO reatribui PessoaID ao id devolvido. Chamada
// só por ResolverAtor (ator.go) quando não há ator para reusar nem adotar.
func bootstrapAtor(ctx context.Context, svc *pessoas.Service) (pessoas.Principal, error) {
	pr := pessoas.Principal{
		UID:      "",
		PessoaID: "",
		Nome:     nomeAtorSintetico,
		Roles: map[string]string{
			"gestao": "admin", "almoco": "voluntario",
			"atendimento": "voluntario", "membros": "secretario",
		},
	}
	criada, err := svc.CreatePessoa(ctx, pr, pessoas.CreatePessoaPayload{Name: nomeAtorSintetico})
	if err != nil {
		return pessoas.Principal{}, fmt.Errorf("importacao: criando ator sintético: %w", err)
	}
	pr.PessoaID = criada.ID
	return pr, nil
}

// --- Helpers usados pelos executores (executor_*.go) ---

var nomesProdutosAlmoco = []string{"Doce", "Other", "Agua", "Refri", "Guaraná"}

// rawPessoaID serializa um pessoaId já resolvido para o formato
// json.RawMessage que almoco.ReservaPayload.PessoaID espera (Architect.md
// §D1 da spec-mãe — o campo aceita "auto"/id explícito, e o importador
// sempre manda um id explícito já resolvido).
func rawPessoaID(id string) json.RawMessage {
	b, _ := json.Marshal(id)
	return b
}

// checkinAoMeioDia devolve o instante de check-in ao meio-dia de
// America/Toronto da data do evento, em UTC — NUNCA meia-noite (Analyst.md
// §R4/executor_almoco.go), para nenhuma renderização em fuso vizinho cair
// no dia anterior.
func checkinAoMeioDia(dataISO string) (time.Time, error) {
	loc, err := time.LoadLocation("America/Toronto")
	if err != nil {
		return time.Time{}, fmt.Errorf("importacao: carregando fuso America/Toronto: %w", err)
	}
	d, err := time.ParseInLocation(isoDateLayout, dataISO, loc)
	if err != nil {
		return time.Time{}, fmt.Errorf("importacao: data de evento inválida para check-in: %w", err)
	}
	meioDia := time.Date(d.Year(), d.Month(), d.Day(), 12, 0, 0, 0, loc)
	return meioDia.UTC(), nil
}

// FonteLida é uma fonte já buscada: o snapshot em memória, atrás da
// interface Planilha (Executar não faz I/O de planilha — só
// Celula/Linhas são visíveis daqui, Architect.md §D1), mais a
// proveniência que o doc de `importacoes` grava (§D9/§Modelo de dados).
type FonteLida struct {
	Planilha   Planilha
	PlanilhaID string    // Sheet ID — proveniência
	Hash       string    // sha256 do snapshot (§D8 da spec-mãe)
	LidoEm     time.Time // instante da leitura, UTC — NÃO entra em nenhum hash

	// Abas são os nomes de aba contra a planilha viva, na ordem da planilha
	// — preenchido por BuscarFonte (fontes.go), nunca por Planilha.Abas()
	// (que não existe: Architect.md §D1). Atendimento/Membros: tudo que
	// ListarAbas devolveu. Almoço (AD-071, §D15): só a aba de fato baixada,
	// a primeira visível.
	Abas []string
}

// --- Orquestração (Architect.md §D9) ---

// projetoDoClient extrai o project id de um *firestore.Client. Não há
// accessor público para isto no SDK — DocumentRef.Path é exportado e sempre
// tem a forma "projects/<id>/databases/<db>/documents/...", então pedimos
// um DocumentRef qualquer só para ler o Path; nenhuma rede é tocada.
func projetoDoClient(fs *firestore.Client) string {
	path := fs.Collection("_").Doc("_").Path
	partes := strings.Split(path, "/")
	if len(partes) < 2 {
		return ""
	}
	return partes[1]
}

// resolverContraRaiz resolve um caminho relativo contra --raiz — nunca
// contra o CWD (Architect.md §D1 da spec-mãe, R1-B5). Sem chamador dentro
// deste pacote depois da migração para fonte Google Sheets (R1-N2):
// `Executar` não monta mais caminho de arquivo de planilha, e
// `cmd/importar` tem o seu próprio `resolverContraRaizCLI` para
// `relatorios/`/`conferencia-*.json`/`fontes.json`. Mantida (com o teste
// `TestResolverContraRaiz_NaoResolveContraCWD`) porque a função continua
// correta — não é dívida silenciosa, é decisão registrada.
func resolverContraRaiz(raiz, caminho string) string {
	if filepath.IsAbs(caminho) {
		return caminho
	}
	return filepath.Join(raiz, caminho)
}

// ErroExecucaoInterrompida marca que Executar falhou DEPOIS da primeira
// escrita de dado (escritaIniciada == true) — Architect.md §Contrato de
// CLI: "falha antes dele → 1 e trava liberada; falha depois → 2 e trava
// mantida". cmd/importar usa `errors.As` contra este tipo para decidir o
// exit code sem duplicar a lógica de "escritaIniciada" — Executar já sabe
// a resposta no momento em que o erro acontece.
type ErroExecucaoInterrompida struct {
	Causa error
}

func (e *ErroExecucaoInterrompida) Error() string { return e.Causa.Error() }
func (e *ErroExecucaoInterrompida) Unwrap() error { return e.Causa }

// OpcoesExecucao agrupa tudo que cmd/importar/main.go monta a partir das
// flags e repassa para Executar (Architect.md §D9).
type OpcoesExecucao struct {
	// Fonte é obrigatória — o conjunto fechado de Architect.md §D1.
	Fonte   Fonte
	Simular bool

	// Conferencia é a conferência já revalidada pela Barreira 3a (nil em
	// --simular, ou num destino de teste sem --conferido — "tudo
	// pendente"). Executar a usa para a Barreira 3b (recalcula o Plano sob
	// a trava e compara ConferenciaID) e para ValidarDecisoes.
	Conferencia *ConferenciaGravada

	// AssumirTrava, se não-vazio, é o execucaoId da execução interrompida
	// que esta execução assume por nome (Architect.md §D8). Sem efeito em
	// --simular.
	AssumirTrava string

	// PoliticaColetiva/PoliticaOverrides — não uma carga.Politica já
	// construída — porque o Observador que a política deve carregar só
	// existe DEPOIS que Executar cria o Relatorio; a Politica final é
	// montada aqui dentro via carga.ConstruirPolitica, no momento certo.
	PoliticaColetiva  carga.Regra
	PoliticaOverrides map[string]carga.Regra
	Backup            string

	// ConfirmarDesafio, se não-nil, é chamado com o desafio RECALCULADO da
	// Resolucao (harden R1-B2, Architect.md §D7/§D9 passo 8) — nunca o
	// `Desafio` gravado no JSON, que é só prévia. É o último ato antes da
	// escrita. Só --producao sem --simular passa isto; nil em todo o resto
	// (destinos de teste não digitam desafio).
	ConfirmarDesafio func(desafio string) error
}

// novoExecutor constrói o executor da fonte pedida, entregando a ele SÓ o
// service do seu módulo (Architect.md §D1) — é o que faz "carregar Almoço
// não escreve em Atendimento" ser estrutura, não disciplina.
func novoExecutor(fonte Fonte, client *firestore.Client, token carga.Autorizacao, pol carga.Politica) (executorDeFonte, error) {
	switch fonte {
	case FonteAlmoco:
		svc := almoco.NewService(client)
		svc.DefinirPoliticaDeData(token, pol)
		return novoExecutorAlmoco(svc), nil
	case FonteAtendimento:
		svc := atendimento.NewService(client)
		svc.DefinirPoliticaDeData(token, pol)
		return novoExecutorAtendimento(svc), nil
	case FonteMembros:
		return novoExecutorMembros(membros.NewService(client)), nil
	default:
		return nil, fmt.Errorf("importacao: fonte %q desconhecida — bug de quem montou OpcoesExecucao (FonteValida deveria ter recusado antes)", fonte)
	}
}

// carregarUltimaCarga lê importacaoControle/ultimaCarga_<fonte> e, se
// houver, a procedência gravada em importacoes/{execucaoId} — para o
// desempate de procedência da Etapa B (Architect.md §D5). ProcedenciaCarga
// vazia (sem erro) quando não há carga anterior desta fonte (bootstrap) OU
// quando o ponteiro aponta para um registro de execução que não existe
// (defensivo — não deveria acontecer: o mesmo pacote sempre cria o
// registro antes de apontar o ponteiro).
func carregarUltimaCarga(ctx context.Context, fs *firestore.Client, fonte Fonte) (ProcedenciaCarga, error) {
	snap, err := fs.Collection(CollectionImportacaoControle).Doc(ultimaCargaDocID(fonte)).Get(ctx)
	if err != nil {
		if status.Code(err) == codes.NotFound {
			return ProcedenciaCarga{}, nil
		}
		return ProcedenciaCarga{}, fmt.Errorf("importacao: lendo %s: %w", ultimaCargaDocID(fonte), err)
	}
	execucaoID, _ := snap.Data()["execucaoId"].(string)
	if execucaoID == "" {
		return ProcedenciaCarga{}, nil
	}
	execSnap, err := fs.Collection(collectionImportacoes).Doc(execucaoID).Get(ctx)
	if err != nil {
		if status.Code(err) == codes.NotFound {
			return ProcedenciaCarga{ExecucaoID: execucaoID}, nil
		}
		return ProcedenciaCarga{}, fmt.Errorf("importacao: lendo a procedência de %s: %w", execucaoID, err)
	}
	proc, _ := execSnap.Data()["procedencia"].(map[string]interface{})
	return ProcedenciaCarga{
		ExecucaoID:  execucaoID,
		ComTelefone: stringsDeInterface(proc["comTelefone"]),
		SemTelefone: stringsDeInterface(proc["semTelefone"]),
	}, nil
}

func stringsDeInterface(v interface{}) []string {
	arr, ok := v.([]interface{})
	if !ok {
		return nil
	}
	out := make([]string, 0, len(arr))
	for _, x := range arr {
		if s, ok := x.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

// construirProcedencia monta a procedência DESTA execução (Architect.md
// §D5/§D9 passo 11b): a pessoa final de CADA grupo (não deduplicada — o
// mesmo pessoaId pode aparecer mais de uma vez se vários grupos
// resolveram para ela; resolverLista, em correspondencia.go, já lê como
// conjunto), separada por `FoneEvidencia` do grupo (o mesmo campo que a
// Etapa B usa para escolher a lista — §D5).
func construirProcedencia(grupos []PessoaResolvida, chaveFinalPorGrupo []string, pessoaFinal func(string) string) ProcedenciaCarga {
	var proc ProcedenciaCarga
	for gi, g := range grupos {
		pid := pessoaFinal(chaveFinalPorGrupo[gi])
		if g.FoneEvidencia != "" {
			proc.ComTelefone = append(proc.ComTelefone, pid)
		} else {
			proc.SemTelefone = append(proc.SemTelefone, pid)
		}
	}
	return proc
}

func registradosParaDoc(regs []CandidatoRegistrado) []map[string]interface{} {
	out := make([]map[string]interface{}, len(regs))
	for i, r := range regs {
		out[i] = map[string]interface{}{"a": r.A, "b": r.B, "motivo": r.Motivo}
	}
	return out
}

func textoEscritaIniciada(b bool) string {
	if b {
		return "já tinha começado"
	}
	return "ainda não tinha começado"
}

// recusarProducaoSemConferencia é a recusa de "produção sem --conferido".
// Função própria para ser testável sem um token de produção (que só
// carga.AbrirProducao emite).
func recusarProducaoSemConferencia(destino string, conf *ConferenciaGravada) error {
	if conf == nil && destino == "producao" {
		return fmt.Errorf("importacao: execução em produção exige a conferência (--conferido) — rode o ensaio e passe o arquivo conferido")
	}
	return nil
}

// Executar roda o pipeline inteiro de UMA fonte (Architect.md §D1/§D9):
// verifica o alvo, resolve identidade, monta o Plano e, fora do ensaio,
// adquire a trava, escreve e relata. `client`/`token` já vieram de
// carga.Abrir/AbrirProducao — a coerência entre os dois é afirmada ANTES de
// qualquer fase (R1-W7). `fonte` já foi buscada por inteiro ANTES desta
// chamada (BuscarFonte, fontes.go) — Executar NÃO FAZ I/O de planilha nem
// de rede: falha de rede dentro da janela de escrita é estruturalmente
// impossível a partir daqui.
func Executar(ctx context.Context, client *firestore.Client, token carga.Autorizacao, opts OpcoesExecucao, fonte FonteLida) (rel *Relatorio, err error) {
	destino := carga.DestinoDe(token)

	// Assert de coerência token × client, ANTES de qualquer fase (R1-W7).
	if projeto := projetoDoClient(client); projeto != carga.ProjetoEsperado(token) {
		return nil, fmt.Errorf(
			"importacao: incoerência entre o token de destino (%s) e o client Firestore recebido (projeto %q) — "+
				"isto é um bug de programação em quem chamou Executar, não um erro do dado", destino, projeto,
		)
	}
	if _, ok := FonteValida(string(opts.Fonte)); !ok {
		return nil, fmt.Errorf("importacao: OpcoesExecucao.Fonte %q inválida — bug de quem montou as opções (--fonte deveria ter recusado antes)", opts.Fonte)
	}

	// Produção sem conferência = decisões, Barreira 3b e desafio recalculado
	// descartados em silêncio (EvalReport finding 1). Recusa ANTES de tomar a
	// trava (finding 7): nada foi adquirido, então nada fica preso.
	if !opts.Simular {
		if err := recusarProducaoSemConferencia(destino, opts.Conferencia); err != nil {
			return nil, err
		}
	}

	rel = NovoRelatorio(destino, opts.Simular)
	rel.Fonte = string(opts.Fonte)
	rel.Backup = opts.Backup

	// obs/pol: o Observador precisa do Relatorio já criado; a política
	// efetiva entra em PoliticaGuardas sempre (mesmo default), Architect.md
	// §D7.
	obs := NovoObservador(rel)
	pol, err := carga.ConstruirPolitica(opts.PoliticaColetiva, opts.PoliticaOverrides, obs)
	if err != nil {
		return nil, err
	}
	politicaMapa := PoliticaParaMapa(pol)
	rel.PoliticaGuardas = politicaMapa

	exec, err := novoExecutor(opts.Fonte, client, token, pol)
	if err != nil {
		return nil, err
	}

	// --- Passo 4 (§D9): adquirir/assumir a trava. Não vale para o ensaio —
	// ele só LÊ e avisa se houver uma ativa (§D8). ---
	var execucaoID string
	var escritaIniciada bool
	if opts.Simular {
		if trava, lerErr := lerTravaAtual(ctx, client); lerErr == nil && trava.ExecucaoID != "" {
			rel.Avisos = append(rel.Avisos, fmt.Sprintf(
				"há uma execução em andamento (execucaoId=%s, fonte=%s, escrita %s) — esta conferência pode ficar obsoleta",
				trava.ExecucaoID, trava.Fonte, textoEscritaIniciada(trava.EscritaIniciada),
			))
		}
	} else {
		if opts.AssumirTrava != "" {
			execucaoID, err = AssumirTrava(ctx, client, opts.AssumirTrava, opts.Fonte, destino)
			if err == nil {
				rel.AssumiuDe = opts.AssumirTrava
			}
		} else {
			execucaoID, err = AdquirirTrava(ctx, client, opts.Fonte, destino)
		}
		if err != nil {
			return nil, err
		}

		// Libera a trava se a execução termina bem OU falha ANTES da
		// primeira escrita de dado (Architect.md §D8: "nada foi tocado").
		// Depois de escritaIniciada, uma falha NÃO libera — fica presa de
		// propósito. No caminho de sucesso, `execucaoID` já foi zerado
		// pelo Passo 14 (FinalizarExecucaoELiberarTrava já apagou a
		// trava), então este defer vira no-op.
		defer func() {
			if execucaoID == "" {
				return
			}
			if err != nil && escritaIniciada {
				// Falhou DEPOIS da primeira escrita de dado (Architect.md
				// §Contrato de CLI: exit 2, trava mantida de propósito) —
				// marca o erro para cmd/importar decidir o exit code sem
				// reimplementar a checagem.
				var ja *ErroExecucaoInterrompida
				if !errors.As(err, &ja) {
					err = &ErroExecucaoInterrompida{Causa: err}
				}
			}
			if err == nil || !escritaIniciada {
				if liberarErr := LiberarTrava(ctx, client, execucaoID); liberarErr != nil && err == nil {
					err = liberarErr
				}
			}
		}()

		if _, fonteErr := execucaoRef(client, execucaoID).Set(ctx, map[string]interface{}{
			"fonteLida": map[string]interface{}{"hash": fonte.Hash, "planilhaId": fonte.PlanilhaID, "lidoEm": fonte.LidoEm},
		}, firestore.MergeAll); fonteErr != nil {
			return nil, fmt.Errorf("importacao: gravando fonteLida no registro de execução: %w", fonteErr)
		}
	}

	// --- Passo 5 (§D9/§D10): sonda do alvo por fonte + estado antes ---
	sonda := sondaFirestore{fs: client}
	estadoAntes, err := verificarAlvo(ctx, sonda, destino, opts.Fonte)
	if err != nil {
		return nil, err
	}
	if !opts.Simular {
		if _, estErr := execucaoRef(client, execucaoID).Set(ctx, map[string]interface{}{
			"estadoAntes": map[string]interface{}{
				"contagensModulos": estadoAntes.ContagensModulos,
				"pessoas":          estadoAntes.Pessoas,
				"colecoesDeTopo":   estadoAntes.ColecoesDeTopo,
			},
		}, firestore.MergeAll); estErr != nil {
			return nil, fmt.Errorf("importacao: gravando estadoAntes no registro de execução: %w", estErr)
		}
	}

	// --- Passo 6 (§D9): catálogo + ator (só o ponteiro, via LeitorDeCatalogo)
	// + contagem do módulo + última carga; parsear; Etapas A e B → Plano ---
	leitor := NovoLeitorDeCatalogoFirestore(client)
	catalogo, err := CarregarCatalogo(ctx, leitor)
	if err != nil {
		return nil, err
	}

	contador := NovoContadorDeModuloFirestore(client)
	contagemModulo, err := CarregarContagemModulo(ctx, contador, opts.Fonte)
	if err != nil {
		return nil, err
	}

	ultimaCarga, err := carregarUltimaCarga(ctx, client, opts.Fonte)
	if err != nil {
		return nil, err
	}

	if err := exec.Parsear(fonte, rel); err != nil {
		return nil, err
	}
	ocorrencias := exec.Ocorrencias()

	grupos, candidatosInternos, indicePessoa := ResolverIdentidade(ocorrencias)
	rel.Candidatos = candidatosInternos

	corresp := Corresponder(grupos, candidatosInternos, catalogo, ultimaCarga)
	plano := MontarPlano(destino, opts.Fonte, fonte.Hash, catalogo, contagemModulo, politicaMapa, ultimaCarga, grupos, candidatosInternos, corresp)

	rel.ConferenciaID = plano.ConferenciaID()
	rel.DigitalCatalogo = plano.DigitalCatalogo

	if opts.Simular {
		rel.Pessoas = grupos
		rel.Contagens["pessoas"] = len(grupos)
		conf := MontarConferenciaGravada(destino, plano, catalogo)
		rel.Conferencia = &conf
		rel.TerminadoEm = time.Now()
		return rel, nil
	}

	// --- Passo 7 (§D9): Barreira 3b — conferenciaId recalculado == gravado;
	// ValidarDecisoes; AplicarDecisoes ---
	var decisoes map[string]Decisao
	// (produção sem conferência já foi recusada antes da trava.)
	if opts.Conferencia != nil {
		if plano.ConferenciaID() != opts.Conferencia.ConferenciaID {
			diag := DiagnosticarDivergencia(*opts.Conferencia, plano)
			return nil, fmt.Errorf("importacao: %s — rode o ensaio de novo", diag)
		}
		decisoes, err = ValidarDecisoes(*opts.Conferencia, plano)
		if err != nil {
			return nil, err
		}
	}
	resolucao, err := AplicarDecisoes(plano, decisoes)
	if err != nil {
		return nil, err
	}

	aprovados, recusados, pendentes := 0, 0, 0
	for _, item := range plano.Itens {
		d := DecisaoPendente
		if v, ok := decisoes[item.ID]; ok {
			d = v
		}
		switch d {
		case DecisaoAprovar:
			aprovados++
		case DecisaoRecusar:
			recusados++
		default:
			pendentes++
		}
	}
	rel.CandidatosDecisao.Aprovados = aprovados
	rel.CandidatosDecisao.Recusados = recusados
	rel.CandidatosDecisao.Pendentes = pendentes

	// --- Passo 8 (§D9): Barreira 4 — desafio RECALCULADO da Resolucao
	// (harden R1-B2), último ato antes da escrita. Em seguida, escritaIniciada
	// vira true numa transação que confere o dono (Architect.md §D8) ---
	apagar := 0
	for _, n := range contagemModulo {
		apagar += n
	}
	desafio := GerarDesafio(opts.Fonte, apagar, len(resolucao.Novas))
	if opts.ConfirmarDesafio != nil {
		if err := opts.ConfirmarDesafio(desafio); err != nil {
			return nil, err
		}
	}
	if err := MarcarEscritaIniciada(ctx, client, execucaoID); err != nil {
		return nil, err
	}
	escritaIniciada = true

	// --- Passo 9 (§D9/§D11): ator sintético — reusa/adota/cria ---
	pessoasSvc := pessoas.NewService(client)
	pr, err := ResolverAtor(ctx, client, pessoasSvc)
	if err != nil {
		return nil, err
	}

	// --- Passo 10 (§D9/§D3): reset do módulo ---
	apagados, err := resetarModulo(ctx, client, pr, execucaoID, opts.Fonte, NovaVerificacaoDePosse(client, execucaoID))
	if err != nil {
		return nil, err
	}
	rel.Apagados = apagados

	// --- Passo 11 (§D9/§D6): pessoas — criar as novas, montar
	// map[idxOcorrencia]pessoaId, preencher contatos vazios ---
	verificarPosse := NovaVerificacaoDePossePlana(ctx, client, execucaoID)
	escritasDePessoas := 0
	contarEscritaDePessoa := func() error {
		escritasDePessoas++
		if escritasDePessoas%100 == 0 {
			return verificarPosse()
		}
		return nil
	}

	pessoaIDPorChave := make(map[string]string, len(resolucao.Novas))
	for i, nova := range resolucao.Novas {
		var contact *string
		if nova.Telefone != "" {
			c := nova.Telefone
			contact = &c
		}
		criada, cerr := pessoasSvc.CreatePessoa(ctx, pr, pessoas.CreatePessoaPayload{Name: nova.Nome, Contact: contact})
		if cerr != nil {
			return nil, fmt.Errorf("importacao: criando pessoa: %w", cerr)
		}
		pessoaIDPorChave[fmt.Sprintf("novo:%d", i)] = criada.ID
		rel.PessoasStats.Criadas++
		if err := contarEscritaDePessoa(); err != nil {
			return nil, err
		}
	}
	pessoaFinal := func(chave string) string {
		if id, ok := pessoaIDPorChave[chave]; ok {
			return id
		}
		return chave
	}
	pessoaDe := func(idxOcorrencia int) string {
		return pessoaFinal(resolucao.ChaveFinalPorGrupo[indicePessoa[idxOcorrencia]])
	}

	for gi := range grupos {
		if !strings.HasPrefix(resolucao.ChaveFinalPorGrupo[gi], "novo:") {
			rel.PessoasStats.Ligadas++
		}
		grupos[gi].PessoaID = pessoaFinal(resolucao.ChaveFinalPorGrupo[gi])
	}
	rel.Pessoas = grupos

	// Contatos divergentes (Architect.md §D11/§D12): decididos no Plano
	// (existente com contato preenchido e telefone da planilha fora dos
	// phoneKeys dela). Nada é escrito; só pessoaId + coordenadas, sem valor.
	// JaTinhaContato/Tombstone abaixo são OUTRA coisa: a existente tinha
	// contato vazio no Plano e deixou de ter (ou foi mesclada) até a escrita
	// — contam como não preenchidos, não como divergentes.
	rel.ContatosDivergentes = nil
	for _, d := range resolucao.Divergentes {
		d.PessoaID = pessoaFinal(d.PessoaID)
		rel.ContatosDivergentes = append(rel.ContatosDivergentes, d)
	}
	rel.PessoasStats.ContatosDivergentes = len(rel.ContatosDivergentes)
	for pessoaID, telefone := range resolucao.Preenchimentos {
		resultado, perr := pessoasSvc.PreencherContatoSeVazio(ctx, pr, pessoaID, telefone, string(opts.Fonte), execucaoID)
		if perr != nil {
			return nil, fmt.Errorf("importacao: preenchendo contato: %w", perr)
		}
		switch resultado {
		case pessoas.Preenchido:
			rel.PessoasStats.ContatosPreenchidos++
		case pessoas.JaTinhaContato, pessoas.Tombstone:
			rel.PessoasStats.ContatosNaoPreenchidos++
		}
		if err := contarEscritaDePessoa(); err != nil {
			return nil, err
		}
	}

	// --- Passo 11b (§D9/§D5, harden R1-W1): grava a procedência + aponta
	// ultimaCarga_<fonte> — ANTES dos registros do módulo. Uma queda nos
	// passos 12/13 não perde a procedência. ---
	procedencia := construirProcedencia(grupos, resolucao.ChaveFinalPorGrupo, pessoaFinal)
	if err := GravarProcedencia(ctx, client, execucaoID, opts.Fonte, procedencia); err != nil {
		return nil, err
	}
	rel.Procedencia = procedencia

	for _, par := range resolucao.Registrados {
		rel.CandidatosDecisao.Registrados = append(rel.CandidatosDecisao.Registrados, CandidatoRegistrado{
			A: pessoaFinal(par.A), B: pessoaFinal(par.B), Motivo: par.Motivo,
		})
	}

	// --- Passo 12 (§D9): registros do módulo, com verificarPosse a cada
	// 100 (dentro do executor) ---
	if err := exec.Escrever(ctx, pr, pessoaDe, NovaVerificacaoDePossePlana(ctx, client, execucaoID), obs, rel); err != nil {
		return nil, err
	}

	// --- Passo 13 (§D9/§D10c): verificação pós-escrita — contagem do
	// módulo == escrito; contagem TOTAL de pessoas ≥ antes + criadas.
	// Divergência → concluida-com-divergencia + aviso, sem desfazer nada. ---
	statusFinal := "concluida"
	for _, d := range DescritoresPorFonte[opts.Fonte] {
		esperado := rel.Contagens[d.Colecao]
		atual, cErr := contador.Contar(ctx, d.Colecao, d.CollectionGroup)
		if cErr != nil {
			return nil, cErr
		}
		if atual != esperado {
			rel.Avisos = append(rel.Avisos, fmt.Sprintf(
				"módulo %q: contagem final %d difere do esperado %d — outro módulo ou processo mudou durante a execução",
				d.Colecao, atual, esperado,
			))
			statusFinal = "concluida-com-divergencia"
		}
	}
	pessoasDepois, err := contador.Contar(ctx, pessoas.Collection, false)
	if err != nil {
		return nil, err
	}
	if pessoasDepois < estadoAntes.Pessoas+rel.PessoasStats.Criadas {
		rel.Avisos = append(rel.Avisos, fmt.Sprintf(
			"contagem de pessoas (%d) menor que o esperado (antes %d + criadas %d) após a execução — investigar",
			pessoasDepois, estadoAntes.Pessoas, rel.PessoasStats.Criadas,
		))
		statusFinal = "concluida-com-divergencia"
	}
	rel.Status = statusFinal
	rel.TerminadoEm = time.Now()

	// --- Passo 14 (§D9/§D8): finaliza o registro de execução e libera a
	// trava, numa transação que confere o dono ---
	camposFinais := map[string]interface{}{
		"status":          statusFinal,
		"terminadoEm":     rel.TerminadoEm.UTC(),
		"conferenciaId":   rel.ConferenciaID,
		"digitalCatalogo": rel.DigitalCatalogo,
		"backup":          opts.Backup,
		"politicaGuardas": politicaMapa,
		"contagens":       rel.Contagens,
		"apagados":        rel.Apagados,
		"pessoas": map[string]interface{}{
			"criadas":                rel.PessoasStats.Criadas,
			"ligadas":                rel.PessoasStats.Ligadas,
			"contatosPreenchidos":    rel.PessoasStats.ContatosPreenchidos,
			"contatosNaoPreenchidos": rel.PessoasStats.ContatosNaoPreenchidos,
			"contatosDivergentes":    rel.PessoasStats.ContatosDivergentes,
		},
		"candidatos": map[string]interface{}{
			"aprovados":   rel.CandidatosDecisao.Aprovados,
			"recusados":   rel.CandidatosDecisao.Recusados,
			"pendentes":   rel.CandidatosDecisao.Pendentes,
			"registrados": registradosParaDoc(rel.CandidatosDecisao.Registrados),
		},
	}
	if rel.AssumiuDe != "" {
		camposFinais["assumiuDe"] = rel.AssumiuDe
	}
	if err := FinalizarExecucaoELiberarTrava(ctx, client, execucaoID, camposFinais); err != nil {
		return nil, err
	}
	execucaoID = "" // já finalizada — o defer de liberação vira no-op

	return rel, nil
}

// EscreverRelatorio grava o relatório em disco — usado por
// cmd/importar/main.go depois de Executar.
func EscreverRelatorio(rel *Relatorio, dados string) (string, error) {
	return rel.Escrever(dados)
}
