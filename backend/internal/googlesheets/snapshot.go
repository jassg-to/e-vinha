package googlesheets

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"hash"
	"time"
)

// Snapshot é a planilha em memória, no instante em que foi lida (Architect.md
// §D2). Imutável depois de construído; toda leitura (Celula/Linhas) é lookup
// local, sem rede — é o que permite servir a interface célula-a-célula que
// os parsers de internal/importacao esperam sem nunca fazer uma requisição
// HTTP por célula (§D4).
type Snapshot struct {
	// abas preserva a ORDEM EM QUE FORAM PEDIDAS — a ordem das Faixas
	// passadas a Baixar, ou a ordem do slice passado a DeMatriz. NUNCA a
	// ordem alfabética, nunca a de iteração de um mapa: Hash() depende disso
	// (§D8) e itera este slice, nunca `celulas` diretamente.
	abas    []string
	celulas map[string][][]string
	lidoEm  time.Time
}

// DeMatriz constrói um Snapshot a partir de uma matriz literal — o
// construtor que os testes usam para montar fixture à mão, sem rede e sem
// arquivo (Analyst.md §Privacidade: fixture nunca derivada do dado real). A
// ordem de `abas` é preservada tal como recebida (ver Abas/Hash).
func DeMatriz(abas []string, celulas map[string][][]string) *Snapshot {
	abasCopia := append([]string(nil), abas...)
	return &Snapshot{abas: abasCopia, celulas: celulas, lidoEm: time.Now().UTC()}
}

func (s *Snapshot) contemAba(aba string) bool {
	for _, a := range s.abas {
		if a == aba {
			return true
		}
	}
	return false
}

// Celula devolve o valor CRU de uma célula por eixo A1 ("B14") — já
// convertido pela tabela de §D3 no momento da construção do Snapshot (via
// Baixar ou DeMatriz). Célula vazia ou fora da área preenchida devolve ""
// sem erro; aba inexistente é erro nomeando a aba (contrato do §D2, promessa
// 1 e 2 — afirmado por teste G5).
func (s *Snapshot) Celula(aba, eixo string) (string, error) {
	if !s.contemAba(aba) {
		return "", fmt.Errorf("googlesheets: aba %q não encontrada no snapshot", aba)
	}
	linha, coluna, err := indiceDeEixo(eixo)
	if err != nil {
		return "", err
	}
	linhas := s.celulas[aba]
	if linha < 0 || linha >= len(linhas) {
		return "", nil
	}
	colunas := linhas[linha]
	if coluna < 0 || coluna >= len(colunas) {
		return "", nil
	}
	return colunas[coluna], nil
}

// Linhas devolve as linhas da aba, sem as linhas e colunas vazias de cauda —
// exatamente o que a Sheets API já entrega (ValueRange.Values: "empty
// trailing rows and columns will not be included"). NÃO preenche linhas até
// um comprimento comum: a matriz do Passe depende de comprimentos raggados
// (§D2, promessa 3 — afirmado por teste G6).
func (s *Snapshot) Linhas(aba string) ([][]string, error) {
	if !s.contemAba(aba) {
		return nil, fmt.Errorf("googlesheets: aba %q não encontrada no snapshot", aba)
	}
	return s.celulas[aba], nil
}

// Abas devolve os nomes das abas do snapshot NA ORDEM EM QUE FORAM PEDIDAS —
// nunca a ordem alfabética, nunca a de um mapa. Não faz parte de
// importacao.Planilha (Architect.md §D1, R1-W2): é superfície genérica deste
// pacote, usada por Hash().
func (s *Snapshot) Abas() []string {
	return append([]string(nil), s.abas...)
}

// LidoEm devolve o instante em que este snapshot foi buscado (UTC). Registro
// de proveniência — NÃO entra no Hash (§D8, proibição 3).
func (s *Snapshot) LidoEm() time.Time {
	return s.lidoEm
}

// Hash é o sha256 canônico do CONTEÚDO LIDO — a âncora que substitui o
// sha256 de bytes de arquivo (Architect.md §D8, AD-058). Contrato, com três
// proibições que cada uma é um bug silencioso ou catastrófico se violada:
//
//  1. NUNCA iterar um map[string][][]string diretamente — ordem de mapa em
//     Go é aleatorizada por execução; o hash mudaria a cada rodada e a
//     Barreira 3 recusaria TODA execução real.
//  2. NUNCA ordenar (sort.Strings) as abas — esconderia a proibição 1 em vez
//     de resolvê-la, e desacoplaria o hash da ordem realmente lida.
//  3. LidoEm NÃO entra no digest.
//
// Por isso Hash itera s.abas (a ordem em que as Faixas foram pedidas),
// nunca `s.celulas` diretamente. Todo campo é prefixado por comprimento
// (uint32 big-endian) — sem isso, ["ab","c"] e ["a","bc"] colidiriam no
// mesmo fluxo de bytes (teste G8).
func (s *Snapshot) Hash() string {
	h := sha256.New()
	for _, aba := range s.abas {
		escreverComPrefixo(h, []byte(aba))
		linhas := s.celulas[aba]
		escreverUint32(h, uint32(len(linhas)))
		for _, linha := range linhas {
			escreverUint32(h, uint32(len(linha)))
			for _, valor := range linha {
				escreverComPrefixo(h, []byte(valor))
			}
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}

func escreverUint32(h hash.Hash, n uint32) {
	var buf [4]byte
	binary.BigEndian.PutUint32(buf[:], n)
	h.Write(buf[:])
}

func escreverComPrefixo(h hash.Hash, b []byte) {
	escreverUint32(h, uint32(len(b)))
	h.Write(b)
}
