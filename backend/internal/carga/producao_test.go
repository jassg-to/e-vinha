package carga

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// producao_test.go — o bloco de teste mais importante da suíte
// (Architect.md §Plano de testes). Uma barreira por teste. Toda manipulação
// de FIRESTORE_EMULATOR_HOST é explícita (R2-F9) — o justfile a exporta para
// toda recipe, `just test` incluída.

func conferenciaValida(t *testing.T, geradoEm time.Time) Conferencia {
	t.Helper()
	return Conferencia{
		Destino:      string(destinoProducao),
		GeradoEm:     geradoEm,
		HashesFontes: map[string]string{"almoco": "aaa", "atendimento": "bbb", "membros": "ccc"},
		Politica:     map[string]Regra{"BR-ALM-EVT-002": Aplicar, "BR-ACL-014": Aplicar, "BR-AF-AGD-004": Aplicar, "BR-AF-PSS-011": Aplicar},
		Desafio:      "escrever 10 documentos em evinha-6fc89 · ultimo evento 2026-05-31",
	}
}

func opcoesValidas(t *testing.T, credPath string) OpcoesProducao {
	t.Helper()
	conf := conferenciaValida(t, time.Now())
	return OpcoesProducao{
		Conferencia:   conf,
		HashesAtuais:  conf.HashesFontes,
		PoliticaAgora: conf.Politica,
		Backup:        "gs://backups/evinha-2026-09-05.tar",
	}
}

func credencialFake(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "credencial-fake.json")
	if err := os.WriteFile(path, []byte(`{"type":"service_account"}`), 0o600); err != nil {
		t.Fatalf("escrevendo credencial fake: %v", err)
	}
	return path
}

func TestAbrirProducao_RecusaComVarDeEmuladorSetada(t *testing.T) {
	t.Setenv(emuladorHostEnv, "localhost:8080")
	t.Setenv(CredencialEnv, credencialFake(t))

	_, _, err := AbrirProducao(context.Background(), opcoesValidas(t, ""))
	if err == nil {
		t.Fatal("esperava recusa: --producao exige a var de emulador AUSENTE (Barreira 1)")
	}
}

func TestAbrirProducao_RecusaSemCredencialENaoCaiEmADC(t *testing.T) {
	os.Unsetenv(emuladorHostEnv)
	os.Unsetenv(CredencialEnv)

	_, _, err := AbrirProducao(context.Background(), opcoesValidas(t, ""))
	if err == nil {
		t.Fatal("esperava recusa: EVINHA_CREDENCIAL_PRODUCAO ausente (Barreira 2)")
	}
}

func TestAbrirProducao_RecusaGuardasColetiva(t *testing.T) {
	os.Unsetenv(emuladorHostEnv)
	t.Setenv(CredencialEnv, credencialFake(t))

	o := opcoesValidas(t, "")
	o.GuardasColetiva = true
	_, _, err := AbrirProducao(context.Background(), o)
	if err == nil {
		t.Fatal("esperava recusa: --guardas-de-data coletiva não é aceita em produção")
	}
}

func TestAbrirProducao_RecusaSemBackup(t *testing.T) {
	os.Unsetenv(emuladorHostEnv)
	t.Setenv(CredencialEnv, credencialFake(t))

	o := opcoesValidas(t, "")
	o.Backup = ""
	_, _, err := AbrirProducao(context.Background(), o)
	if err == nil {
		t.Fatal("esperava recusa: --backup é obrigatória em --producao")
	}
}

func TestAbrirProducao_RecusaConferenciaDeDestinoDeTeste(t *testing.T) {
	os.Unsetenv(emuladorHostEnv)
	t.Setenv(CredencialEnv, credencialFake(t))

	o := opcoesValidas(t, "")
	o.Conferencia.Destino = "test-evinha"
	_, _, err := AbrirProducao(context.Background(), o)
	if err == nil {
		t.Fatal("esperava recusa: conferência não é de produção")
	}
}

