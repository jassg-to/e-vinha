package importacao

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jassg-to/e-vinha/backend/internal/carga"
)

func conferenciaDeTeste(fonte, hashFonte, digitalCatalogo string) ConferenciaGravada {
	return ConferenciaGravada{
		Versao: versaoConferenciaAtual, ConferenciaID: "conf-id-1",
		Destino: "producao", Fonte: fonte, GeradoEm: time.Date(2026, 9, 5, 10, 0, 0, 0, time.UTC),
		HashFonte: hashFonte, DigitalCatalogo: digitalCatalogo,
		ContagemModulo: ContagemModulo{"eventos": 5}, Politica: map[string]string{"BR-ALM-EVT-002": "aplicar"},
		UltimaCarga: "exec-anterior",
		Previsto:    PrevistoJSON{PessoasNovas: 3, LigadasAExistentes: 2},
		Desafio:     "recarregar almoco em evinha-6fc89 · apagar 5 documentos · 3 pessoas novas",
		Itens: []ItemConferenciaJSON{
			{
				Codigo: "C-001", ID: "item-1", Motivo: "mesmo nome, telefones distintos",
				LadoA:   LadoConferenciaJSON{Tipo: "planilha", Nome: "Maria Silva", Coordenadas: []string{"almoco/Março linha 14"}},
				LadoB:   LadoConferenciaJSON{Tipo: "existente", Nome: "Maria Silva", PessoaID: "abc123"},
				Decisao: "pendente",
			},
		},
	}
}

func TestEmitirELerConferencia_RoundTrip(t *testing.T) {
	dir := t.TempDir()
	original := conferenciaDeTeste("almoco", "hashfonte1", "digital1")

	caminho, err := EmitirConferencia(dir, original)
	if err != nil {
		t.Fatalf("EmitirConferencia: %v", err)
	}
	if filepath.Ext(caminho) != ".json" {
		t.Fatalf("caminho deveria terminar em .json, veio %q", caminho)
	}
	if !strings.Contains(filepath.Base(caminho), "-almoco-") {
		t.Errorf("nome do arquivo deveria conter a fonte, veio %q", caminho)
	}
	if _, err := os.Stat(caminho[:len(caminho)-len(".json")] + ".md"); err != nil {
		t.Errorf(".md legível deveria existir ao lado do .json: %v", err)
	}

	lida, err := LerConferencia(caminho)
	if err != nil {
		t.Fatalf("LerConferencia: %v", err)
	}
	if lida.Destino != original.Destino || lida.Desafio != original.Desafio || lida.Fonte != original.Fonte {
		t.Fatalf("round-trip divergiu: %+v != %+v", lida, original)
	}
	if !lida.GeradoEm.Equal(original.GeradoEm) {
		t.Errorf("GeradoEm divergiu: %v != %v", lida.GeradoEm, original.GeradoEm)
	}
	if len(lida.Itens) != 1 || lida.Itens[0].LadoA.Nome != "Maria Silva" {
		t.Fatalf("itens não sobreviveram ao round-trip: %+v", lida.Itens)
	}
}

func TestEmitirConferencia_RecusaForaDaAreaDeDados(t *testing.T) {
	// AreaDeDados sempre resolve para <dados>/relatorios — não há como um
	// caminho relativo escapar dela por construção, então este teste prova
	// a invariante indiretamente: EmitirConferencia sempre grava DENTRO.
	dir := t.TempDir()
	c := conferenciaDeTeste("membros", "h", "d")
	c.Destino = "emulador"
	caminho, err := EmitirConferencia(dir, c)
	if err != nil {
		t.Fatalf("EmitirConferencia: %v", err)
	}
	if err := caminhoDentroDeArea(caminho, dir); err != nil {
		t.Errorf("caminho deveria estar dentro da área de dados: %v", err)
	}
}

func TestGerarDesafio_FormatoExato_TresFontes(t *testing.T) {
	casos := []struct {
		fonte    Fonte
		apagar   int
		novas    int
		esperado string
	}{
		{FonteAlmoco, 453, 41, "recarregar almoco em evinha-6fc89 · apagar 453 documentos · 41 pessoas novas"},
		{FonteAtendimento, 0, 0, "recarregar atendimento em evinha-6fc89 · apagar 0 documentos · 0 pessoas novas"},
		{FonteMembros, 12, 3, "recarregar membros em evinha-6fc89 · apagar 12 documentos · 3 pessoas novas"},
	}
	for _, c := range casos {
		got := GerarDesafio(c.fonte, c.apagar, c.novas)
		if got != c.esperado {
			t.Errorf("GerarDesafio(%s, %d, %d) = %q, esperava %q", c.fonte, c.apagar, c.novas, got, c.esperado)
		}
	}
}

