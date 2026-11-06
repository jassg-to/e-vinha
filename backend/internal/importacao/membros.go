package importacao

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

const (
	abaMasterMemberList = "Master member list"
	abaPaymentHistory   = "Payment  History" // dois espaços — literal na planilha (Analyst.md §Esquema)
	abaFormResponses    = "Form Responses 1"

	linhaCabecalhoMembros    = 1
	linhaPrimeiroDadoMembros = 2
)

var cabecalhoMasterMemberList = []string{
	"ID Membro", "Nome completo", "Email", "Telefone", "Endereço Completo",
	"Data membro desde", "Status atual", "Data do último pagamento",
}

var cabecalhoPaymentHistory = []string{
	"ID_Transação", "Nome do membro", "E-mail do membro", "Data do pagamento", "Ano Referência",
}

// colunasIgnoradasMasterMemberList são colunas lidas mas sem destino no
// modelo (Analyst.md R11): ID Membro (sem uso — Pessoa tem id próprio),
// Endereço Completo (0% preenchida nesta aba; endereco de Membro vem só de
// Form Responses, fora de escopo), Status atual (o modelo DERIVA emDia, não
// armazena status — Pending não tem representação) e Data do último
// pagamento (redundante com Payment History, que tem Ano Referência + Data
// do pagamento explícitos).
var colunasIgnoradasMasterMemberList = []string{"ID Membro", "Endereço Completo", "Status atual", "Data do último pagamento"}

// "Nome do membro" NÃO está aqui: deixou de ser "sem destino no modelo" a
// partir da AD-057 — alimenta MembroCru.Nome no caminho de criação de membro
// rascunho (linha de Payment History sem match na Master member list).
var colunasIgnoradasPaymentHistory = []string{"ID_Transação"}

// parseAno converte um valor cru de célula (Analyst.md R6: só o ano importa,
// para "Data membro desde" e "Ano Referência") para inteiro. Tolera "2019.0"
// — RawCellValue devolve o float cru de uma célula numérica, não o texto
// exibido, e o Excel produz esse sufixo mesmo sem casa decimal visível
// (achado real, membros.xlsx linha 2, 2026-09-06). Uma parte fracionária
// diferente de zero é recusada — não é o caso previsto, e arredondar seria
// pior que falhar alto.
func parseAno(cru string) (int, error) {
	cru = strings.TrimSpace(cru)
	if n, err := strconv.Atoi(cru); err == nil {
		return n, nil
	}
	f, err := strconv.ParseFloat(cru, 64)
	if err != nil || f != float64(int64(f)) {
		return 0, fmt.Errorf("valor %q não é um ano válido", cru)
	}
	return int(f), nil
}

// RenovacaoCrua é uma linha de "Payment  History" já casada com um membro
// (pelo e-mail).
type RenovacaoCrua struct {
	Coord Coordenada
	Ano   int
	Data  string // ISO
}

// heuristicaDataAmbigua corrige dia/mês trocados no momento de digitação —
// achado real em membros.xlsx "Payment  History" (2026-09-06): o SERIAL do
// Excel já carrega a data errada (não é ambiguidade de texto — a célula é
// numérica). Quem digitou viu "11/02/2026" pensando em dd/mm; o Excel, no
// locale mm/dd, gravou novembro. Decisão da dona (AD-054): trocar
// automaticamente em vez de recusar linha a linha, mas só quando é SEGURO —
// nunca mexe numa data que já seria aceita como está:
//   - só dispara se `dataISO` for depois de `hoje` (o único sintoma
//     observável sem abrir a planilha: é isso que a guarda de "data futura"
//     do membros.Service recusaria);
//   - só troca se o dia for <=12 (senão o mês trocado não caberia no lugar
//     do dia — não há o que trocar, e não adivinha além disso);
//   - se a data trocada AINDA for futura, desiste e devolve a original —
//     mais uma tentativa de adivinhação não é a correção, é forçar a barra.
func heuristicaDataAmbigua(dataISO, hoje string) (corrigida string, trocou bool) {
	if dataISO <= hoje {
		return dataISO, false
	}
	t, err := time.Parse(isoDateLayout, dataISO)
	if err != nil {
		return dataISO, false
	}
	dia, mes := t.Day(), int(t.Month())
	if dia > 12 {
		return dataISO, false
	}
	trocada := fmt.Sprintf("%04d-%02d-%02d", t.Year(), dia, mes)
	if trocada > hoje {
		return dataISO, false
	}
	return trocada, true
}

