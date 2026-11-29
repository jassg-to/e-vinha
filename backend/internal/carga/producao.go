// ⚠️ ESTE ARQUIVO ESCREVE NO BANCO REAL DA ASSOCIAÇÃO. Ver Architect.md §D3.
//
// A separação em arquivo próprio não é organização: é para que toda revisão de
// diff que toque produção seja visivelmente uma revisão de produção.
//
// Este arquivo implementa quatro das "seis barreiras" do caminho de produção
// (1, 2, 3 e 4). As outras duas — Barreira 5 (por fonte: só o executor da
// fonte e o descritor dela existem na execução, mais a sonda de coleção de
// topo desconhecida) e Barreira 6 (estadoAntes registrado, com todos os
// descritores) — vivem em importacao/executar.go (§D10), porque valem
// também nos dois destinos de teste (R1-B4) e exigem um *firestore.Client já
// aberto para consultar coleções.
//
// A ordem de execução real é 1 → 2 → 3 → 5 → 6 → 4 (R1-W5): a Barreira 4
// (desafio digitado) é o ÚLTIMO ato antes da escrita, não o primeiro. Por
// isso AbrirProducao (barreiras 1-3) e ConferirDesafio (barreira 4) são
// funções SEPARADAS, chamadas em momentos diferentes pelo orquestrador —
// AbrirProducao logo no início, ConferirDesafio só depois das Barreiras 5 e 6.
package carga

import (
	"context"
	"fmt"
	"os"
	"time"

	"cloud.google.com/go/firestore"
	"google.golang.org/api/option"
)

// projetoProducao é o projeto Firestore real da associação. Não aparece em
// nenhum outro arquivo deste pacote.
const projetoProducao = "evinha-6fc89"

// CredencialEnv é a ÚNICA origem de credencial aceita para produção. Sem
// fallback para Application Default Credentials — é a resposta direta ao modo
// de falha do AD-011 ("eu estava logada como owner no gcloud" deixa de ser
// suficiente para escrever no banco da associação).
const CredencialEnv = "EVINHA_CREDENCIAL_PRODUCAO"

// janelaConferencia é o teto de idade de uma conferência revalidada
// (Barreira 3a). Passado esse tempo, a operadora tem de rodar --simular de
// novo.
//
// 120 minutos, não 60 (Q-C, decisão da dona em 2026-09-24, trade-off
// consciente — Architect.md §D7, AD-069). A janela CURTA da Barreira 3a
// (AD-052) limita quanto tempo uma conferência aprovada continua valendo;
// dobrá-la ENFRAQUECE essa barreira — uma conferência de até 2h ainda passa
// na 3a. Aceito porque a revisão item a item de uma conferência grande pode
// levar mais de uma hora, e perder a revisão por tempo obrigaria a refazê-la
// do zero. O que compensa em parte: a Barreira 3b (importacao/executar.go)
// continua recalculando o Plano sob a trava e recusa se planilha, catálogo,
// módulo ou última carga mudaram, qualquer que seja a idade da conferência —
// o que a janela ainda protege sozinha (importador recompilado, política
// trocada, "esqueci que tinha essa conferência") fica protegido por 2h em
// vez de 1h.
const janelaConferencia = 120 * time.Minute