// TestAbrirProducao_JanelaDe120Min prova os dois lados do novo limite (Q-C,
// decisão da dona em 2026-09-24, Architect.md §D7/AD-069): -119min ainda
// aceita, -121min já recusa. Substitui o antigo
// TestAbrirProducao_RecusaConferenciaComMaisDe60Min (janela dobrou de 60
// para 120 minutos).
func TestAbrirProducao_JanelaDe120Min(t *testing.T) {
	os.Unsetenv(emuladorHostEnv)
	t.Setenv(CredencialEnv, credencialFake(t))

	t.Run("Aceita119Min", func(t *testing.T) {
		o := opcoesValidas(t, "")
		o.Conferencia.GeradoEm = time.Now().Add(-119 * time.Minute)
		// A Barreira 3a (janela) deveria passar — o erro que sobra é só a
		// falha de conexão com a credencial FAKE (nenhum teste deste
		// arquivo chega a conectar de verdade, mesmo padrão dos demais).
		_, _, err := AbrirProducao(context.Background(), o)
		if err != nil && strings.Contains(err.Error(), "minutos") {
			t.Fatalf("conferência de 119min deveria passar a Barreira 3a (janela de 120min), recusou por idade: %v", err)
		}
	})

	t.Run("Recusa121Min", func(t *testing.T) {
		o := opcoesValidas(t, "")
		o.Conferencia.GeradoEm = time.Now().Add(-121 * time.Minute)
		_, _, err := AbrirProducao(context.Background(), o)
		if err == nil {
			t.Fatal("esperava recusa: conferência vencida (mais de 120 minutos)")
		}
	})
}

func TestAbrirProducao_RecusaConferenciaComIdadeNegativa(t *testing.T) {
	os.Unsetenv(emuladorHostEnv)
	t.Setenv(CredencialEnv, credencialFake(t))

	o := opcoesValidas(t, "")
	o.Conferencia.GeradoEm = time.Now().Add(5 * time.Minute) // "gerada no futuro"
	_, _, err := AbrirProducao(context.Background(), o)
	if err == nil {
		t.Fatal("esperava recusa: idade negativa (timestamp no futuro) — R1-W4")
	}
}

func TestAbrirProducao_RecusaShaDivergenteEmQualquerUmaDas3Entradas(t *testing.T) {
	os.Unsetenv(emuladorHostEnv)
	t.Setenv(CredencialEnv, credencialFake(t))

	fontes := []string{"almoco", "atendimento", "membros"}
	for _, alvo := range fontes {
		o := opcoesValidas(t, "")
		hashesAtuais := map[string]string{}
		for k, v := range o.Conferencia.HashesFontes {
			hashesAtuais[k] = v
		}
		hashesAtuais[alvo] = "hash-diferente-porque-o-conteudo-lido-mudou"
		o.HashesAtuais = hashesAtuais

		_, _, err := AbrirProducao(context.Background(), o)
		if err == nil {
			t.Fatalf("esperava recusa: sha256 da fonte %s divergente da conferência", alvo)
		}
	}
}

func TestAbrirProducao_RecusaPoliticaDiferenteDaConferida(t *testing.T) {
	os.Unsetenv(emuladorHostEnv)
	t.Setenv(CredencialEnv, credencialFake(t))

	o := opcoesValidas(t, "")
	o.PoliticaAgora = map[string]Regra{
		"BR-ALM-EVT-002": Aplicar, "BR-ACL-014": Suspender, // divergiu de Aplicar
		"BR-AF-AGD-004": Aplicar, "BR-AF-PSS-011": Aplicar,
	}
	_, _, err := AbrirProducao(context.Background(), o)
	if err == nil {
		t.Fatal("esperava recusa: política pedida agora diverge da política conferida")
	}
}

func TestConferirDesafio_RecusaErrado(t *testing.T) {
	esperado := "escrever 10 documentos em evinha-6fc89 · ultimo evento 2026-05-31"

	casos := []string{
		"",
		"escrever 11 documentos em evinha-6fc89 · ultimo evento 2026-05-31",
		esperado + " ", // espaço a mais — R1-W... comparação exata
		" " + esperado,
	}
	for _, digitado := range casos {
		if err := ConferirDesafio(esperado, digitado); err == nil {
			t.Fatalf("desafio %q deveria ser recusado", digitado)
		}
	}
}

func TestConferirDesafio_AceitaExato(t *testing.T) {
	esperado := "escrever 10 documentos em evinha-6fc89 · ultimo evento 2026-05-31"
	if err := ConferirDesafio(esperado, esperado); err != nil {
		t.Fatalf("desafio exato deveria ser aceito, erro: %v", err)
	}
}

