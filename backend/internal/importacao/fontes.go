package importacao

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/text/unicode/norm"

	"github.com/jassg-to/e-vinha/backend/internal/googlesheets"
)

// nomesFontes é o conjunto FECHADO de nomes lógicos que dados-reais/
// fontes.json precisa ter — um por planilha (Analyst.md §Q5: os nomes
// lógicos sobrevivem à troca de fonte; o que muda é para que eles resolvem).
var nomesFontes = []string{"almoco", "atendimento", "membros"}

// Fontes é o resultado de ler dados-reais/fontes.json — um link por nome
// lógico (Architect.md §D6).
type Fontes struct {
	Almoco      string
	Atendimento string
	Membros     string
}

// lerFontes lê e valida o JSON de fontes (Architect.md §D1). Só a chave da
// FONTE ESCOLHIDA é exigida; as outras duas passam a ser OPCIONAIS — mas,
// se presentes, continuam validadas (não podem ser vazias). Chave
// desconhecida continua sendo recusada. Falha dura, nunca default
// silencioso: arquivo ausente, JSON inválido, chave obrigatória ausente,
// chave presente vazia ou chave desconhecida são todas recusa nomeando O
// QUE faltou — nunca ecoando o VALOR (que é um link para um documento
// privado com dado pessoal real).
func lerFontes(caminho string, fonte Fonte) (Fontes, error) {
	bytes, err := os.ReadFile(caminho)
	if err != nil {
		return Fontes{}, fmt.Errorf(
			"importacao: não encontrei o arquivo de fontes em %s — ele precisa ter pelo menos a chave %q "+
				"(a fonte escolhida) com o LINK da planilha correspondente. "+
				"Ver o runbook, seção de pré-requisitos (.claude/procedures/IMPORTACAO_DADOS_REAIS.md)",
			caminho, string(fonte),
		)
	}

	var bruto map[string]string
	if err := json.Unmarshal(bytes, &bruto); err != nil {
		return Fontes{}, fmt.Errorf("importacao: %s não é um JSON de fontes válido", caminho)
	}

	for chave := range bruto {
		conhecida := false
		for _, esperada := range nomesFontes {
			if chave == esperada {
				conhecida = true
				break
			}
		}
		if !conhecida {
			return Fontes{}, fmt.Errorf(
				"importacao: %s tem uma chave desconhecida: %q — as chaves esperadas são exatamente "+
					"\"almoco\", \"atendimento\" e \"membros\"", caminho, chave,
			)
		}
	}

	valores := make(map[string]string, len(nomesFontes))
	for _, nome := range nomesFontes {
		v, presente := bruto[nome]
		obrigatoria := nome == string(fonte)
		if !presente {
			if obrigatoria {
				return Fontes{}, fmt.Errorf(
					"importacao: %s não tem a chave %q (a fonte escolhida) — precisa ser o link da planilha "+
						"correspondente", caminho, nome,
				)
			}
			continue // fonte opcional ausente: tudo bem (Architect.md §D1) — ela não vai ser lida mesmo
		}
		if strings.TrimSpace(v) == "" {
			return Fontes{}, fmt.Errorf(
				"importacao: %s tem a chave %q com o valor vazio — remova a chave ou preencha o link da planilha",
				caminho, nome,
			)
		}
		valores[nome] = v
	}
	return Fontes{Almoco: valores["almoco"], Atendimento: valores["atendimento"], Membros: valores["membros"]}, nil
}