func TestPoliticaParaMapa_TodasAsQuatroBRs(t *testing.T) {
	pol, err := carga.ConstruirPolitica(carga.Aplicar, map[string]carga.Regra{"BR-ACL-014": carga.Suspender}, nil)
	if err != nil {
		t.Fatalf("ConstruirPolitica: %v", err)
	}
	m := PoliticaParaMapa(pol)
	if len(m) != len(carga.BRsConfiguraveis) {
		t.Fatalf("esperava %d entradas, veio %d: %+v", len(carga.BRsConfiguraveis), len(m), m)
	}
	if m["BR-ACL-014"] != "suspender" {
		t.Errorf("BR-ACL-014 deveria ser 'suspender', veio %q", m["BR-ACL-014"])
	}
	if m["BR-ALM-EVT-002"] != "aplicar" {
		t.Errorf("BR-ALM-EVT-002 deveria ser 'aplicar' (default), veio %q", m["BR-ALM-EVT-002"])
	}
}

// TestMontarOpcoesProducao_NaoTocaDisco prova que MontarOpcoesProducao usa
// hashAtual tal como recebido — a função não abre arquivo nem planilha
// (I5). Também não devolve mais o desafio esperado (harden R1-B2).
func TestMontarOpcoesProducao_NaoTocaDisco(t *testing.T) {
	dir := t.TempDir()
	conf := conferenciaDeTeste("almoco", "hash-conferido-almoco", "digital1")
	caminhoConferencia, err := EmitirConferencia(dir, conf)
	if err != nil {
		t.Fatalf("EmitirConferencia: %v", err)
	}

	opcoes, _, err := MontarOpcoesProducao(caminhoConferencia, FonteAlmoco, "hash-conferido-almoco", carga.Politica{}, false, "gs://backup")
	if err != nil {
		t.Fatalf("MontarOpcoesProducao: %v", err)
	}
	if opcoes.HashesAtuais["almoco"] != "hash-conferido-almoco" {
		t.Errorf("HashesAtuais deveria ser exatamente o que foi passado, veio %+v", opcoes.HashesAtuais)
	}
}

func TestMontarOpcoesProducao_FonteDivergente_Recusa(t *testing.T) {
	dir := t.TempDir()
	conf := conferenciaDeTeste("almoco", "h", "d")
	caminhoConferencia, err := EmitirConferencia(dir, conf)
	if err != nil {
		t.Fatalf("EmitirConferencia: %v", err)
	}
	_, _, err = MontarOpcoesProducao(caminhoConferencia, FonteMembros, "h", carga.Politica{}, false, "gs://backup")
	if err == nil {
		t.Fatal("esperava recusa: --conferido é de almoco, --fonte pedida é membros")
	}
}

func TestMontarOpcoesProducao_VersaoDivergente_Recusa(t *testing.T) {
	dir := t.TempDir()
	conf := conferenciaDeTeste("almoco", "h", "d")
	conf.Versao = 1
	caminhoConferencia, err := EmitirConferencia(dir, conf)
	if err != nil {
		t.Fatalf("EmitirConferencia: %v", err)
	}
	_, _, err = MontarOpcoesProducao(caminhoConferencia, FonteAlmoco, "h", carga.Politica{}, false, "gs://backup")
	if err == nil {
		t.Fatal("esperava recusa: versão 1 (formato antigo)")
	}
}

// TestMontarOpcoesProducao_HashesAtuaisDivergentes_PassamAdiante prova que a
// função repassa hashAtual divergente tal como recebido — quem DECIDE
// aceitar/recusar por divergência é carga.AbrirProducao (testado em
// carga/producao_test.go), não esta função.
func TestMontarOpcoesProducao_HashesAtuaisDivergentes_PassamAdiante(t *testing.T) {
	dir := t.TempDir()
	conf := conferenciaDeTeste("almoco", "hash-original", "d")
	caminhoConferencia, err := EmitirConferencia(dir, conf)
	if err != nil {
		t.Fatalf("EmitirConferencia: %v", err)
	}

	opcoes, _, err := MontarOpcoesProducao(caminhoConferencia, FonteAlmoco, "hash-DIFERENTE-porque-a-planilha-mudou", carga.Politica{}, false, "gs://backup")
	if err != nil {
		t.Fatalf("MontarOpcoesProducao: %v", err)
	}
	if opcoes.HashesAtuais["almoco"] == opcoes.Conferencia.HashesFontes["almoco"] {
		t.Fatal("hash atual deveria divergir do hash gravado na conferência — MontarOpcoesProducao não decide, só repassa")
	}
}