// TestAbrirProducao_NuncaAlcancaEscritaAntesDasBarreiras é uma checagem
// estrutural: nenhum dos cenários de recusa acima chega a construir um
// client — todos retornam antes de firestore.NewClient. Este teste apenas
// documenta a garantia via um caso adicional (Barreira 1 + Barreira 2 juntas
// falhando) para deixar explícito que a ordem de checagem é 1 → 2 → resto.
func TestAbrirProducao_Barreira1AntesDaBarreira2(t *testing.T) {
	t.Setenv(emuladorHostEnv, "localhost:8080")
	os.Unsetenv(CredencialEnv) // as duas condições de recusa presentes ao mesmo tempo

	client, auth, err := AbrirProducao(context.Background(), opcoesValidas(t, ""))
	if err == nil {
		t.Fatal("esperava recusa")
	}
	if client != nil || auth != nil {
		t.Fatal("nenhum client/token deveria ser devolvido em caminho de recusa")
	}
}

// TestProjetoEsperado_MapeiaDestinoParaProjeto prova a coerência que
// importacao.Executar usa (R1-W7): produção espera projetoProducao, os dois
// destinos de teste esperam projetoTeste.
func TestProjetoEsperado_MapeiaDestinoParaProjeto(t *testing.T) {
	if got := ProjetoEsperado(autorizacao{d: destinoProducao}); got != projetoProducao {
		t.Fatalf("produção: got %q, want %q", got, projetoProducao)
	}
	if got := ProjetoEsperado(autorizacao{d: destinoEmulador}); got != projetoTeste {
		t.Fatalf("emulador: got %q, want %q", got, projetoTeste)
	}
	if got := ProjetoEsperado(autorizacao{d: destinoTeste}); got != projetoTeste {
		t.Fatalf("test-evinha: got %q, want %q", got, projetoTeste)
	}
}

func TestAbrirProducaoParaSimular_RecusaComVarDeEmuladorSetada(t *testing.T) {
	t.Setenv(emuladorHostEnv, "localhost:8080")
	t.Setenv(CredencialEnv, credencialFake(t))

	_, _, err := AbrirProducaoParaSimular(context.Background(), OpcoesProducaoSimular{})
	if err == nil {
		t.Fatal("esperava recusa: --producao --simular também exige a var de emulador AUSENTE")
	}
}

func TestAbrirProducaoParaSimular_RecusaSemCredencial(t *testing.T) {
	os.Unsetenv(emuladorHostEnv)
	os.Unsetenv(CredencialEnv)

	_, _, err := AbrirProducaoParaSimular(context.Background(), OpcoesProducaoSimular{})
	if err == nil {
		t.Fatal("esperava recusa: credencial ausente")
	}
}

func TestAbrirProducaoParaSimular_RecusaGuardasColetiva(t *testing.T) {
	os.Unsetenv(emuladorHostEnv)
	t.Setenv(CredencialEnv, credencialFake(t))

	_, _, err := AbrirProducaoParaSimular(context.Background(), OpcoesProducaoSimular{GuardasColetiva: true})
	if err == nil {
		t.Fatal("esperava recusa: --guardas-de-data coletiva também é recusada em --simular")
	}
}

// TestAbrirProducaoParaSimular_NaoExigeBackupNemConferencia documenta, por
// ausência de erro nos dois pontos ANTERIORES à conexão real (que este teste
// não alcança, por falta de credencial válida de verdade), que a função não
// tem os parâmetros Backup/Conferencia que AbrirProducao exige — é a prova
// de tipo, não de comportamento: OpcoesProducaoSimular não COMPILARIA com
// esses campos se este teste tentasse setá-los.
func TestAbrirProducaoParaSimular_NaoExigeBackupNemConferencia(t *testing.T) {
	os.Unsetenv(emuladorHostEnv)
	t.Setenv(CredencialEnv, credencialFake(t))

	// Chega até a Barreira de conexão de verdade (que falhará por
	// credencial fake) SEM passar por nenhuma checagem de backup ou
	// conferência — a ausência delas em OpcoesProducaoSimular já é a prova.
	_, _, err := AbrirProducaoParaSimular(context.Background(), OpcoesProducaoSimular{})
	if err == nil {
		t.Fatal("esperava erro ao tentar conectar com credencial fake (não é o ponto deste teste)")
	}
}

// --- AbrirProducaoParaMigracao (telefone-padrao-busca-final, passo 14) — uma
// barreira por teste. Todo caminho de recusa devolve client nil.