func hojeToronto() string {
	loc, err := time.LoadLocation("America/Toronto")
	if err != nil {
		return "" // nunca vazio na prática; string vazia nunca é > dataISO real, então a troca simplesmente não dispara
	}
	return time.Now().In(loc).Format(isoDateLayout)
}

// MembroCru é uma linha de "Master member list", ainda não escrita.
type MembroCru struct {
	Coord        Coordenada
	Email        string // chave de junção EM MEMÓRIA — NUNCA persistida (Analyst.md R2)
	Nome         string
	Telefone     string
	DataRegistro string // ISO YYYY-01-01 — só o ano é significativo (R6)
	Renovacoes   []RenovacaoCrua
}

// MembrosParseados é o resultado do parse de membros.xlsx inteiro.
type MembrosParseados struct {
	Membros          []MembroCru
	Ocorrencias      []Ocorrencia
	ColunasIgnoradas []string // nomes de coluna, de TODAS as abas, inclusive Form Responses 1 inteira
	Avisos           []string // ex.: heuristicaDataAmbigua aplicada — coordenada, nunca a data em si
}

// ParseMembros lê as três abas de membros.xlsx. `Master member list` e
// `Payment  History` são casadas pelo e-mail EM MEMÓRIA (nunca persistido);
// `Form Responses 1` é ignorada inteira e reportada por nome de coluna
// (Analyst.md §Esquema descoberto, R2/R11).
func ParseMembros(p Planilha, arquivo string) (MembrosParseados, error) {
	colMaster, err := ResolverColunas(p, arquivo, abaMasterMemberList, linhaCabecalhoMembros, cabecalhoMasterMemberList)
	if err != nil {
		return MembrosParseados{}, err
	}
	colPagamento, err := ResolverColunas(p, arquivo, abaPaymentHistory, linhaCabecalhoMembros, cabecalhoPaymentHistory)
	if err != nil {
		return MembrosParseados{}, err
	}

	resultado := MembrosParseados{}
	resultado.ColunasIgnoradas = append(resultado.ColunasIgnoradas, colunasIgnoradasMasterMemberList...)
	resultado.ColunasIgnoradas = append(resultado.ColunasIgnoradas, colunasIgnoradasPaymentHistory...)

	hoje := hojeToronto()
	porEmail := make(map[string]*MembroCru)

	linhasMaster, err := p.Linhas(abaMasterMemberList)
	if err != nil {
		return MembrosParseados{}, fmt.Errorf("importacao: %s/%q: %w", arquivo, abaMasterMemberList, err)
	}
	for linha := linhaPrimeiroDadoMembros; linha <= len(linhasMaster); linha++ {
		eixo := func(col string) string { return fmt.Sprintf("%s%d", col, linha) }
		coord := Coordenada{Arquivo: arquivo, Aba: abaMasterMemberList, Linha: linha}

		email, err := celulaCrua(p, abaMasterMemberList, eixo(colMaster["Email"]))
		if err != nil {
			return MembrosParseados{}, err
		}
		email = strings.ToLower(strings.TrimSpace(email))
		if email == "" {
			// Sem e-mail não há chave de junção. Linha com nome é recusa
			// VISÍVEL (decisão da dona, 2026-09-23: ninguém sai da carga sem
			// aparecer no relatório); linha sem nome é cauda vazia da grade.
			nome, err := celulaCrua(p, abaMasterMemberList, eixo(colMaster["Nome completo"]))
			if err != nil {
				return MembrosParseados{}, err
			}
			if strings.TrimSpace(nome) != "" {
				c := coord
				c.Coluna = colMaster["Email"]
				resultado.Ocorrencias = append(resultado.Ocorrencias, Ocorrencia{Coord: c, Motivo: MotivoMembroSemEmail})
			}
			continue
		}

		if _, existe := porEmail[email]; existe {
			resultado.Ocorrencias = append(resultado.Ocorrencias, Ocorrencia{
				Coord: coord, Motivo: MotivoSegundaLinhaMesmoMembro, BR: "BR-MBR-001",
			})
			continue
		}

		nome, err := celulaCrua(p, abaMasterMemberList, eixo(colMaster["Nome completo"]))
		if err != nil {
			return MembrosParseados{}, err
		}
		telefone, err := celulaCrua(p, abaMasterMemberList, eixo(colMaster["Telefone"]))
		if err != nil {
			return MembrosParseados{}, err
		}
		anoCru, err := celulaCrua(p, abaMasterMemberList, eixo(colMaster["Data membro desde"]))
		if err != nil {
			return MembrosParseados{}, err
		}
		if strings.TrimSpace(anoCru) == "" {
			// Decisão da dona (2026-09-23): as linhas sem ano de entrada na
			// planilha da tesouraria são inativos sem histórico de pagamento,
			// que não interessam à carga. Recusa por linha, não aborto.
			c := coord
			c.Coluna = colMaster["Data membro desde"]
			resultado.Ocorrencias = append(resultado.Ocorrencias, Ocorrencia{Coord: c, Motivo: MotivoMembroSemAnoEntrada})
			continue
		}
		ano, err := parseAno(anoCru)
		if err != nil {
			return MembrosParseados{}, fmt.Errorf(
				"importacao: %s/%q linha %d coluna %s (Data membro desde): ano não é válido",
				arquivo, abaMasterMemberList, linha, colMaster["Data membro desde"],
			)
		}

		m := &MembroCru{
			Coord:        coord,
			Email:        email,
			Nome:         strings.TrimSpace(nome),
			Telefone:     strings.TrimSpace(telefone),
			DataRegistro: fmt.Sprintf("%04d-01-01", ano),
		}
		porEmail[email] = m
		resultado.Membros = append(resultado.Membros, *m)
	}

	// índice para atualizar Renovacoes por email sem re-varrer resultado.Membros.
	indicePorEmail := make(map[string]int, len(resultado.Membros))
	for i, m := range resultado.Membros {
		indicePorEmail[m.Email] = i
	}

	linhasPagamento, err := p.Linhas(abaPaymentHistory)
	if err != nil {
		return MembrosParseados{}, fmt.Errorf("importacao: %s/%q: %w", arquivo, abaPaymentHistory, err)
	}
	for linha := linhaPrimeiroDadoMembros; linha <= len(linhasPagamento); linha++ {
		eixo := func(col string) string { return fmt.Sprintf("%s%d", col, linha) }
		coord := Coordenada{Arquivo: arquivo, Aba: abaPaymentHistory, Linha: linha}

		email, err := celulaCrua(p, abaPaymentHistory, eixo(colPagamento["E-mail do membro"]))
		if err != nil {
			return MembrosParseados{}, err
		}
		email = strings.ToLower(strings.TrimSpace(email))
		if email == "" {
			continue
		}

		anoCru, err := celulaCrua(p, abaPaymentHistory, eixo(colPagamento["Ano Referência"]))
		if err != nil {
			return MembrosParseados{}, err
		}
		ano, err := parseAno(anoCru)
		if err != nil {
			return MembrosParseados{}, fmt.Errorf(
				"importacao: %s/%q linha %d coluna %s (Ano Referência): ano não é válido",
				arquivo, abaPaymentHistory, linha, colPagamento["Ano Referência"],
			)
		}

		idx, existe := indicePorEmail[email]
		if !existe {
			// Membro rascunho (AD-057): a dona confirmou, olhando as duas
			// linhas reais que sobraram sem match, que são membros novos de
			// verdade — não erro de dado. Em vez de recusar, esta linha
			// FUNDA o membro: Nome/Email vêm dela mesma, DataRegistro é o
			// ano desta própria "Ano Referência" (YYYY-01-01, mesmo padrão
			// do resto do arquivo), Telefone fica "" (Payment History não
			// tem telefone) e nenhum papel é atribuído (o importador nunca
			// concede papel — comportamento natural de Pessoa nova, nada a
			// fazer aqui). A linha fundadora é CONSUMIDA pela criação — não
			// vira também uma RenovacaoCrua do mesmo ano (contaria o
			// pagamento fundador duas vezes), daí o `continue` abaixo em vez
			// de cair no resto do loop.
			nomeCru, err := celulaCrua(p, abaPaymentHistory, eixo(colPagamento["Nome do membro"]))
			if err != nil {
				return MembrosParseados{}, err
			}
			novo := MembroCru{
				Coord:        coord,
				Email:        email,
				Nome:         strings.TrimSpace(nomeCru),
				Telefone:     "",
				DataRegistro: fmt.Sprintf("%04d-01-01", ano),
			}
			resultado.Membros = append(resultado.Membros, novo)
			idx = len(resultado.Membros) - 1
			// Atualiza o índice IMEDIATAMENTE (não só ao final do loop): se
			// uma SEGUNDA linha desta mesma carga tiver o mesmo e-mail ainda
			// não visto, ela precisa encontrar este membro recém-criado e
			// seguir o caminho normal de renovação (ou BR-MBR-004, se cair
			// no mesmo ano do registro) — nunca criar um segundo rascunho
			// para o mesmo e-mail.
			indicePorEmail[email] = idx
			resultado.Avisos = append(resultado.Avisos, fmt.Sprintf(
				"%s/%q linha %d: sem correspondência na Master member list — membro criado a partir desta linha de Payment History, telefone vazio, cadastro incompleto (AD-057)",
				arquivo, abaPaymentHistory, linha,
			))
			continue
		}

		anoRegistro := resultado.Membros[idx].DataRegistro[:4]
		if fmt.Sprintf("%d", ano) == anoRegistro {
			resultado.Ocorrencias = append(resultado.Ocorrencias, Ocorrencia{
				Coord: coord, Motivo: MotivoRenovacaoAnoRegistro, BR: "BR-MBR-004",
			})
			continue
		}

		dataCru, err := celulaCrua(p, abaPaymentHistory, eixo(colPagamento["Data do pagamento"]))
		if err != nil {
			return MembrosParseados{}, err
		}
		data, err := normalizarData(dataCru)
		if err != nil {
			return MembrosParseados{}, fmt.Errorf(
				"importacao: %s/%q linha %d coluna %s (Data do pagamento): %w",
				arquivo, abaPaymentHistory, linha, colPagamento["Data do pagamento"], err,
			)
		}
		if corrigida, trocou := heuristicaDataAmbigua(data, hoje); trocou {
			resultado.Avisos = append(resultado.Avisos, fmt.Sprintf(
				"%s/%q linha %d coluna %s: dia/mês trocados automaticamente — data original seria futura (heurística de data ambígua, AD-054)",
				arquivo, abaPaymentHistory, linha, colPagamento["Data do pagamento"],
			))
			data = corrigida
		}

		resultado.Membros[idx].Renovacoes = append(resultado.Membros[idx].Renovacoes, RenovacaoCrua{
			Coord: coord, Ano: ano, Data: data,
		})
	}

	colunasForm, err := colunasDaAba(p, abaFormResponses)
	if err != nil {
		return MembrosParseados{}, err
	}
	resultado.ColunasIgnoradas = append(resultado.ColunasIgnoradas, colunasForm...)

	return resultado, nil
}

// colunasDaAba lê só a linha de cabeçalho de uma aba — usado para reportar
// "Form Responses 1" por NOME de coluna, sem tocar nenhuma linha de dado
// (cabeçalho é contrato, não dado pessoal — Analyst.md R11).
func colunasDaAba(p Planilha, aba string) ([]string, error) {
	linhas, err := p.Linhas(aba)
	if err != nil {
		return nil, fmt.Errorf("importacao: %q: %w", aba, err)
	}
	if len(linhas) == 0 {
		return nil, nil
	}
	var colunas []string
	for _, v := range linhas[0] {
		if strings.TrimSpace(v) != "" {
			colunas = append(colunas, strings.TrimSpace(v))
		}
	}
	return colunas, nil
}