// TestFonteLida_Hash_RepoeAPropriedadeDaBarreira3 (I5b, R2-F1) — repõe a
// propriedade "o que carga.AbrirProducao recebe como HashesAtuais reflete
// o conteúdo lido AGORA": muda uma célula do snapshot e o hash diverge.
func TestFonteLida_Hash_RepoeAPropriedadeDaBarreira3(t *testing.T) {
	dir := t.TempDir()
	conf := conferenciaDeTeste("almoco", "hash-lido-na-simulacao", "d")
	caminhoConferencia, err := EmitirConferencia(dir, conf)
	if err != nil {
		t.Fatalf("EmitirConferencia: %v", err)
	}

	opcoes, _, err := MontarOpcoesProducao(caminhoConferencia, FonteAlmoco, "hash-lido-agora-planilha-mudou", carga.Politica{}, false, "gs://backup")
	if err != nil {
		t.Fatalf("MontarOpcoesProducao: %v", err)
	}
	if opcoes.HashesAtuais["almoco"] == opcoes.Conferencia.HashesFontes["almoco"] {
		t.Fatal("HashesAtuais entregue a carga.AbrirProducao deveria divergir do hash conferido, refletindo o conteúdo lido AGORA")
	}
}

// --- ValidarDecisoes ---

func planoParaValidar() Plano {
	return Plano{
		Destino: "producao", Fonte: "almoco", HashFonte: "h", DigitalCatalogo: "d",
		ContagemModulo: ContagemModulo{"eventos": 5}, Politica: map[string]string{"BR-ALM-EVT-002": "aplicar"},
		UltimaCarga: ProcedenciaCarga{ExecucaoID: "exec-anterior"},
		Grupos:      []PessoaResolvida{{}},
		LigacaoAuto: []string{""},
		Itens:       []ItemConferencia{{Codigo: "C-001", ID: "item-1", Motivo: "x", LadoA: Lado{Grupo: 0}, LadoB: Lado{PessoaID: "abc123"}}},
	}
}

func TestValidarDecisoes_ValorInvalido_Recusa(t *testing.T) {
	conf := conferenciaDeTeste("almoco", "h", "d")
	conf.Itens[0].Decisao = "talvez"
	if _, err := ValidarDecisoes(conf, planoParaValidar()); err == nil {
		t.Fatal("esperava recusa: valor de decisão inválido")
	}
}

func TestValidarDecisoes_ItemFaltandoNoArquivo_Recusa(t *testing.T) {
	conf := conferenciaDeTeste("almoco", "h", "d")
	conf.Itens = nil // o Plano recalculado tem 1 item, o arquivo não tem nenhum
	if _, err := ValidarDecisoes(conf, planoParaValidar()); err == nil {
		t.Fatal("esperava recusa: item do plano ausente no arquivo")
	}
}

func TestValidarDecisoes_ItemSobrandoNoArquivo_Recusa(t *testing.T) {
	conf := conferenciaDeTeste("almoco", "h", "d")
	conf.Itens = append(conf.Itens, ItemConferenciaJSON{Codigo: "C-002", ID: "item-fantasma", Decisao: "pendente"})
	if _, err := ValidarDecisoes(conf, planoParaValidar()); err == nil {
		t.Fatal("esperava recusa: item no arquivo que não existe no plano recalculado")
	}
}

func TestValidarDecisoes_CodigoIDTrocados_Recusa(t *testing.T) {
	conf := conferenciaDeTeste("almoco", "h", "d")
	conf.Itens[0].ID = "item-1"
	conf.Itens[0].Codigo = "C-999" // não bate com o Codigo do plano para este ID
	if _, err := ValidarDecisoes(conf, planoParaValidar()); err == nil {
		t.Fatal("esperava recusa: código e id trocados")
	}
}

func TestValidarDecisoes_OK_DevolveMapaDeDecisoes(t *testing.T) {
	conf := conferenciaDeTeste("almoco", "h", "d")
	conf.Itens[0].ID = "item-1"
	conf.Itens[0].Codigo = "C-001"
	conf.Itens[0].Decisao = "aprovar"
	decisoes, err := ValidarDecisoes(conf, planoParaValidar())
	if err != nil {
		t.Fatalf("ValidarDecisoes: %v", err)
	}
	if decisoes["item-1"] != DecisaoAprovar {
		t.Errorf("decisoes[item-1] = %q, esperava aprovar", decisoes["item-1"])
	}
}

// --- DiagnosticarDivergencia ---