// GuardaCredencialCompartilhada recusa se a credencial de LEITURA
// (EVINHA_CREDENCIAL_GOOGLE_SHEETS) e a de PRODUÇÃO
// (EVINHA_CREDENCIAL_PRODUCAO) apontarem para o MESMO arquivo — comparação
// por caminho absoluto, com symlinks resolvidos, nunca por string crua
// (Architect.md §D7, mecanismo de L-015). Sem isto, a credencial de
// produção passaria a estar presente em todo `--simular` contra o
// emulador, e a Barreira 2 (credencial deliberada, sem fallback para ADC)
// viraria decorativa.
func GuardaCredencialCompartilhada(caminhoLeitura, caminhoProducao string) error {
	if caminhoLeitura == "" || caminhoProducao == "" {
		return nil // nada a comparar — cada checagem de ausência é responsabilidade de quem exige a var
	}
	if caminhoAbsoluto(caminhoLeitura) == caminhoAbsoluto(caminhoProducao) {
		return fmt.Errorf(
			"importacao: EVINHA_CREDENCIAL_GOOGLE_SHEETS e EVINHA_CREDENCIAL_PRODUCAO apontam para o MESMO " +
				"arquivo. A credencial de leitura das planilhas tem de ser uma service account própria, separada " +
				"da credencial de escrita em produção — se as duas forem a mesma, a Barreira 2 deixa de significar " +
				"alguma coisa, porque a credencial de produção passaria a estar presente em toda execução de " +
				"ensaio. Ver o runbook, seção de pré-requisitos.",
		)
	}
	return nil
}

func caminhoAbsoluto(caminho string) string {
	resolvido, err := filepath.EvalSymlinks(caminho)
	if err != nil {
		resolvido = caminho
	}
	abs, err := filepath.Abs(resolvido)
	if err != nil {
		return resolvido
	}
	return abs
}

// GuardaDeAbas recusa se a planilha viva tiver uma aba que não está nem em
// `lidas` nem em `toleradas` (aba a mais), OU se faltar uma aba esperada de
// qualquer uma das duas listas (aba a menos) — Architect.md §D5. É o edge
// case mais perigoso do modo vivo: sem esta guarda, uma aba nova (ex.: um
// evento de 2027) seria tratada como dado da carga atual, em silêncio.
func GuardaDeAbas(fonte string, encontradas, lidas, toleradas []string) error {
	esperadas := make(map[string]bool, len(lidas)+len(toleradas))
	todasEsperadas := make([]string, 0, len(lidas)+len(toleradas))
	for _, a := range lidas {
		esperadas[a] = true
		todasEsperadas = append(todasEsperadas, a)
	}
	for _, a := range toleradas {
		esperadas[a] = true
		todasEsperadas = append(todasEsperadas, a)
	}

	encontradasSet := make(map[string]bool, len(encontradas))
	for _, a := range encontradas {
		encontradasSet[a] = true
	}

	for _, a := range encontradas {
		if esperadas[a] {
			continue
		}
		if candidata, achou := abaMaisProximaPorNormalizacao(a, todasEsperadas); achou {
			return fmt.Errorf(
				"importacao: fonte %q: a planilha tem uma aba %+q que o importador não reconhece, mas espera "+
					"%+q — os dois nomes são visualmente idênticos e divergem só em normalização Unicode "+
					"(NFC/NFD). Copie o nome exato da saída de ListarAbas (ou de um relatório anterior), nunca "+
					"redigite — em especial nomes com \"ç\"",
				fonte, a, candidata,
			)
		}
		return fmt.Errorf(
			"importacao: fonte %q: a planilha tem a aba %q, que não está na lista de abas esperadas desta "+
				"carga. Ou a aba é legítima e a lista precisa ser atualizada (exige recompilar, como o ano da "+
				"carga), ou a aba não deveria ser importada. O importador não decide isto sozinho.",
			fonte, a,
		)
	}

	for _, a := range todasEsperadas {
		if !encontradasSet[a] {
			return fmt.Errorf(
				"importacao: fonte %q: a aba esperada %q não foi encontrada na planilha — o nome pode ter "+
					"mudado, ou a aba foi removida/movida", fonte, a,
			)
		}
	}
	return nil
}

// abaMaisProximaPorNormalizacao devolve, entre `candidatas`, a que é igual a
// `aba` depois de normalização NFC mas DIFERENTE dela byte a byte — o
// sintoma exato de "Março" digitado com uma forma Unicode diferente da que
// o Sheets devolve (Architect.md §D5, R10). A comparação DE VERDADE (acima,
// em GuardaDeAbas) nunca normaliza; isto é só diagnóstico.
func abaMaisProximaPorNormalizacao(aba string, candidatas []string) (string, bool) {
	nfcAba := norm.NFC.String(aba)
	for _, candidata := range candidatas {
		if candidata != aba && norm.NFC.String(candidata) == nfcAba {
			return candidata, true
		}
	}
	return "", false
}

