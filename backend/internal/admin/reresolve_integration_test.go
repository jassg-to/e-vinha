package admin_test

import (
	"context"
	"testing"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/jassg-to/e-vinha/backend/internal/admin"
	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

// Integration tests de ReresolveSessao (D6) contra o emulador Firestore.
// Compartilha newTestClient/clearCollection/clearAllP5 de
// service_integration_test.go (mesmo package admin_test).

func TestReresolveSessao_PonteiroObsoleto_CuraELastLoginAtNaoMuda(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearAllP5(t, client)
	ctx := context.Background()

	psvc := pessoas.NewService(client)
	viva, err := psvc.CreatePessoa(ctx, pessoas.Principal{PessoaID: "uid-catalogo", Roles: map[string]string{"almoco": "voluntario"}},
		pessoas.CreatePessoaPayload{Name: "Viva Reresolve Test"})
	if err != nil {
		t.Fatalf("criar viva: %v", err)
	}
	duplicada, err := psvc.CreatePessoa(ctx, pessoas.Principal{PessoaID: "uid-catalogo", Roles: map[string]string{"almoco": "voluntario"}},
		pessoas.CreatePessoaPayload{Name: "Absorvida Reresolve Test"})
	if err != nil {
		t.Fatalf("criar duplicada: %v", err)
	}
	now := time.Now().UTC()
	if _, err := client.Collection(pessoas.Collection).Doc(duplicada.ID).Update(ctx, []firestore.Update{
		{Path: "mergedInto", Value: viva.ID},
		{Path: "mergedAt", Value: now},
	}); err != nil {
		t.Fatalf("tombstoning: %v", err)
	}
	// Truncate para microssegundo: Firestore não preserva precisão de nanossegundo.
	loginAntigo := now.Add(-48 * time.Hour).Truncate(time.Microsecond)
	if _, err := client.Collection("users").Doc("uid-reresolve-preso").Set(ctx, map[string]interface{}{
		"uid": "uid-reresolve-preso", "displayName": "Preso Reresolve", "email": "preso-reresolve@example.com",
		"pessoaId": duplicada.ID, "createdAt": loginAntigo, "lastLoginAt": loginAntigo,
	}); err != nil {
		t.Fatalf("seed user preso: %v", err)
	}

	svc := admin.NewService(client)
	doc, err := svc.ReresolveSessao(ctx, "uid-reresolve-preso")
	if err != nil {
		t.Fatalf("ReresolveSessao: %v", err)
	}
	if doc.PessoaID != viva.ID {
		t.Errorf("PessoaID = %q, esperava %q (curado)", doc.PessoaID, viva.ID)
	}
	// R1-W3/D6: lastLoginAt vem do valor LIDO, nunca now — re-resolver não é logar.
	if !doc.LastLoginAt.Equal(loginAntigo) {
		t.Errorf("LastLoginAt = %v, esperava %v (não pode ser sobrescrito — é a razão do endpoint existir)", doc.LastLoginAt, loginAntigo)
	}

	userSnap, err := client.Collection("users").Doc("uid-reresolve-preso").Get(ctx)
	if err != nil {
		t.Fatalf("get user: %v", err)
	}
	if userSnap.Data()["pessoaId"] != viva.ID {
		t.Errorf("users/{uid}.pessoaId = %v, esperava %s (re-apontado)", userSnap.Data()["pessoaId"], viva.ID)
	}
	persistedLastLogin, ok := userSnap.Data()["lastLoginAt"].(time.Time)
	if !ok || !persistedLastLogin.Equal(loginAntigo) {
		t.Errorf("users/{uid}.lastLoginAt persistido = %v, esperava %v (reresolve não registra login)", userSnap.Data()["lastLoginAt"], loginAntigo)
	}
}

func TestReresolveSessao_NadaObsoleto_DevolveIdentidadeCorrenteSemEscrever(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearAllP5(t, client)
	ctx := context.Background()

	svc := admin.NewService(client)
	sync, err := svc.SyncUser(ctx, "uid-reresolve-tranquilo", "Tranquilo Reresolve", "tranquilo-reresolve@example.com", "")
	if err != nil {
		t.Fatalf("SyncUser inicial: %v", err)
	}
	auditsAntes, err := client.Collection("audit").Documents(ctx).GetAll()
	if err != nil {
		t.Fatalf("listar audit antes: %v", err)
	}
	pessoaAntes, err := client.Collection(pessoas.Collection).Doc(sync.PessoaID).Get(ctx)
	if err != nil {
		t.Fatalf("get pessoa antes: %v", err)
	}
	updatedAtAntes := pessoaAntes.Data()["updatedAt"]

	doc, err := svc.ReresolveSessao(ctx, "uid-reresolve-tranquilo")
	if err != nil {
		t.Fatalf("ReresolveSessao: %v", err)
	}
	if doc.PessoaID != sync.PessoaID {
		t.Errorf("PessoaID = %q, esperava %q (identidade corrente)", doc.PessoaID, sync.PessoaID)
	}

	auditsDepois, err := client.Collection("audit").Documents(ctx).GetAll()
	if err != nil {
		t.Fatalf("listar audit depois: %v", err)
	}
	if len(auditsDepois) != len(auditsAntes) {
		t.Errorf("audit count mudou de %d para %d — esperava zero escritas (nada obsoleto)", len(auditsAntes), len(auditsDepois))
	}
	pessoaDepois, err := client.Collection(pessoas.Collection).Doc(sync.PessoaID).Get(ctx)
	if err != nil {
		t.Fatalf("get pessoa depois: %v", err)
	}
	if pessoaDepois.Data()["updatedAt"] != updatedAtAntes {
		t.Errorf("pessoa foi escrita (updatedAt mudou) — esperava zero escritas")
	}
}

func TestReresolveSessao_UserSemPessoaId_Returns409(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearAllP5(t, client)
	ctx := context.Background()

	now := time.Now().UTC()
	if _, err := client.Collection("users").Doc("uid-reresolve-sem-pessoa").Set(ctx, map[string]interface{}{
		"uid": "uid-reresolve-sem-pessoa", "displayName": "Sem Pessoa", "email": "sempessoa@example.com",
		"createdAt": now, "lastLoginAt": now,
	}); err != nil {
		t.Fatalf("seed user: %v", err)
	}

	svc := admin.NewService(client)
	_, err := svc.ReresolveSessao(ctx, "uid-reresolve-sem-pessoa")
	if err == nil {
		t.Fatalf("esperava erro 409, veio nil")
	}
	he, ok := err.(*admin.HTTPError)
	if !ok || he.Code != 409 {
		t.Fatalf("esperava *HTTPError 409, veio %T: %v", err, err)
	}
}

func TestReresolveSessao_UserInexistente_Returns404(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearAllP5(t, client)
	ctx := context.Background()

	svc := admin.NewService(client)
	_, err := svc.ReresolveSessao(ctx, "uid-reresolve-nunca-existiu")
	if err == nil {
		t.Fatalf("esperava erro 404, veio nil")
	}
	he, ok := err.(*admin.HTTPError)
	if !ok || he.Code != 404 {
		t.Fatalf("esperava *HTTPError 404, veio %T: %v", err, err)
	}
}

// TestReresolveSessao_CadeiaSemRegistroVivo_Returns409SemCriarPessoa cobre a
// cadeia terminando em doc inexistente: 409, e — diferente de SyncUser — NÃO
// cria Pessoa nova. Criar é do caminho de login; um endpoint sem
// RequirePrincipal que cria Pessoa é superfície nova que o Analyst não pediu.
func TestReresolveSessao_CadeiaSemRegistroVivo_Returns409SemCriarPessoa(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearAllP5(t, client)
	ctx := context.Background()

	now := time.Now().UTC()
	if _, err := client.Collection("users").Doc("uid-reresolve-orfao").Set(ctx, map[string]interface{}{
		"uid": "uid-reresolve-orfao", "displayName": "Orfao Reresolve", "email": "orfao-reresolve@example.com",
		"pessoaId": "pessoa-que-nao-existe", "createdAt": now, "lastLoginAt": now,
	}); err != nil {
		t.Fatalf("seed user órfão: %v", err)
	}
	pessoasAntes, err := client.Collection(pessoas.Collection).Documents(ctx).GetAll()
	if err != nil {
		t.Fatalf("listar pessoas antes: %v", err)
	}

	svc := admin.NewService(client)
	_, err = svc.ReresolveSessao(ctx, "uid-reresolve-orfao")
	if err == nil {
		t.Fatalf("esperava erro 409, veio nil")
	}
	he, ok := err.(*admin.HTTPError)
	if !ok || he.Code != 409 {
		t.Fatalf("esperava *HTTPError 409, veio %T: %v", err, err)
	}

	pessoasDepois, err := client.Collection(pessoas.Collection).Documents(ctx).GetAll()
	if err != nil {
		t.Fatalf("listar pessoas depois: %v", err)
	}
	if len(pessoasDepois) != len(pessoasAntes) {
		t.Errorf("pessoas count mudou de %d para %d — ReresolveSessao NÃO pode criar Pessoa", len(pessoasAntes), len(pessoasDepois))
	}
}