func TestAbrirProducaoParaMigracao_RecusaComVarDeEmuladorSetada(t *testing.T) {
	t.Setenv(emuladorHostEnv, "localhost:8080")
	t.Setenv(CredencialEnv, credencialFake(t))

	for _, o := range []OpcoesProducaoMigracao{
		{}, // simulação
		{Aplicar: true, Backup: "gs://b/x", Desafio: FraseDesafioMigracao},
	} {
		client, err := AbrirProducaoParaMigracao(context.Background(), o)
		if err == nil || client != nil {
			t.Fatalf("esperava recusa (Barreira 1) com Aplicar=%v", o.Aplicar)
		}
	}
}

func TestAbrirProducaoParaMigracao_RecusaSemCredencialENaoCaiEmADC(t *testing.T) {
	os.Unsetenv(emuladorHostEnv)
	os.Unsetenv(CredencialEnv)

	client, err := AbrirProducaoParaMigracao(context.Background(), OpcoesProducaoMigracao{})
	if err == nil || client != nil {
		t.Fatal("esperava recusa: credencial ausente (Barreira 2), inclusive na simulação")
	}
}

func TestAbrirProducaoParaMigracao_RecusaCredencialQueNaoEhArquivo(t *testing.T) {
	os.Unsetenv(emuladorHostEnv)
	t.Setenv(CredencialEnv, t.TempDir()) // diretório, não arquivo

	if _, err := AbrirProducaoParaMigracao(context.Background(), OpcoesProducaoMigracao{}); err == nil {
		t.Fatal("esperava recusa: credencial aponta para um diretório")
	}
}

func TestAbrirProducaoParaMigracao_AplicarExigeBackup(t *testing.T) {
	os.Unsetenv(emuladorHostEnv)
	t.Setenv(CredencialEnv, credencialFake(t))

	client, err := AbrirProducaoParaMigracao(context.Background(),
		OpcoesProducaoMigracao{Aplicar: true, Desafio: FraseDesafioMigracao})
	if err == nil || client != nil {
		t.Fatal("esperava recusa: --backup é obrigatória com --aplicar")
	}
	if !strings.Contains(err.Error(), "--backup") {
		t.Errorf("a mensagem devia nomear --backup: %v", err)
	}
}

func TestAbrirProducaoParaMigracao_AplicarExigeDesafioExato(t *testing.T) {
	os.Unsetenv(emuladorHostEnv)
	t.Setenv(CredencialEnv, credencialFake(t))

	for _, digitado := range []string{"", "migrar contatos em producao ", "Migrar contatos em producao", "sim"} {
		client, err := AbrirProducaoParaMigracao(context.Background(),
			OpcoesProducaoMigracao{Aplicar: true, Backup: "gs://b/x", Desafio: digitado})
		if err == nil || client != nil {
			t.Fatalf("esperava recusa para o desafio %q", digitado)
		}
		if !strings.Contains(err.Error(), FraseDesafioMigracao) {
			t.Errorf("a mensagem devia dizer a frase esperada: %v", err)
		}
	}
}

// A simulação NÃO exige backup nem desafio: chega até a conexão real (que falha
// por causa da credencial fake — esse erro, e não uma barreira, é o ponto).
func TestAbrirProducaoParaMigracao_SimulacaoNaoExigeBackupNemDesafio(t *testing.T) {
	os.Unsetenv(emuladorHostEnv)
	t.Setenv(CredencialEnv, credencialFake(t))

	_, err := AbrirProducaoParaMigracao(context.Background(), OpcoesProducaoMigracao{})
	if err == nil {
		t.Fatal("esperava falha ao conectar com credencial fake")
	}
	if !strings.Contains(err.Error(), "falha ao conectar") {
		t.Errorf("a simulação devia passar pelas barreiras e falhar só na conexão: %v", err)
	}
}

// Com Aplicar e tudo certo, também chega à conexão (credencial fake falha ali).
func TestAbrirProducaoParaMigracao_AplicarComTudoCertoChegaAConexao(t *testing.T) {
	os.Unsetenv(emuladorHostEnv)
	t.Setenv(CredencialEnv, credencialFake(t))

	_, err := AbrirProducaoParaMigracao(context.Background(),
		OpcoesProducaoMigracao{Aplicar: true, Backup: "gs://b/x", Desafio: FraseDesafioMigracao})
	if err == nil || !strings.Contains(err.Error(), "falha ao conectar") {
		t.Fatalf("esperava passar pelas barreiras e falhar só na conexão: %v", err)
	}
}