// Conferencia é o retrato — já carregado em memória, sem I/O de arquivo daqui
// para frente — de uma simulação `--producao --simular`. Quem monta este valor
// a partir do JSON em disco e recalcula os hashes "de agora" é
// importacao/conferencia.go (a revalidação da Barreira 3); este pacote só
// compara valores já carregados, o que mantém AbrirProducao testável sem
// tocar disco.
type Conferencia struct {
	// Destino tem de ser exatamente "producao" — string(destinoProducao).
	Destino string
	// GeradoEm é o instante em que a simulação rodou.
	GeradoEm time.Time
	// HashesFontes é o sha256 do CONTEÚDO LIDO da fonte (Architect.md §D8,
	// AD-058) — um mapa de UMA chave desde a importação por fonte (Passo
	// 12; antes tinha três, uma por fonte "almoco"/"atendimento"/"membros"
	// juntas). Antes da migração para fonte Google Sheets era o sha256 dos
	// bytes do `.xlsx`; renomeado de HashesArquivos porque não há mais
	// arquivo nenhum. Capturado NA SIMULAÇÃO.
	HashesFontes map[string]string
	// Politica é a política efetiva das quatro guardas de data, capturada NA
	// SIMULAÇÃO.
	Politica map[string]Regra
	// Desafio é uma PRÉVIA (Architect.md §D7, harden R1-B2) — NÃO é mais "o
	// texto exato a digitar". A conferência é gravada com as decisões
	// PADRÃO (tudo pendente), mas cada aprovação da dona muda o número de
	// pessoas novas; a execução real recalcula o desafio a partir da
	// Resolucao (depois das decisões aplicadas, importacao/executar.go §D9
	// passo 8) e é ESSE texto recalculado que `ConferirDesafio` confere —
	// nunca este campo.
	Desafio string
}

// OpcoesProducao configura AbrirProducao. Os campos que comparam contra
// Conferencia (HashesAtuais, PoliticaAgora) são calculados por
// importacao/conferencia.go a partir dos arquivos reais — este pacote nunca
// lê um arquivo de dado.
type OpcoesProducao struct {
	// Conferencia é o resultado, já revalidado quanto a existência e parse,
	// da simulação apontada por --conferido.
	Conferencia Conferencia
	// HashesAtuais são os sha256 do conteúdo lido das 3 fontes AGORA, no
	// momento da execução real — vêm de FontesLidas.Hashes(), sobre uma
	// busca nova da planilha viva (Architect.md §D8); antes da migração
	// eram recalculados de bytes de arquivo.
	HashesAtuais map[string]string
	// PoliticaAgora é a política de guardas pedida NESTA execução (pelas
	// flags --guarda-de-data desta invocação).
	PoliticaAgora map[string]Regra
	// GuardasColetiva é true quando a operadora usou a forma coletiva
	// --guardas-de-data em vez de nomear BR por BR. Sempre recusada em
	// produção (Contrato de CLI): suspender uma guarda no banco real exige
	// nomeá-la, uma a uma.
	GuardasColetiva bool
	// Backup é a URI declarada via --backup. Obrigatória; registrada no doc
	// de importacoes; NUNCA verificada por esta ferramenta (Architect.md §D3,
	// "Backup prévio").
	Backup string
	// agora permite ao teste injetar um relógio determinístico. Zero value
	// usa time.Now.
	agora func() time.Time
}

func (o OpcoesProducao) now() time.Time {
	if o.agora != nil {
		return o.agora()
	}
	return time.Now()
}

