// Package carga é o coração de segurança do importador de dados reais
// (specs/archive/2026-09-05-importacao-dados-reais-2026). Duas responsabilidades: abrir a conexão
// com um destino PROVADO e emitir o token que habilita o caminho de carga
// histórica (política de guardas de data) nos services de domínio.
//
// Princípio do desenho (Architect.md §D3): não existe uma função que ESCOLHE
// entre destinos. Emulador/nuvem-de-teste vivem aqui; produção vive em
// producao.go, arquivo separado, para que todo diff que toque produção seja
// visivelmente um diff de produção. Trocar de destino é chamar outra função,
// nunca mudar o valor de um argumento.
package carga

import (
	"context"
	"fmt"
	"net"
	"os"
	"time"

	"cloud.google.com/go/firestore"
	"google.golang.org/api/option"
)

// destino identifica, internamente, a que banco um token de Autorizacao dá
// acesso. Tipo não-exportado: o conjunto de valores é fechado por este pacote.
type destino string

const (
	destinoEmulador destino = "emulador"
	destinoTeste    destino = "test-evinha"
	destinoProducao destino = "producao"
)

// Autorizacao é interface SELADA: o método destinoInterno é unexported, então
// só este pacote pode implementá-la. Os services de domínio aceitam um token
// sem saber (nem precisar saber) qual destino ele carrega — só que ele veio de
// carga.Abrir ou carga.AbrirProducao, depois de o destino estar provado.
type Autorizacao interface {
	destinoInterno() destino
}

type autorizacao struct {
	d destino
}

func (a autorizacao) destinoInterno() destino { return a.d }

// DestinoDe expõe, em texto, o destino que o token já carrega: "emulador",
// "test-evinha" ou "producao". Existe por duas razões (R1-W7):
//
//  1. O documento de `importacoes` grava `destino`. Sem este acessor, o
//     orquestrador teria de RE-DERIVAR o destino a partir das flags — o padrão
//     "o ambiente vota" que o Analyst.md §Regras proíbe. O dado já existe
//     dentro do token; faltava só um jeito de lê-lo.
//  2. Permite a `importacao.Executar` afirmar COERÊNCIA entre o client que
//     recebeu e o token que recebeu, antes da fase de escrita. Um token de
//     teste chegando junto com um client de produção (ou o inverso) é a falha
//     silenciosa mais cara concebível aqui, e vira erro fatal em vez de
//     esperança.
//
// Não é escape hatch: DestinoDe LÊ, nunca decide. O destino continua sendo
// fixado por qual função foi chamada (Abrir ou AbrirProducao).
func DestinoDe(a Autorizacao) string {
	return string(a.destinoInterno())
}

// projetoTeste é o projeto Firestore usado pelos dois destinos de teste
// (emulador e nuvem). O identificador de produção NÃO aparece neste arquivo,
// em nenhuma forma — ver producao.go.
const projetoTeste = "test-evinha"

// Opcoes configura Abrir — só os dois destinos de teste.
type Opcoes struct {
	// Nuvem, quando true, conecta em test-evinha na nuvem (ADC) em vez do
	// emulador local.
	Nuvem bool
	// Confirmacao é a frase digitada pela operadora; só relevante com Nuvem.
	Confirmacao string
}

// FraseConfirmacao é a frase exata exigida para escrever em test-evinha na
// nuvem. Comparação exata, sem normalização generosa.
const FraseConfirmacao = "subir dados reais para test-evinha"

const emuladorHostEnv = "FIRESTORE_EMULATOR_HOST"

// dialTimeout espelha testsupport — 2s é suficiente para um emulador local já
// de pé e curto o bastante para não deixar a operadora esperando por um
// emulador que nunca vai responder.
const dialTimeout = 2 * time.Second

// Abrir conecta a um dos dois destinos de TESTE — emulador (default) ou
// test-evinha na nuvem (Opcoes.Nuvem) — e NUNCA alcança produção: o
// identificador de produção não aparece neste arquivo, em nenhuma forma.
//
// FIREBASE_PROJECT_ID nunca é lido aqui, em nenhum dos dois caminhos: é a
// variável que, numa máquina configurada para produção, aponta para produção.
// Qual destino vale é decidido só por Opcoes.Nuvem, nunca por dado de
// ambiente.
func Abrir(ctx context.Context, o Opcoes) (*firestore.Client, Autorizacao, error) {
	host := os.Getenv(emuladorHostEnv)

	if o.Nuvem {
		if host != "" {
			return nil, nil, fmt.Errorf(
				"carga: %s está setada, mas --nuvem exige que ela esteja AUSENTE — "+
					"com ela setada a ferramenta falaria com o emulador, não com test-evinha "+
					"na nuvem. Rode este comando fora do %s do justfile, num shell sem a var",
				emuladorHostEnv, emuladorHostEnv,
			)
		}
		if o.Confirmacao != FraseConfirmacao {
			return nil, nil, fmt.Errorf(
				"carga: confirmação incorreta para test-evinha na nuvem — "+
					"digite exatamente %q para confirmar", FraseConfirmacao,
			)
		}
		client, err := firestore.NewClient(ctx, projetoTeste)
		if err != nil {
			return nil, nil, fmt.Errorf("carga: falha ao conectar em test-evinha na nuvem: %w", err)
		}
		return client, autorizacao{d: destinoTeste}, nil
	}

	// Caminho padrão: emulador local.
	if host == "" {
		return nil, nil, fmt.Errorf(
			"carga: %s ausente — a ferramenta exige o emulador do Firestore de pé "+
				"(just emulators) e a var setada. Use `just importar`, que injeta a var "+
				"automaticamente, ou exporte-a manualmente antes de rodar `go run ./cmd/importar`",
			emuladorHostEnv,
		)
	}
	conn, err := net.DialTimeout("tcp", host, dialTimeout)
	if err != nil {
		return nil, nil, fmt.Errorf(
			"carga: emulador do Firestore inalcançável em %s: %w — rode `just emulators` "+
				"em outro terminal antes de importar", host, err,
		)
	}
	_ = conn.Close()

	client, err := firestore.NewClient(ctx, projetoTeste,
		option.WithEndpoint(host),
		option.WithoutAuthentication(),
	)
	if err != nil {
		return nil, nil, fmt.Errorf("carga: falha ao conectar no emulador: %w", err)
	}
	return client, autorizacao{d: destinoEmulador}, nil
}

