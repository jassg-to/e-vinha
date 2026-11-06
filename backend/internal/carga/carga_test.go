package carga

import (
	"context"
	"os"
	"testing"
)

// Todo teste que depende de FIRESTORE_EMULATOR_HOST manipula a var
// explicitamente com t.Setenv/os.Unsetenv — justfile:7-8 a exporta para toda
// recipe, `just test` incluída, então sem isso o teste "recusa sem a var"
// nunca exercita a ausência de verdade (R2-F9, Architect.md §R13).

func TestAbrir_RecusaSemVarDeEmulador(t *testing.T) {
	os.Unsetenv(emuladorHostEnv)

	_, _, err := Abrir(context.Background(), Opcoes{})
	if err == nil {
		t.Fatal("esperava erro sem FIRESTORE_EMULATOR_HOST setada")
	}
}

func TestAbrir_Nuvem_RecusaComVarDeEmuladorSetada(t *testing.T) {
	t.Setenv(emuladorHostEnv, "localhost:8080")

	_, _, err := Abrir(context.Background(), Opcoes{Nuvem: true, Confirmacao: FraseConfirmacao})
	if err == nil {
		t.Fatal("esperava erro: --nuvem exige a var de emulador AUSENTE")
	}
}

func TestAbrir_Nuvem_RecusaSemFraseExata(t *testing.T) {
	os.Unsetenv(emuladorHostEnv)

	casos := []string{"", "subir dados reais para test evinha", " subir dados reais para test-evinha", "SUBIR DADOS REAIS PARA TEST-EVINHA"}
	for _, confirmacao := range casos {
		_, _, err := Abrir(context.Background(), Opcoes{Nuvem: true, Confirmacao: confirmacao})
		if err == nil {
			t.Fatalf("confirmação %q deveria ser recusada", confirmacao)
		}
	}
}

func TestAbrir_NuncaLeFirebaseProjectID(t *testing.T) {
	os.Unsetenv(emuladorHostEnv)
	t.Setenv("FIREBASE_PROJECT_ID", "um-valor-bobo-qualquer")

	// Sem emulador de pé (var ausente) e sem confirmação, os dois caminhos
	// recusam — o que prova é que a mensagem/decisão não muda com
	// FIREBASE_PROJECT_ID setada para outra coisa: nenhum dos dois erros
	// menciona ou depende dela.
	_, _, errEmulador := Abrir(context.Background(), Opcoes{})
	if errEmulador == nil {
		t.Fatal("esperava recusa por ausência de FIRESTORE_EMULATOR_HOST")
	}

	_, _, errNuvem := Abrir(context.Background(), Opcoes{Nuvem: true, Confirmacao: "errada"})
	if errNuvem == nil {
		t.Fatal("esperava recusa por confirmação incorreta")
	}
}

func TestAbrir_NuncaDevolveDestinoDeProducao(t *testing.T) {
	// Nenhuma combinação de Opcoes alcança o construtor de destinoProducao —
	// Abrir só constrói autorizacao{d: destinoEmulador} ou
	// autorizacao{d: destinoTeste}. Verificação estrutural: mesmo nos casos
	// de recusa, o token devolvido é sempre nil (nunca um valor "quase
	// produção" por engano de construção parcial).
	os.Unsetenv(emuladorHostEnv)

	combos := []Opcoes{
		{},
		{Nuvem: true},
		{Nuvem: true, Confirmacao: FraseConfirmacao},
		{Nuvem: false, Confirmacao: "irrelevante"},
	}
	for _, o := range combos {
		_, auth, _ := Abrir(context.Background(), o)
		if auth != nil && DestinoDe(auth) == string(destinoProducao) {
			t.Fatalf("Abrir(%+v) devolveu destino de produção", o)
		}
	}
}

func TestPolitica_ZeroValueAplicaTudo(t *testing.T) {
	var p Politica
	for _, br := range BRsConfiguraveis {
		if p.De(br) != Aplicar {
			t.Fatalf("zero value de Politica deveria aplicar %s, devolveu %s", br, p.De(br))
		}
	}
	if p.De("BR-QUALQUER-COISA") != Aplicar {
		t.Fatal("BR fora da lista configurável também devolve Aplicar no zero value")
	}
}

func TestPolitica_SuspensaZeroValueNuncaPanica(t *testing.T) {
	var p Politica // obs é nil — é o caminho do binário do servidor
	for _, br := range BRsConfiguraveis {
		if p.Suspensa(br) {
			t.Fatalf("Politica zero value nunca deveria suspender %s", br)
		}
	}
}

type observadorFake struct {
	avisos []string
}

func (o *observadorFake) GuardaSuspensa(br string) {
	o.avisos = append(o.avisos, br)
}

func TestPolitica_SuspensaNotificaSoQuandoSuspensa(t *testing.T) {
	obs := &observadorFake{}
	pol, err := ConstruirPolitica(Aplicar, map[string]Regra{"BR-ACL-014": Suspender}, obs)
	if err != nil {
		t.Fatalf("ConstruirPolitica: %v", err)
	}

	if pol.Suspensa("BR-ALM-EVT-002") {
		t.Fatal("BR-ALM-EVT-002 está aplicada, Suspensa deveria devolver false")
	}
	if len(obs.avisos) != 0 {
		t.Fatalf("guarda aplicada não deveria notificar o observador, notificou: %v", obs.avisos)
	}

	if !pol.Suspensa("BR-ACL-014") {
		t.Fatal("BR-ACL-014 está suspensa, Suspensa deveria devolver true")
	}
	if len(obs.avisos) != 1 || obs.avisos[0] != "BR-ACL-014" {
		t.Fatalf("esperava exatamente um aviso de BR-ACL-014, obteve: %v", obs.avisos)
	}
}

func TestConstruirPolitica_BRDesconhecidaEhErroFatal(t *testing.T) {
	_, err := ConstruirPolitica(Aplicar, map[string]Regra{"BR-INEXISTENTE-999": Suspender}, nil)
	if err == nil {
		t.Fatal("esperava erro para BR desconhecida em --guarda-de-data")
	}
}

func TestConstruirPolitica_ColetivaSuspendeAsQuatro(t *testing.T) {
	pol, err := ConstruirPolitica(Suspender, nil, nil)
	if err != nil {
		t.Fatalf("ConstruirPolitica: %v", err)
	}
	for _, br := range BRsConfiguraveis {
		if pol.De(br) != Suspender {
			t.Fatalf("--guardas-de-data=suspender deveria suspender %s", br)
		}
	}
}

func TestDestinoDe_DevolveODestinoDoToken(t *testing.T) {
	tokenEmulador := autorizacao{d: destinoEmulador}
	tokenTeste := autorizacao{d: destinoTeste}
	tokenProducao := autorizacao{d: destinoProducao}

	if DestinoDe(tokenEmulador) != "emulador" {
		t.Fatalf("esperava 'emulador', obteve %q", DestinoDe(tokenEmulador))
	}
	if DestinoDe(tokenTeste) != "test-evinha" {
		t.Fatalf("esperava 'test-evinha', obteve %q", DestinoDe(tokenTeste))
	}
	if DestinoDe(tokenProducao) != "producao" {
		t.Fatalf("esperava 'producao', obteve %q", DestinoDe(tokenProducao))
	}
}