// AbrirProducao executa as Barreiras 1, 2 e 3 — nesta ordem — e devolve um
// client conectado a produção e o token de Autorizacao correspondente.
//
// A Barreira 4 (desafio digitado) NÃO é verificada aqui: ela é o último ato
// antes da escrita, depois das Barreiras 5 e 6 do orquestrador, e é conferida
// por ConferirDesafio (mesmo arquivo), chamada separadamente.
func AbrirProducao(ctx context.Context, o OpcoesProducao) (*firestore.Client, Autorizacao, error) {
	// Barreira 1 · flag própria, ambiente coerente. O inverso da checagem do
	// emulador: aqui a var TEM de estar ausente.
	if host := os.Getenv(emuladorHostEnv); host != "" {
		return nil, nil, fmt.Errorf(
			"carga: %s está setada (%q) — --producao exige que ela esteja AUSENTE. "+
				"Com ela setada, a operadora acreditaria estar escrevendo em produção "+
				"enquanto fala com o emulador. Rode este comando num shell que não passou "+
				"pelo `export` global do justfile",
			emuladorHostEnv, host,
		)
	}

	// Barreira 2 · credencial deliberada, sem fallback para ADC.
	credPath := os.Getenv(CredencialEnv)
	if credPath == "" {
		return nil, nil, fmt.Errorf(
			"carga: %s ausente — --producao exige uma credencial de service account "+
				"apontada explicitamente. Esta ferramenta NUNCA cai em Application Default "+
				"Credentials: 'eu estava logada como owner no gcloud' não é suficiente para "+
				"escrever no banco da associação",
			CredencialEnv,
		)
	}
	if info, err := os.Stat(credPath); err != nil || info.IsDir() {
		return nil, nil, fmt.Errorf(
			"carga: %s aponta para %q, que não é um arquivo legível: %v",
			CredencialEnv, credPath, err,
		)
	}

	// A forma coletiva de suspensão de guarda não é aceita em produção —
	// suspender exige nomear a BR, uma a uma.
	if o.GuardasColetiva {
		return nil, nil, fmt.Errorf(
			"carga: --guardas-de-data (forma coletiva) é recusada em --producao — " +
				"suspenda cada guarda nomeando-a, uma a uma, com --guarda-de-data BR-XXX=suspender",
		)
	}
	if o.Backup == "" {
		return nil, nil, fmt.Errorf(
			"carga: --backup é obrigatória em --producao — a URI é registrada no documento " +
				"de importacoes e NÃO é verificada por esta ferramenta; o backup em si é " +
				"responsabilidade da operadora",
		)
	}

	// Barreira 3 · ensaio obrigatório, revalidado.
	if o.Conferencia.Destino != string(destinoProducao) {
		return nil, nil, fmt.Errorf(
			"carga: a conferência em --conferido é de destino %q, não de produção — "+
				"rode `importar --producao --simular` para gerar uma conferência válida",
			o.Conferencia.Destino,
		)
	}
	idade := o.now().Sub(o.Conferencia.GeradoEm)
	if idade < 0 {
		return nil, nil, fmt.Errorf(
			"carga: a conferência tem data no futuro (%s) — relógio da máquina ajustado ou "+
				"arquivo copiado de outra máquina. Gere uma conferência nova",
			o.Conferencia.GeradoEm.Format(time.RFC3339),
		)
	}
	if idade > janelaConferencia {
		return nil, nil, fmt.Errorf(
			"carga: a conferência foi gerada há %s, mais que os %s permitidos — rode "+
				"`importar --producao --simular` de novo antes de executar",
			idade.Round(time.Second), janelaConferencia,
		)
	}
	if !hashesIguais(o.Conferencia.HashesFontes, o.HashesAtuais) {
		return nil, nil, fmt.Errorf(
			"carga: o conteúdo lido da fonte está diferente do que foi conferido. Duas causas " +
				"plausíveis: a planilha mudou desde a simulação, ou o importador foi recompilado " +
				"desde a conferência (o hash depende também da lista de abas e da regra de " +
				"conversão de valor, não só do conteúdo da planilha). Rode " +
				"`importar --fonte ... --simular` de novo sobre a planilha atual",
		)
	}
	if !politicaIgual(o.Conferencia.Politica, o.PoliticaAgora) {
		return nil, nil, fmt.Errorf(
			"carga: a política de guardas de data pedida agora é diferente da política " +
				"conferida na simulação — rode `importar --producao --simular` de novo com as " +
				"mesmas flags --guarda-de-data que serão usadas na execução",
		)
	}

	client, err := firestore.NewClient(ctx, projetoProducao, option.WithCredentialsFile(credPath))
	if err != nil {
		return nil, nil, fmt.Errorf("carga: falha ao conectar em produção: %w", err)
	}
	return client, autorizacao{d: destinoProducao}, nil
}

// OpcoesProducaoSimular configura AbrirProducaoParaSimular. Só as barreiras
// que fazem sentido ANTES de existir uma conferência — é exatamente
// `--producao --simular` que gera a primeira. Backup não é exigido aqui: o
// Contrato de CLI só o torna obrigatório sem --simular.
type OpcoesProducaoSimular struct {
	// GuardasColetiva segue recusada mesmo em --simular: a simulação relatada
	// tem de descrever a mesma política que a execução real usaria.
	GuardasColetiva bool
}

