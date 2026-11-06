package admin

// Integration tests do Passo 13 (D4/D5, contra o emulador do Firestore de
// verdade — não os fakes de usuarios_stream_test.go). package admin
// (white-box), não admin_test (R2-B3): precisa de hub.ativo() e streamConfig,
// não exportados — precedente de integração interna em membros, pessoas e
// pessoasmerge.
//
// ⚠️ Emulador COMPARTILHADO (regra do topo do tasks.md): este arquivo NUNCA
// varre users/pessoas/audit inteiras (nada de "clearAllP5" aqui — aquele
// helper de admin_test não seria visível de qualquer forma, mas mesmo se
// fosse, apagaria os dados de outra sessão/spec usando o mesmo emulador).
// Cada teste semeia uid/pessoaId com sufixo único (nanotempo) e apaga só os
// documentos que ele mesmo criou, via t.Cleanup — nunca uma varredura de
// coleção.
//
// fakeSink/registroEvento/esperarEvento/esperarSemEvento são reaproveitados
// de usuarios_stream_test.go (mesmo pacote): o sink aqui só grava e não
// precisa saber que os eventos vêm de Firestore de verdade.

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"cloud.google.com/go/firestore"

	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
	"github.com/jassg-to/e-vinha/backend/internal/testsupport"
)

// prAdminFabricado é um Principal fabricado (não resolvido de verdade) só
// para atuar como o "outro admin" que promove/rebaixa o viewer via
// PatchRoles — mesmo padrão do helper `pr` de service_integration_test.go
// (admin_test): PatchRoles só lê o documento ALVO na transação, então o ator
// não precisa existir no Firestore.
func prAdminFabricado() pessoas.Principal {
	return pessoas.Principal{PessoaID: "ator-stream-it-fabricado", Nome: "Ator IT", Roles: map[string]string{"gestao": "admin"}}
}

// seedUsuarioStreamIT cria um login+pessoa de verdade via SyncUser (mesmo
// caminho de produção, não um seed cru de campos) com uid/email únicos por
// chamada, e registra a limpeza (só os 2 docs criados aqui) em t.Cleanup.
func seedUsuarioStreamIT(t *testing.T, ctx context.Context, client *firestore.Client, svc *Service, nome string) (uid, pessoaID string) {
	t.Helper()
	sufixo := fmt.Sprintf("%d", time.Now().UnixNano())
	uid = "uid-stream-it-" + sufixo
	email := "stream-it-" + sufixo + "@example.test"

	sessao, err := svc.SyncUser(ctx, uid, nome, email, "")
	if err != nil {
		t.Fatalf("seed SyncUser(%s): %v", nome, err)
	}
	pessoaID = sessao.PessoaID

	t.Cleanup(func() {
		_, _ = client.Collection("users").Doc(uid).Delete(context.Background())
		_, _ = client.Collection(pessoas.Collection).Doc(pessoaID).Delete(context.Background())
	})
	return uid, pessoaID
}

// iniciarSessaoStreamIT monta o StreamService de produção (Firestore real) e
// dispara Sessao numa goroutine, devolvendo o controle pro teste. Consome a
// 1ª "lista" antes de devolver, pra isolar cada cenário do evento inicial.
// cancel() do ctx devolvido é registrado em t.Cleanup ANTES dos cleanups de
// documento (LIFO: t.Cleanup roda em ordem reversa — como este é chamado
// DEPOIS de seedUsuarioStreamIT, seu cleanup de cancelamento roda ANTES da
// exclusão dos docs, o que é a ordem certa: parar a sessão antes de apagar o
// que ela vigia).
func iniciarSessaoStreamIT(t *testing.T, client *firestore.Client, svc *Service, pessoasSvc *pessoas.Service, uid, pessoaID string) (sink *fakeSink, streamSvc *StreamService, errCh <-chan error) {
	t.Helper()

	streamSvc = NewStreamService(client, svc, pessoasSvc)
	sink = newFakeSink()
	principal := pessoas.Principal{UID: uid, PessoaID: pessoaID, Nome: "Viewer Stream IT", Roles: map[string]string{"gestao": "admin"}}

	ctx, cancel := context.WithCancel(context.Background())
	ech := make(chan error, 1)
	go func() {
		ech <- streamSvc.Sessao(ctx, principal, time.Now().Add(time.Hour), sink)
	}()
	t.Cleanup(cancel)

	esperarEvento(t, sink.ch, "lista", 5*time.Second)
	return sink, streamSvc, ech
}

