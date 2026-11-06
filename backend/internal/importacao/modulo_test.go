package importacao

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

// pacotesDominio são os três pacotes cujas constantes de coleção o
// inventário de modulo.go precisa cobrir por completo (Architect.md §D2,
// harden R1-W6).
var pacotesDominio = []string{"almoco", "atendimento", "membros"}

// diretorioDoPacote resolve o caminho absoluto de internal/<nome> a partir
// deste arquivo de teste — internal/importacao é irmã de
// internal/{almoco,atendimento,membros}.
func diretorioDoPacote(nome string) string {
	_, aqui, _, _ := runtime.Caller(0)
	internalDir := filepath.Dir(filepath.Dir(aqui)) // .../backend/internal
	return filepath.Join(internalDir, nome)
}

// literaisDeColecaoDoPacote varre os .go NÃO-_test de um diretório de
// pacote e devolve:
//   - constantes: identificador → valor, para toda const de valor literal
//     string cujo nome contém "collection" (sem diferenciar caixa) ou
//     termina em "Sub" — exportada ou não (Architect.md §D2, harden R1-W6);
//   - literaisEmCollection: todo literal string passado diretamente a
//     .Collection( ou .CollectionGroup(.
//
// Go não enumera constantes em tempo de execução — é por isso que a prova
// tem de ler o CÓDIGO-FONTE (go/parser + go/ast), não uma lista escrita à
// mão (que repetiria o inventário em vez de conferi-lo).
func literaisDeColecaoDoPacote(t *testing.T, dir string) (constantes map[string]string, literaisEmCollection []string) {
	t.Helper()
	constantes = map[string]string{}

	entradas, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("lendo %s: %v", dir, err)
	}
	fset := token.NewFileSet()
	for _, entrada := range entradas {
		nome := entrada.Name()
		if entrada.IsDir() || !strings.HasSuffix(nome, ".go") || strings.HasSuffix(nome, "_test.go") {
			continue
		}
		caminho := filepath.Join(dir, nome)
		arquivo, err := parser.ParseFile(fset, caminho, nil, 0)
		if err != nil {
			t.Fatalf("parseando %s: %v", caminho, err)
		}

		ast.Inspect(arquivo, func(n ast.Node) bool {
			switch node := n.(type) {
			case *ast.GenDecl:
				if node.Tok != token.CONST {
					return true
				}
				for _, spec := range node.Specs {
					vs, ok := spec.(*ast.ValueSpec)
					if !ok {
						continue
					}
					for i, nomeIdent := range vs.Names {
						if i >= len(vs.Values) {
							continue // valor herdado (bloco iota-like) — nenhuma const de coleção do repo usa essa forma
						}
						lit, ok := vs.Values[i].(*ast.BasicLit)
						if !ok || lit.Kind != token.STRING {
							continue
						}
						idNome := nomeIdent.Name
						lower := strings.ToLower(idNome)
						if !strings.Contains(lower, "collection") && !strings.HasSuffix(idNome, "Sub") {
							continue
						}
						valor, err := strconv.Unquote(lit.Value)
						if err != nil {
							continue
						}
						constantes[idNome] = valor
					}
				}
			case *ast.CallExpr:
				sel, ok := node.Fun.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				if sel.Sel.Name != "Collection" && sel.Sel.Name != "CollectionGroup" {
					return true
				}
				if len(node.Args) != 1 {
					return true
				}
				lit, ok := node.Args[0].(*ast.BasicLit)
				if !ok || lit.Kind != token.STRING {
					return true // identificador (a forma normal: .Collection(collection)), não literal — nada a checar
				}
				valor, err := strconv.Unquote(lit.Value)
				if err == nil {
					literaisEmCollection = append(literaisEmCollection, valor)
				}
			}
			return true
		})
	}
	return constantes, literaisEmCollection
}