// especificacaoFonte é o que BuscarFontes precisa saber de cada uma das três
// fontes para buscá-la e validar suas abas.
type especificacaoFonte struct {
	nome      string
	link      string
	lidas     []string
	toleradas []string
	faixas    []googlesheets.Faixa

	// soPrimeiraAba, true só para "almoco" (AD-071, Architect.md §D15): a
	// fonte lê SÓ a primeira aba visível da planilha, sem guarda de nome — a
	// validação de conteúdo (A1/T4) acontece depois, em ParseAlmoco. Este
	// mesmo campo decide as duas coisas: qual listagem BuscarFonte chama
	// (ListarAbasVisiveis em vez de ListarAbas) e o que planejarBusca
	// devolve. Atendimento e Membros continuam em ListarAbas + GuardaDeAbas.
	soPrimeiraAba bool
}

// abasAtendimentoLidas/Toleradas e abasMembrosLidas são literais em código —
// a guarda só formaliza o que já era verdade em executar.go (Architect.md
// §D5): "AF 2026"/"Passe 2026" são as abas do ano corrente; "AF 2025"/
// "Passe 2025" existem na planilha viva (achado ao verificar, 2026-09-12) e
// são toleradas, não lidas.
var (
	abasAtendimentoLidas     = []string{"AF 2026", "Passe 2026"}
	abasAtendimentoToleradas = []string{"AF 2025", "Passe 2025"}
	abasMembrosLidas         = []string{abaMasterMemberList, abaPaymentHistory, abaFormResponses}
)

func especificacoesDasFontes(f Fontes) []especificacaoFonte {
	return []especificacaoFonte{
		{
			// Sem lidas/toleradas/faixas: soPrimeiraAba=true baixa só a
			// primeira aba visível (planejarBusca) — se ela é mesmo um
			// evento (A1/T4) é decidido por conteúdo, em
			// ParseAlmoco/validarAbaEventoAlmoco (AD-071, §D15), não aqui.
			nome: "almoco", link: f.Almoco,
			soPrimeiraAba: true,
		},
		{
			nome: "atendimento", link: f.Atendimento,
			lidas: abasAtendimentoLidas, toleradas: abasAtendimentoToleradas,
			faixas: []googlesheets.Faixa{{Aba: "AF 2026"}, {Aba: "Passe 2026"}},
		},
		{
			nome: "membros", link: f.Membros,
			lidas: abasMembrosLidas, toleradas: nil,
			// Form Responses 1: só o cabeçalho (linha 1) — colunasDaAba lê
			// só linhas[0], e buscar as linhas de dado trafegaria dado
			// pessoal que ninguém usa (Architect.md §D4).
			faixas: []googlesheets.Faixa{
				{Aba: abaMasterMemberList}, {Aba: abaPaymentHistory},
				{Aba: abaFormResponses, LinhasIniciais: 1},
			},
		},
	}
}

// planejarBusca decide quais abas baixar de uma fonte, dado o que a
// listagem de abas devolveu contra a planilha viva — isola a divergência do
// Almoço (AD-071, Architect.md §D15) num ponto testável sem rede. Com
// soPrimeiraAba (só "almoco"), `encontradas` é a saída de
// ListarAbasVisiveis e a busca é UMA Faixa, a primeira — as outras abas
// (eventos antigos, cópias de impressão) nem atravessam a rede. Sem
// soPrimeiraAba, comportamento de hoje: GuardaDeAbas contra
// `esp.lidas`/`esp.toleradas`, depois `esp.faixas` fixas — Atendimento e
// Membros não mudam.
func planejarBusca(esp especificacaoFonte, encontradas []string) ([]googlesheets.Faixa, error) {
	if esp.soPrimeiraAba {
		if len(encontradas) == 0 {
			return nil, fmt.Errorf(
				"importacao: %s: a planilha não tem nenhuma aba visível — o importador lê só a primeira aba visível do Almoço (AD-071) e ignora abas ocultas",
				esp.nome,
			)
		}
		return []googlesheets.Faixa{{Aba: encontradas[0]}}, nil
	}
	if err := GuardaDeAbas(esp.nome, encontradas, esp.lidas, esp.toleradas); err != nil {
		return nil, err
	}
	return esp.faixas, nil
}