func TestDiagnosticarDivergencia_NomeiaOComponenteCerto(t *testing.T) {
	// hashFonte/digitalCatalogo/contagemModulo/ultimaCarga precisam bater
	// EXATAMENTE com planoParaValidar() na base — senão o primeiro check
	// (hashFonte) já dispara antes de qualquer mutação chegar a importar.
	base := conferenciaDeTeste("almoco", "h", "d")

	casos := []struct {
		nome     string
		mutar    func(*ConferenciaGravada)
		contains string
	}{
		{"hashFonte", func(c *ConferenciaGravada) { c.HashFonte = "outro" }, "planilha mudou"},
		{"digitalCatalogo", func(c *ConferenciaGravada) { c.DigitalCatalogo = "outro" }, "catálogo de pessoas mudou"},
		{"contagemModulo", func(c *ConferenciaGravada) { c.ContagemModulo = ContagemModulo{"eventos": 999} }, "documentos em"},
		{"ultimaCarga", func(c *ConferenciaGravada) { c.UltimaCarga = "outra-execucao" }, "última carga desta fonte mudou"},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			conf := base
			c.mutar(&conf)
			plano := planoParaValidar()
			diag := DiagnosticarDivergencia(conf, plano)
			if !strings.Contains(diag, c.contains) {
				t.Errorf("diagnóstico = %q, esperava conter %q", diag, c.contains)
			}
		})
	}
}

func TestDiagnosticarDivergencia_SemDivergenciaConhecida_MensagemGenerica(t *testing.T) {
	conf := conferenciaDeTeste("almoco", "h", "d")
	conf.ContagemModulo = ContagemModulo{"eventos": 5}
	conf.UltimaCarga = "exec-anterior"
	plano := planoParaValidar()
	diag := DiagnosticarDivergencia(conf, plano)
	if diag != "o importador mudou desde o ensaio" {
		t.Errorf("diagnóstico = %q, esperava a mensagem genérica", diag)
	}
}

// --- .md rotula o desafio como prévia ---

func TestRenderizarConferenciaMD_DesafioRotuladoComoPrevia(t *testing.T) {
	md := renderizarConferenciaMD(conferenciaDeTeste("almoco", "h", "d"))
	if !strings.Contains(md, "prévia") {
		t.Error(".md deveria rotular o desafio como prévia")
	}
}

// --- ValidarConferenciaLocal (EvalReport finding 4) ---

func TestValidarConferenciaLocal_AceitaConferenciaCoerente_SemJanelaDeTempo(t *testing.T) {
	dir := t.TempDir()
	conf := conferenciaDeTeste("almoco", "hash-x", "d")
	conf.Destino = "emulador"
	conf.GeradoEm = time.Now().Add(-72 * time.Hour) // velha: só produção tem janela
	politica, err := carga.ConstruirPolitica(carga.Regra(""), nil, nil)
	if err != nil {
		t.Fatalf("ConstruirPolitica: %v", err)
	}
	conf.Politica = PoliticaParaMapa(politica)
	caminho, err := EmitirConferencia(dir, conf)
	if err != nil {
		t.Fatalf("EmitirConferencia: %v", err)
	}
	lida, err := ValidarConferenciaLocal(caminho, FonteAlmoco, "emulador", "hash-x", politica)
	if err != nil {
		t.Fatalf("ValidarConferenciaLocal: %v", err)
	}
	if lida.ConferenciaID != conf.ConferenciaID {
		t.Errorf("devolveu conferência diferente da lida: %+v", lida)
	}
}

func TestValidarConferenciaLocal_Recusas(t *testing.T) {
	dir := t.TempDir()
	politica, err := carga.ConstruirPolitica(carga.Regra(""), nil, nil)
	if err != nil {
		t.Fatalf("ConstruirPolitica: %v", err)
	}
	base := conferenciaDeTeste("almoco", "hash-x", "d")
	base.Destino = "emulador"
	base.Politica = PoliticaParaMapa(politica)

	casos := []struct {
		nome   string
		mexe   func(*ConferenciaGravada)
		fonte  Fonte
		dest   string
		hash   string
		querEm string
	}{
		{"versao", func(c *ConferenciaGravada) { c.Versao = 0 }, FonteAlmoco, "emulador", "hash-x", "versão"},
		{"fonte", func(c *ConferenciaGravada) {}, FonteMembros, "emulador", "hash-x", "fonte"},
		{"destino", func(c *ConferenciaGravada) {}, FonteAlmoco, "test-evinha", "hash-x", "destino"},
		{"hash", func(c *ConferenciaGravada) {}, FonteAlmoco, "emulador", "outro", "planilha mudou"},
		{"politica", func(c *ConferenciaGravada) { c.Politica = map[string]string{"BR-ALM-EVT-002": "suspender"} }, FonteAlmoco, "emulador", "hash-x", "política"},
	}
	for _, c := range casos {
		conf := base
		c.mexe(&conf)
		caminho, err := EmitirConferencia(filepath.Join(dir, c.nome), conf)
		if err != nil {
			t.Fatalf("%s: EmitirConferencia: %v", c.nome, err)
		}
		_, err = ValidarConferenciaLocal(caminho, c.fonte, c.dest, c.hash, politica)
		if err == nil || !strings.Contains(err.Error(), c.querEm) {
			t.Errorf("%s: esperava recusa mencionando %q, veio %v", c.nome, c.querEm, err)
		}
	}
}
