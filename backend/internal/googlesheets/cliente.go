package googlesheets

import (
	"context"
	"fmt"
	"strings"
	"time"

	"google.golang.org/api/option"
	"google.golang.org/api/sheets/v4"
)

// Cliente é a conexão autenticada com a Sheets API. Read-only por
// construção: o único escopo pedido é SpreadsheetsReadonlyScope — sem isto,
// sheets.NewService minta um token com escopo de ESCRITA por default
// (Architect.md §D7, verificado na fonte do módulo pinado).
type Cliente struct {
	svc *sheets.Service
}

// NovoCliente abre a conexão com a credencial de service account apontada
// por caminhoCredencial. Sem fallback para Application Default Credentials —
// mesmo idioma da Barreira 2 (carga/producao.go): "eu estava logada no
// gcloud" não deve ser suficiente para ler dado pessoal.
func NovoCliente(ctx context.Context, caminhoCredencial string) (*Cliente, error) {
	svc, err := sheets.NewService(ctx,
		option.WithCredentialsFile(caminhoCredencial),
		option.WithScopes(sheets.SpreadsheetsReadonlyScope), // OBRIGATÓRIO — ver §D7
	)
	if err != nil {
		return nil, fmt.Errorf("googlesheets: abrindo cliente da Sheets API: %w", err)
	}
	return &Cliente{svc: svc}, nil
}

// ListarAbas devolve os nomes de TODAS as abas da planilha, na ordem em que
// existem nela. Uma requisição (spreadsheets.get com fields restrito a
// sheets.properties.title — nenhum valor de célula trafega).
func (c *Cliente) ListarAbas(ctx context.Context, planilhaID string) ([]string, error) {
	resp, err := c.svc.Spreadsheets.Get(planilhaID).
		Fields("sheets.properties.title").
		Context(ctx).
		Do()
	if err != nil {
		return nil, fmt.Errorf("googlesheets: listando abas: %w", ClassificarErro(err))
	}
	abas := make([]string, 0, len(resp.Sheets))
	for _, sh := range resp.Sheets {
		if sh.Properties != nil {
			abas = append(abas, sh.Properties.Title)
		}
	}
	return abas, nil
}

// ListarAbasVisiveis devolve os nomes das abas NÃO ocultas, na ordem em que
// existem na planilha. Uma requisição (spreadsheets.get com fields restrito a
// sheets.properties(title,hidden) — nenhum valor de célula trafega). A API só
// manda `hidden` quando é true (omitempty), então ausente = visível.
//
// Método à parte, não parâmetro de ListarAbas: quem usa GuardaDeAbas precisa
// ver TODAS as abas, inclusive as ocultas — ocultar uma aba lá não pode
// fazê-la sumir da guarda (Architect.md §D15, AD-071).
func (c *Cliente) ListarAbasVisiveis(ctx context.Context, planilhaID string) ([]string, error) {
	resp, err := c.svc.Spreadsheets.Get(planilhaID).
		Fields("sheets.properties(title,hidden)").
		Context(ctx).
		Do()
	if err != nil {
		return nil, fmt.Errorf("googlesheets: listando abas visíveis: %w", ClassificarErro(err))
	}
	abas := make([]string, 0, len(resp.Sheets))
	for _, sh := range resp.Sheets {
		if sh.Properties != nil && !sh.Properties.Hidden {
			abas = append(abas, sh.Properties.Title)
		}
	}
	return abas, nil
}

// Faixa é uma aba a buscar. LinhasIniciais > 0 limita a busca às N primeiras
// linhas da aba — para quando só o cabeçalho interessa (o caso de "Form
// Responses 1", §D4). Zero = aba inteira.
type Faixa struct {
	Aba            string
	LinhasIniciais int
}

// citarFaixa monta a notação A1 de uma Faixa, citando o nome da aba entre
// aspas simples SEMPRE (válido tanto para nomes simples quanto para nomes
// com espaço — "Master member list", "Payment  History" com dois espaços,
// "AF 2026") e dobrando aspa simples interna ao nome, se houver
// (Architect.md §D4). Citar errado devolve HTTP 400 "Unable to parse range".
func citarFaixa(f Faixa) string {
	nome := "'" + strings.ReplaceAll(f.Aba, "'", "''") + "'"
	if f.LinhasIniciais > 0 {
		return fmt.Sprintf("%s!1:%d", nome, f.LinhasIniciais)
	}
	return nome
}

// Baixar busca as faixas pedidas de uma vez (spreadsheets.values.batchGet) e
// devolve o snapshot em memória. UMA requisição, qualquer que seja o número
// de faixas (§D4). Pede UNFORMATTED_VALUE (nunca o default FORMATTED_VALUE,
// que aplicaria o formato de exibição dependente do locale da planilha) e
// SERIAL_NUMBER para data — a mesma disciplina que RawCellValue garantia com
// excelize (§D3).
func (c *Cliente) Baixar(ctx context.Context, planilhaID string, faixas []Faixa) (*Snapshot, error) {
	ranges := make([]string, len(faixas))
	abas := make([]string, len(faixas))
	for i, f := range faixas {
		ranges[i] = citarFaixa(f)
		abas[i] = f.Aba
	}

	resp, err := c.svc.Spreadsheets.Values.BatchGet(planilhaID).
		Ranges(ranges...).
		ValueRenderOption("UNFORMATTED_VALUE").
		DateTimeRenderOption("SERIAL_NUMBER").
		MajorDimension("ROWS").
		Context(ctx).
		Do()
	if err != nil {
		return nil, fmt.Errorf("googlesheets: baixando planilha: %w", ClassificarErro(err))
	}

	// A resposta vem na MESMA ordem das faixas pedidas (confirmado na fonte
	// do módulo pinado, sheets-gen.go:1564-1566: "The order of the
	// ValueRanges is the same as the order of the requested ranges") — o
	// casamento por índice abaixo é legítimo. Ainda assim, afirmar o
	// tamanho: uma suposição correta vira suposição CHECADA (Fase 3, Passo 5).
	if len(resp.ValueRanges) != len(faixas) {
		return nil, fmt.Errorf(
			"googlesheets: baixando planilha: esperava %d faixa(s) na resposta, veio %d",
			len(faixas), len(resp.ValueRanges),
		)
	}

	celulas := make(map[string][][]string, len(faixas))
	for i, vr := range resp.ValueRanges {
		linhas := make([][]string, len(vr.Values))
		for li, linhaAPI := range vr.Values {
			linha := make([]string, len(linhaAPI))
			for ci, v := range linhaAPI {
				s, err := celulaParaString(v)
				if err != nil {
					// Nomeia a COORDENADA (aba/linha/coluna), nunca o valor
					// (Architect.md §D3/§D8).
					return nil, fmt.Errorf(
						"googlesheets: %s linha %d coluna %d: %w", abas[i], li+1, ci+1, err,
					)
				}
				linha[ci] = s
			}
			linhas[li] = linha
		}
		celulas[abas[i]] = linhas
	}

	return &Snapshot{abas: abas, celulas: celulas, lidoEm: time.Now().UTC()}, nil
}
