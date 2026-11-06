// Package testsupport centraliza o acesso ao emulador do Firestore nos
// integration tests (testing.md §3). Importado apenas por arquivos _test.go,
// então não entra no binário do servidor.
//
// Existe por três motivos, todos forjados em incidente:
//
//  1. O init abaixo preenche FIRESTORE_EMULATOR_HOST e FIREBASE_AUTH_EMULATOR_HOST
//     quando ausentes. Sem elas o cliente não sabe que fala com emulador, não manda
//     a credencial de owner, o emulador aplica as security rules e as queries entram
//     no retry do gax até o "panic: test timed out" — 10 minutos por pacote, com cara
//     de suíte lenta. `just test` já injetava as vars (justfile, AD-011); `go test`
//     cru e o botão de rodar teste do editor, não.
//
//  2. EVINHA_REQUIRE_EMULATOR troca o skip por falha. Sem isso a suíte sai com
//     código 0 e 253 testes pulados, indistinguível de verde legítimo — era o que
//     acontecia no CI, que rodava `go test ./...` sem emulador nenhum.
//
//  3. O helper era copiado byte a byte em 6 pacotes, então todo conserto precisava
//     pousar em 6 lugares.
//
// Efeito colateral bem-vindo do item 1: com as vars sempre preenchidas, um binário
// de teste não tem como cair no Firestore real por esquecimento (AD-011).
package testsupport

import (
	"context"
	"fmt"
	"net"
	"os"
	"testing"
	"time"

	"cloud.google.com/go/firestore"
	"google.golang.org/api/option"
)

const (
	// FirestoreHost e AuthHost espelham as portas de firebase.json e os valores
	// que o justfile exporta. Mudou lá, muda aqui.
	FirestoreHost = "localhost:8080"
	AuthHost      = "localhost:9099"

	// ProjectID é o projeto do emulador (nunca um projeto real).
	ProjectID = "test-evinha"

	// RequireEmulatorEnv, quando não-vazio, transforma o skip em falha.
	RequireEmulatorEnv = "EVINHA_REQUIRE_EMULATOR"

	dialTimeout = 2 * time.Second
)

// init roda antes de qualquer teste do pacote importador — e, crucialmente, antes
// de qualquer firestore.NewClient, que lê as vars no momento da construção.
func init() {
	setIfEmpty("FIRESTORE_EMULATOR_HOST", FirestoreHost)
	setIfEmpty("FIREBASE_AUTH_EMULATOR_HOST", AuthHost)
}

func setIfEmpty(key, value string) {
	if os.Getenv(key) == "" {
		_ = os.Setenv(key, value)
	}
}

// NewClient devolve um cliente Firestore apontado ao emulador, pulando (ou falhando,
// sob EVINHA_REQUIRE_EMULATOR) quando ele não está de pé.
func NewClient(t *testing.T) *firestore.Client {
	t.Helper()

	conn, err := net.DialTimeout("tcp", FirestoreHost, dialTimeout)
	if err != nil {
		skipOrFail(t, "emulador do Firestore inalcançável em %s: %v", FirestoreHost, err)
		return nil
	}
	_ = conn.Close()

	client, err := firestore.NewClient(context.Background(), ProjectID,
		option.WithEndpoint(FirestoreHost),
		option.WithoutAuthentication(),
	)
	if err != nil {
		skipOrFail(t, "emulador do Firestore indisponível: %v", err)
		return nil
	}
	return client
}

// skipOrFail é o único ponto que decide entre pular e quebrar. Sob
// EVINHA_REQUIRE_EMULATOR o skip vira falha, para que CI não passe verde com a
// integração inteira pulada.
func skipOrFail(t *testing.T, format string, args ...any) {
	t.Helper()
	msg := fmt.Sprintf(format, args...)
	if os.Getenv(RequireEmulatorEnv) != "" {
		t.Fatalf("%s (%s está setado: emulador é obrigatório, não opcional)", msg, RequireEmulatorEnv)
	}
	t.Skip(msg)
}