// BuscarFonte executa os passos 1-5 de §D9 para A FONTE ESCOLHIDA (Architect.md
// §D1): lê fontes.json (só a chave dela é exigida), aplica a guarda de abas
// contra a planilha viva, baixa em bloco e devolve FonteLida pronta — TUDO
// isto ANTES de qualquer contato com o destino de escrita. As outras duas
// fontes NÃO recebem nenhuma requisição. caminhoCredencialLeitura só é usado
// para montar a mensagem de 403 (com o client_email a quem compartilhar a
// planilha).
func BuscarFonte(ctx context.Context, cliente *googlesheets.Cliente, caminhoFontes string, fonte Fonte, caminhoCredencialLeitura string) (FonteLida, error) {
	fontes, err := lerFontes(caminhoFontes, fonte)
	if err != nil {
		return FonteLida{}, err
	}

	var esp especificacaoFonte
	achou := false
	for _, e := range especificacoesDasFontes(fontes) {
		if e.nome == string(fonte) {
			esp = e
			achou = true
			break
		}
	}
	if !achou {
		// Nunca deveria acontecer: quem chama BuscarFonte já validou `fonte`
		// com FonteValida antes de chegar aqui (Barreira 0, cmd/importar).
		return FonteLida{}, fmt.Errorf("importacao: fonte %q desconhecida — bug de programação em quem chamou BuscarFonte", fonte)
	}

	planilhaID, err := googlesheets.ExtrairID(esp.link)
	if err != nil {
		return FonteLida{}, fmt.Errorf("importacao: fonte %q: %w", esp.nome, err)
	}

	listar := cliente.ListarAbas
	if esp.soPrimeiraAba {
		listar = cliente.ListarAbasVisiveis
	}
	encontradas, err := listar(ctx, planilhaID)
	if err != nil {
		return FonteLida{}, envolverErroDeFonte(esp.nome, caminhoCredencialLeitura, err)
	}
	faixas, err := planejarBusca(esp, encontradas)
	if err != nil {
		return FonteLida{}, err
	}

	snap, err := cliente.Baixar(ctx, planilhaID, faixas)
	if err != nil {
		return FonteLida{}, envolverErroDeFonte(esp.nome, caminhoCredencialLeitura, err)
	}

	// Com soPrimeiraAba, Abas é o que foi de fato baixado (a primeira aba
	// visível), não `encontradas`: Parsear nunca vê o nome das outras abas
	// (AD-071, §D15). Atendimento/Membros continuam com `encontradas`.
	abas := encontradas
	if esp.soPrimeiraAba {
		abas = make([]string, len(faixas))
		for i, f := range faixas {
			abas[i] = f.Aba
		}
	}

	return FonteLida{
		Planilha:   snap,
		PlanilhaID: planilhaID,
		Hash:       snap.Hash(),
		LidoEm:     snap.LidoEm(),
		Abas:       abas,
	}, nil
}

// envolverErroDeFonte decora um erro de googlesheets com o NOME da fonte —
// e, na classe Permissão, com o client_email da credencial de leitura, que
// é com quem a planilha precisa ser compartilhada (Architect.md §D10). O
// erro original de googlesheets (já um *googlesheets.ErroAPI de conjunto
// fechado, nunca o *googleapi.Error cru) é preservado via %w.
func envolverErroDeFonte(fonte, caminhoCredencialLeitura string, err error) error {
	if err == nil {
		return nil
	}
	var erroAPI *googlesheets.ErroAPI
	if errors.As(err, &erroAPI) && erroAPI.Classe == googlesheets.ClassePermissao && caminhoCredencialLeitura != "" {
		if email, errEmail := googlesheets.EmailDaCredencial(caminhoCredencialLeitura); errEmail == nil {
			return fmt.Errorf(
				"importacao: fonte %q: a credencial autenticou, mas não tem acesso a esta planilha (HTTP 403). "+
					"Compartilhe a planilha, como leitor, com %s. Isto é diferente de falha de autenticação.",
				fonte, email,
			)
		}
	}
	return fmt.Errorf("importacao: fonte %q: %w", fonte, err)
}