// (a) SyncUser de um uid novo → a lista que chega em ≤5s contém a pessoa
// nova (Added em users é sempre relevante, D2).
func TestIntegration_UsuariosStream_ContaNovaApareceEmAteCincoSegundos(t *testing.T) {
	client := testsupport.NewClient(t)
	t.Cleanup(func() { _ = client.Close() })
	ctx := context.Background()

	svc := NewService(client)
	pessoasSvc := pessoas.NewService(client)

	viewerUID, viewerPessoaID := seedUsuarioStreamIT(t, ctx, client, svc, "Viewer Conta Nova")
	if _, err := svc.PatchRoles(ctx, prAdminFabricado(), viewerPessoaID, RolesPayload{Gestao: json.RawMessage(`"admin"`)}); err != nil {
		t.Fatalf("promover viewer a gestao: %v", err)
	}

	sink, _, _ := iniciarSessaoStreamIT(t, client, svc, pessoasSvc, viewerUID, viewerPessoaID)

	_, novaPessoaID := seedUsuarioStreamIT(t, ctx, client, svc, "Conta Nova IT")

	ev := esperarEvento(t, sink.ch, "lista", 5*time.Second)
	lista, ok := ev.data.([]*PessoaUsuario)
	if !ok {
		t.Fatalf("data da lista não é []*PessoaUsuario: %T", ev.data)
	}
	for _, p := range lista {
		if p.PessoaID == novaPessoaID {
			return // achou — sucesso
		}
	}
	t.Fatalf("conta nova (pessoaId=%s) não apareceu na 1ª lista pós-mutação", novaPessoaID)
}

// (b) update direto só de users/{uid}.lastLoginAt (login recorrente) NÃO
// gera "lista" em 2s — o filtro de impressão (D2) descarta a mudança.
func TestIntegration_UsuariosStream_LastLoginAtSozinhoNaoGeraLista(t *testing.T) {
	client := testsupport.NewClient(t)
	t.Cleanup(func() { _ = client.Close() })
	ctx := context.Background()

	svc := NewService(client)
	pessoasSvc := pessoas.NewService(client)

	viewerUID, viewerPessoaID := seedUsuarioStreamIT(t, ctx, client, svc, "Viewer LastLogin")
	if _, err := svc.PatchRoles(ctx, prAdminFabricado(), viewerPessoaID, RolesPayload{Gestao: json.RawMessage(`"admin"`)}); err != nil {
		t.Fatalf("promover viewer a gestao: %v", err)
	}
	// Um 3º login, existente ANTES da sessão iniciar, pra sua criação não
	// contaminar a checagem de "nenhuma lista" (só o lastLoginAt dele muda
	// depois, não sua existência).
	outroUID, _ := seedUsuarioStreamIT(t, ctx, client, svc, "Outro LastLogin")

	sink, _, _ := iniciarSessaoStreamIT(t, client, svc, pessoasSvc, viewerUID, viewerPessoaID)

	if _, err := client.Collection("users").Doc(outroUID).Update(ctx, []firestore.Update{
		{Path: "lastLoginAt", Value: time.Now()},
	}); err != nil {
		t.Fatalf("update lastLoginAt: %v", err)
	}

	esperarSemEvento(t, sink.ch, "lista", 2*time.Second)
}