// Divergência de spec (CLAUDE.md §Convenções gerais): esta função NÃO consta
// em `Architect.md` §D3 nem em §Arquivos a criar — é acréscimo da Fase 4.
// Necessária porque a primeira `--producao --simular` não tem conferência
// anterior para revalidar, então `AbrirProducao` (que exige `--conferido`)
// não serve. Segura por construção: só é chamada sob `if simular`
// (cmd/importar/main.go) com `Simular: true` fixo no literal de
// `OpcoesExecucao`, e `Executar` retorna antes da Fase 4/escrita — nunca
// devolve capacidade de escrita em produção. Ver EvalReport.md F6.
//
// AbrirProducaoParaSimular conecta a produção para `--producao --simular`:
// Barreiras 1 e 2 (ambiente coerente, credencial deliberada) valem
// incondicionalmente, mas a Barreira 3 (conferência revalidada) não se
// aplica — não existe conferência anterior para revalidar na primeira
// simulação, e AbrirProducao continua sendo o único caminho para a execução
// REAL (que exige --conferido). Nunca escreve: quem chama isto só faz
// leituras (verificar alvo, ler planilhas) e emite o arquivo de conferência.
//
// Duplica deliberadamente as Barreiras 1-2 de AbrirProducao em vez de
// extrair um helper compartilhado — este arquivo prioriza cada função de
// conexão a produção ser lida inteira, sem indireção, na revisão de diff que
// toca produção (mesmo raciocínio de "producao.go em arquivo separado").
func AbrirProducaoParaSimular(ctx context.Context, o OpcoesProducaoSimular) (*firestore.Client, Autorizacao, error) {
	if host := os.Getenv(emuladorHostEnv); host != "" {
		return nil, nil, fmt.Errorf(
			"carga: %s está setada (%q) — --producao exige que ela esteja AUSENTE. "+
				"Com ela setada, a operadora acreditaria estar conferindo produção "+
				"enquanto fala com o emulador. Rode este comando num shell que não passou "+
				"pelo `export` global do justfile",
			emuladorHostEnv, host,
		)
	}

	credPath := os.Getenv(CredencialEnv)
	if credPath == "" {
		return nil, nil, fmt.Errorf(
			"carga: %s ausente — --producao exige uma credencial de service account "+
				"apontada explicitamente. Esta ferramenta NUNCA cai em Application Default "+
				"Credentials", CredencialEnv,
		)
	}
	if info, err := os.Stat(credPath); err != nil || info.IsDir() {
		return nil, nil, fmt.Errorf(
			"carga: %s aponta para %q, que não é um arquivo legível: %v",
			CredencialEnv, credPath, err,
		)
	}

	if o.GuardasColetiva {
		return nil, nil, fmt.Errorf(
			"carga: --guardas-de-data (forma coletiva) é recusada em --producao, inclusive em " +
				"--simular — suspenda cada guarda nomeando-a, uma a uma, com --guarda-de-data BR-XXX=suspender",
		)
	}

	client, err := firestore.NewClient(ctx, projetoProducao, option.WithCredentialsFile(credPath))
	if err != nil {
		return nil, nil, fmt.Errorf("carga: falha ao conectar em produção: %w", err)
	}
	return client, autorizacao{d: destinoProducao}, nil
}

// FraseDesafioMigracao é a frase fixa que a operadora digita para autorizar
// `migrar-contatos --producao --aplicar` (telefone-padrao-busca-final, passo
// 14). Fixa — não calculada de um plano — porque esta ferramenta não tem
// conferência de planilha; o que protege a escrita é a leitura prévia do
// relatório da simulação, o backup declarado e esta digitação deliberada.
const FraseDesafioMigracao = "migrar contatos em producao"

// OpcoesProducaoMigracao configura AbrirProducaoParaMigracao.
type OpcoesProducaoMigracao struct {
	// Aplicar é true para --aplicar. Só com ele valem as barreiras de escrita
	// (backup e desafio digitado); a simulação só LÊ.
	Aplicar bool
	// Backup é a URI declarada via --backup (export do Firestore). Obrigatória
	// com Aplicar; registrada, NUNCA verificada por esta ferramenta.
	Backup string
	// Desafio é o que a operadora digitou; conferido contra FraseDesafioMigracao
	// (comparação exata, ConferirDesafio). Obrigatório com Aplicar.
	Desafio string
}