// TestModulos_InventarioCobreTodaColecaoDeDominio é a prova de R3/harden
// R1-W6 (Architect.md §D2): o inventário de modulo.go não pode ficar
// desatualizado em silêncio quando alguém acrescenta uma coleção a um dos
// três pacotes de domínio.
func TestModulos_InventarioCobreTodaColecaoDeDominio(t *testing.T) {
	nomesForaDoInventario := map[string]bool{
		pessoas.Collection:           true,
		"users":                      true,
		"audit":                      true,
		collectionImportacoes:        true,
		CollectionImportacaoControle: true,
	}

	todasNoInventario := map[string]bool{}
	for _, descs := range DescritoresPorFonte {
		for _, d := range descs {
			todasNoInventario[d.Colecao] = true
		}
	}

	for _, pacote := range pacotesDominio {
		dir := diretorioDoPacote(pacote)
		constantes, literais := literaisDeColecaoDoPacote(t, dir)

		for nomeConst, valor := range constantes {
			if !todasNoInventario[valor] {
				t.Errorf("pacote %s: constante %s = %q não está no inventário de modulo.go (DescritoresPorFonte)", pacote, nomeConst, valor)
			}
		}
		for _, valor := range literais {
			if !todasNoInventario[valor] && !nomesForaDoInventario[valor] {
				t.Errorf("pacote %s: literal %q passado a .Collection(/.CollectionGroup( fora do inventário e fora do conjunto nunca-apagado", pacote, valor)
			}
		}
	}

	// Nenhum descritor aponta para pessoas/users/audit/importacoes/
	// importacaoControle — essas nunca podem ser apagadas por um reset.
	for fonte, descs := range DescritoresPorFonte {
		for _, d := range descs {
			if nomesForaDoInventario[d.Colecao] {
				t.Errorf("fonte %s: descritor aponta para %q, que nunca pode ser apagado por reset", fonte, d.Colecao)
			}
			if d.EntityType == "" {
				t.Errorf("fonte %s: descritor de %q sem EntityType", fonte, d.Colecao)
			}
		}
	}

	// Nomes de subcoleção (reservas, produtos) não aparecem como coleção de
	// TOPO em nenhum descritor — garante que o collection group do reset
	// (Architect.md §D3) só pega eventos/{id}/…, nunca um documento de topo
	// homônimo. (A parte "nem sob outro pai" é o achado já verificado no
	// harden Round 2: não há outra subcoleção com esses nomes fora de
	// eventos/{id}/{reservas,produtos} no código atual — risco residual
	// nomeado em Architect.md §Riscos R3.)
	nomesSubcolecao := map[string]bool{}
	for _, descs := range DescritoresPorFonte {
		for _, d := range descs {
			if d.CollectionGroup {
				nomesSubcolecao[d.Colecao] = true
			}
		}
	}
	for fonte, descs := range DescritoresPorFonte {
		for _, d := range descs {
			if !d.CollectionGroup && nomesSubcolecao[d.Colecao] {
				t.Errorf("fonte %s: %q é subcoleção (collection group) em outro descritor e também aparece como coleção de topo", fonte, d.Colecao)
			}
		}
	}
}

// TestFonteValida_ConjuntoFechado prova o conjunto fechado de --fonte
// (Architect.md §D1).
func TestFonteValida_ConjuntoFechado(t *testing.T) {
	casos := []struct {
		in    string
		valid bool
	}{
		{"almoco", true},
		{"atendimento", true},
		{"membros", true},
		{"", false},
		{"almoço", false}, // sem acento — comparação literal, nunca fold
		{"ALMOCO", false},
		{"tudo", false},
	}
	for _, c := range casos {
		_, ok := FonteValida(c.in)
		if ok != c.valid {
			t.Errorf("FonteValida(%q) ok=%v, esperava %v", c.in, ok, c.valid)
		}
	}
}

// TestColecoesDeTopoConhecidas_UniaoDosDescritoresMaisPlataforma prova que a
// Barreira 5b (Architect.md §D10) conhece toda coleção de topo dos três
// descritores + as de plataforma, e NENHUMA subcoleção (CollectionGroup).
func TestColecoesDeTopoConhecidas_UniaoDosDescritoresMaisPlataforma(t *testing.T) {
	conhecidas := colecoesDeTopoConhecidas()

	for _, base := range []string{pessoas.Collection, "users", "audit", collectionImportacoes, CollectionImportacaoControle} {
		if !conhecidas[base] {
			t.Errorf("colecoesDeTopoConhecidas() não contém %q (coleção de plataforma)", base)
		}
	}
	for fonte, descs := range DescritoresPorFonte {
		for _, d := range descs {
			if d.CollectionGroup {
				if conhecidas[d.Colecao] {
					t.Errorf("fonte %s: %q é subcoleção e não deveria aparecer em colecoesDeTopoConhecidas()", fonte, d.Colecao)
				}
				continue
			}
			if !conhecidas[d.Colecao] {
				t.Errorf("fonte %s: coleção de topo %q ausente de colecoesDeTopoConhecidas()", fonte, d.Colecao)
			}
		}
	}
}