// (c) PatchRoles removendo a gestao do viewer (por outro admin) → o vigia
// (listener de pessoas/{pessoaId}) detecta a mudança e a sessão emite
// "encerrado" em ≤5s.
func TestIntegration_UsuariosStream_PerdaDeGestaoEncerraEmAteCincoSegundos(t *testing.T) {
	client := testsupport.NewClient(t)
	t.Cleanup(func() { _ = client.Close() })
	ctx := context.Background()

	svc := NewService(client)
	pessoasSvc := pessoas.NewService(client)

	viewerUID, viewerPessoaID := seedUsuarioStreamIT(t, ctx, client, svc, "Viewer Perde Gestao")
	if _, err := svc.PatchRoles(ctx, prAdminFabricado(), viewerPessoaID, RolesPayload{Gestao: json.RawMessage(`"admin"`)}); err != nil {
		t.Fatalf("promover viewer a gestao: %v", err)
	}
	// Segundo admin COM login: sem ele, num emulador limpo (CI) o viewer é o
	// último admin e o rebaixamento abaixo dá 409 (D7). Localmente passava
	// só por causa de pessoa-admin residual de outro teste.
	_, outroAdminPessoaID := seedUsuarioStreamIT(t, ctx, client, svc, "Outro Admin Perde Gestao")
	if _, err := svc.PatchRoles(ctx, prAdminFabricado(), outroAdminPessoaID, RolesPayload{Gestao: json.RawMessage(`"admin"`)}); err != nil {
		t.Fatalf("promover segundo admin: %v", err)
	}

	sink, _, errCh := iniciarSessaoStreamIT(t, client, svc, pessoasSvc, viewerUID, viewerPessoaID)

	if _, err := svc.PatchRoles(ctx, prAdminFabricado(), viewerPessoaID, RolesPayload{Gestao: json.RawMessage(`null`)}); err != nil {
		t.Fatalf("remover gestao do viewer: %v", err)
	}

	ev := esperarEvento(t, sink.ch, "encerrado", 5*time.Second)
	dados, ok := ev.data.(map[string]string)
	if !ok || dados["motivo"] != "acesso" {
		t.Fatalf("esperava {motivo: acesso}, veio %v", ev.data)
	}

	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("esperava Sessao retornar nil, veio %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timeout esperando Sessao retornar após encerrado")
	}
}

// (d) depois de cancelar todas as sessões, hub.ativo() fica false em ≤1s —
// zero assinantes = zero listener, sem linger (D3).
func TestIntegration_UsuariosStream_HubFicaInativoDepoisDaUltimaSessaoCancelar(t *testing.T) {
	client := testsupport.NewClient(t)
	t.Cleanup(func() { _ = client.Close() })
	ctx := context.Background()

	svc := NewService(client)
	pessoasSvc := pessoas.NewService(client)

	viewerUID, viewerPessoaID := seedUsuarioStreamIT(t, ctx, client, svc, "Viewer Hub Inativo")
	if _, err := svc.PatchRoles(ctx, prAdminFabricado(), viewerPessoaID, RolesPayload{Gestao: json.RawMessage(`"admin"`)}); err != nil {
		t.Fatalf("promover viewer a gestao: %v", err)
	}

	streamSvc := NewStreamService(client, svc, pessoasSvc)
	sink := newFakeSink()
	principal := pessoas.Principal{UID: viewerUID, PessoaID: viewerPessoaID, Nome: "Viewer Hub Inativo", Roles: map[string]string{"gestao": "admin"}}

	sessCtx, cancel := context.WithCancel(context.Background())
	errCh := make(chan error, 1)
	go func() {
		errCh <- streamSvc.Sessao(sessCtx, principal, time.Now().Add(time.Hour), sink)
	}()

	esperarEvento(t, sink.ch, "lista", 5*time.Second)
	if !streamSvc.hub.ativo() {
		t.Fatal("hub deveria estar ativo com a sessão de pé")
	}

	cancel()
	select {
	case <-errCh:
	case <-time.After(2 * time.Second):
		t.Fatal("timeout esperando Sessao retornar após cancelar")
	}

	deadline := time.Now().Add(1 * time.Second)
	for streamSvc.hub.ativo() {
		if time.Now().After(deadline) {
			t.Fatal("hub deveria ficar inativo (ativo() == false) em até 1s após a última sessão cancelar")
		}
		time.Sleep(5 * time.Millisecond)
	}
}