// AbrirProducaoParaMigracao conecta a produção para o binário migrar-contatos.
// Barreiras 1 e 2 (ambiente coerente, credencial deliberada, sem fallback para
// ADC) valem SEMPRE, inclusive na simulação. Com Aplicar, também o backup
// declarado e o desafio digitado (frase fixa própria). As barreiras de
// conferência de planilha do importador não se aplicam: aqui não há planilha.
//
// Duplica de propósito as Barreiras 1-2 (mesmo raciocínio de
// AbrirProducaoParaSimular: cada função de conexão a produção é lida inteira,
// sem indireção, na revisão de diff que toca produção). Todo erro de barreira
// retorna ANTES de firestore.NewClient: nenhum client nasce num caminho de recusa.
func AbrirProducaoParaMigracao(ctx context.Context, o OpcoesProducaoMigracao) (*firestore.Client, error) {
	if host := os.Getenv(emuladorHostEnv); host != "" {
		return nil, fmt.Errorf(
			"carga: %s está setada (%q) — --producao exige que ela esteja AUSENTE. "+
				"Com ela setada, a operadora acreditaria estar migrando produção "+
				"enquanto fala com o emulador. Rode este comando num shell que não passou "+
				"pelo `export` global do justfile",
			emuladorHostEnv, host,
		)
	}

	credPath := os.Getenv(CredencialEnv)
	if credPath == "" {
		return nil, fmt.Errorf(
			"carga: %s ausente — --producao exige uma credencial de service account "+
				"apontada explicitamente. Esta ferramenta NUNCA cai em Application Default "+
				"Credentials", CredencialEnv,
		)
	}
	if info, err := os.Stat(credPath); err != nil || info.IsDir() {
		return nil, fmt.Errorf(
			"carga: %s aponta para %q, que não é um arquivo legível: %v",
			CredencialEnv, credPath, err,
		)
	}

	if o.Aplicar {
		if o.Backup == "" {
			return nil, fmt.Errorf(
				"carga: --backup é obrigatória em --producao --aplicar — rode `gcloud firestore export` " +
					"(com --project explícito) antes e passe a URI aqui; ela é registrada e NÃO verificada " +
					"por esta ferramenta. O backup é o único rollback desta migração",
			)
		}
		if err := ConferirDesafio(FraseDesafioMigracao, o.Desafio); err != nil {
			return nil, fmt.Errorf("carga: para aplicar em produção, digite exatamente %q — %w", FraseDesafioMigracao, err)
		}
	}

	client, err := firestore.NewClient(ctx, projetoProducao, option.WithCredentialsFile(credPath))
	if err != nil {
		return nil, fmt.Errorf("carga: falha ao conectar em produção: %w", err)
	}
	return client, nil
}

// ConferirDesafio implementa a Barreira 4: comparação EXATA, sem normalização
// generosa (sem trim, sem case-fold). Chamada pelo orquestrador depois das
// Barreiras 5 e 6 — é o último ato antes da fase de escrita.
func ConferirDesafio(esperado, digitado string) error {
	if digitado != esperado {
		return fmt.Errorf(
			"carga: desafio incorreto — a resposta precisa ser exatamente o texto impresso " +
				"no resumo desta execução, sem espaços a mais ou a menos",
		)
	}
	return nil
}

func hashesIguais(a, b map[string]string) bool {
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

func politicaIgual(a, b map[string]Regra) bool {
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

// ProjetoEsperado devolve o projeto Firestore que um token de Autorizacao
// deveria alcançar — usado por importacao.Executar para afirmar coerência
// entre o token recebido e o *firestore.Client recebido, ANTES da fase de
// escrita (R1-W7): um token de teste chegando junto com um client de
// produção (ou o inverso) é a falha silenciosa mais cara concebível aqui.
// Vive em producao.go, não em carga.go, porque é o único lugar onde
// referenciar projetoProducao é esperado.
func ProjetoEsperado(a Autorizacao) string {
	if a.destinoInterno() == destinoProducao {
		return projetoProducao
	}
	return projetoTeste
}