// Regra é a política para UMA guarda de data.
type Regra string

const (
	// Aplicar é o comportamento de produção: a guarda recusa a linha. Default
	// de toda BR ausente do mapa de Politica.
	Aplicar Regra = "aplicar"
	// Suspender não recusa a linha, mas CONTA (via Observador) quanto ela
	// teria recusado.
	Suspender Regra = "suspender"
)

// Observador recebe o aviso de que uma guarda suspensa TERIA recusado uma
// linha. Interface mínima de propósito: o pacote de domínio (almoco,
// atendimento) não conhece o relatório do importador, só sabe que existe
// alguém para avisar.
type Observador interface {
	GuardaSuspensa(br string)
}

// Politica mapeia BR → Regra. O zero value é seguro: toda BR ausente do mapa
// devolve Aplicar — comportamento idêntico ao de produção. Uma guarda nova que
// apareça no código amanhã nasce aplicada, nunca suspensa por acidente.
type Politica struct {
	porBR map[string]Regra
	obs   Observador
}

// BRsConfiguraveis é a lista FECHADA de guardas de data que a política pode
// suspender (Architect.md §D4, tabela "sítios afetados"). Nome de BR fora
// desta lista, digitado em --guarda-de-data, é erro fatal — nunca ignorado em
// silêncio.
var BRsConfiguraveis = []string{
	"BR-ALM-EVT-002",
	"BR-ACL-014",
	"BR-AF-AGD-004",
	"BR-AF-PSS-011",
}

func brConhecida(br string) bool {
	for _, b := range BRsConfiguraveis {
		if b == br {
			return true
		}
	}
	return false
}

// ConstruirPolitica monta a Politica efetiva a partir da política coletiva
// (--guardas-de-data, aplicada às quatro BRs configuráveis) e das overrides
// por BR (--guarda-de-data, repetível — a última menção de uma BR vence, que
// é a semântica natural de atribuir a uma chave de mapa). obs pode ser nil.
//
// BR desconhecida em overridesPorBR é erro fatal: uma flag digitada errada que
// fosse ignorada em silêncio produziria uma importação com a guarda ainda
// ligada e uma operadora convencida do contrário.
func ConstruirPolitica(coletiva Regra, overridesPorBR map[string]Regra, obs Observador) (Politica, error) {
	porBR := make(map[string]Regra, len(BRsConfiguraveis))
	for _, br := range BRsConfiguraveis {
		porBR[br] = coletiva
	}
	for br, r := range overridesPorBR {
		if !brConhecida(br) {
			return Politica{}, fmt.Errorf(
				"carga: BR desconhecida em --guarda-de-data: %q — as guardas configuráveis são %v",
				br, BRsConfiguraveis,
			)
		}
		porBR[br] = r
	}
	return Politica{porBR: porBR, obs: obs}, nil
}

// De devolve a Regra efetiva para uma BR. Ausente do mapa (inclusive Politica
// zero value) devolve Aplicar.
func (p Politica) De(br string) Regra {
	if p.porBR == nil {
		return Aplicar
	}
	if r, ok := p.porBR[br]; ok {
		return r
	}
	return Aplicar
}

// Suspensa é consultada SÓ DEPOIS de a condição da guarda ter sido avaliada
// como verdadeira (Architect.md §D4, "forma canônica do desvio" — a ordem dos
// operandos no `&&` do chamador é o que garante isso, não este método).
//
// Contrato:
//   - De(br) == Aplicar  → devolve false SEM tocar o Observador. É o caminho
//     do binário do servidor, onde obs é nil: tocar aqui entraria em panic.
//   - De(br) == Suspender → avisa o Observador se ele não for nil, e devolve
//     true. Uma notificação por chamada — o chamador só invoca Suspensa nas
//     linhas que a guarda teria de fato recusado.
//   - BR desconhecida (fora da tabela fechada de guardas configuráveis) nunca
//     chega aqui: a validação da flag de CLI já teria abortado antes.
func (p Politica) Suspensa(br string) bool {
	if p.De(br) != Suspender {
		return false
	}
	if p.obs != nil {
		p.obs.GuardaSuspensa(br)
	}
	return true
}
