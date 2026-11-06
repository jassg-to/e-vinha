package admin_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/jassg-to/e-vinha/backend/internal/admin"
	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
	"github.com/jassg-to/e-vinha/backend/internal/testsupport"
)

// Integration tests that exercise Firestore transactions, batches and queries.
// These require the local Firestore emulator on localhost:8080 and skip when
// it is not reachable. Pure permission/validation tests live in service_test.go
// and run unconditionally.
//
// See .claude/conventions/testing.md §1 (regra de ouro) — unit and integration tests must stay in separate
// files; the emulator-skip pattern should never gate pure-logic tests.
//
// P5 (catalogo-pessoas-autorizacao) reescreveu este arquivo por inteiro: roles
// vive em pessoas/{id}, não em users/{uid} — SyncUser devolve *SessaoDoc,
// PatchRoles recebe pessoas.Principal + pessoaId (não mais actorUID+targetUID),
// ListUsers devolve []*PessoaUsuario agrupado.

// newTestClient connects to the Firestore emulator. Skips when unreachable.
// Shared with handler_test.go via the admin_test package.
func newTestClient(t *testing.T) *firestore.Client {
	t.Helper()
	return testsupport.NewClient(t)
}

// clearCollection deletes all documents in a collection for test isolation.
func clearCollection(t *testing.T, client *firestore.Client, col string) {
	t.Helper()
	ctx := context.Background()
	snaps, err := client.Collection(col).Documents(ctx).GetAll()
	if err != nil {
		return
	}
	for _, s := range snaps {
		s.Ref.Delete(ctx)
	}
}

// clearAllP5 limpa as coleções que toda mutação desta suíte pode tocar —
// helper porque 34c (R2-B3) exige limpar pessoas em toda fixture, não só
// users: com a proteção do último admin migrada para pessoas.Where(...), uma
// pessoa-admin residual de um teste anterior faz o 409 do último admin nunca
// disparar (falso verde).
func clearAllP5(t *testing.T, client *firestore.Client) {
	t.Helper()
	clearCollection(t, client, "users")
	clearCollection(t, client, pessoas.Collection)
	clearCollection(t, client, "audit")
}

// pr monta um Principal de teste com o pessoaId real (de um SessaoDoc já
// sincronizado) e os roles que o cenário quer simular como "efetivamente
// concedidos" — mesma disciplina do HTTP real, em que o Principal vem
// resolvido do context, nunca recomputado a partir do payload.
func pr(pessoaID, nome string, roles map[string]string) pessoas.Principal {
	return pessoas.Principal{PessoaID: pessoaID, Nome: nome, Roles: roles}
}

func TestSyncUser_FirstUserBecomesAdmin(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearAllP5(t, client)

	svc := admin.NewService(client)
	ctx := context.Background()

	doc, err := svc.SyncUser(ctx, "uid-1", "Alice", "alice@example.com", "")
	if err != nil {
		t.Fatalf("SyncUser error: %v", err)
	}
	if got := doc.Roles["gestao"]; got != "admin" {
		t.Errorf("expected roles.gestao=admin for first user, got %q", got)
	}
	if doc.PessoaID == "" {
		t.Fatalf("esperava PessoaID preenchido, veio vazio")
	}

	// users/{uid} não tem roles — só o ponteiro pessoaId (D1).
	userSnap, err := client.Collection("users").Doc("uid-1").Get(ctx)
	if err != nil {
		t.Fatalf("get raw user doc: %v", err)
	}
	userData := userSnap.Data()
	if _, ok := userData["roles"]; ok {
		t.Errorf("users/{uid} não deveria ter 'roles' (D1), veio data=%v", userData)
	}
	if userData["pessoaId"] != doc.PessoaID {
		t.Errorf("users/{uid}.pessoaId = %v, esperava %q", userData["pessoaId"], doc.PessoaID)
	}

	// pessoas/{id} tem roles.gestao=admin e o uid no array uids.
	pessoaSnap, err := client.Collection(pessoas.Collection).Doc(doc.PessoaID).Get(ctx)
	if err != nil {
		t.Fatalf("get raw pessoa doc: %v", err)
	}
	rolesMap, _ := pessoaSnap.Data()["roles"].(map[string]interface{})
	if rolesMap["gestao"] != "admin" {
		t.Errorf("pessoas/{id}.roles.gestao = %v, esperava admin", rolesMap["gestao"])
	}
}

func TestSyncUser_SubsequentUserHasEmptyRoles(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearAllP5(t, client)

	svc := admin.NewService(client)
	ctx := context.Background()

	if _, err := svc.SyncUser(ctx, "uid-admin", "Admin", "admin@example.com", ""); err != nil {
		t.Fatalf("seed admin: %v", err)
	}

	doc, err := svc.SyncUser(ctx, "uid-2", "Bob", "bob@example.com", "")
	if err != nil {
		t.Fatalf("SyncUser error: %v", err)
	}
	if len(doc.Roles) != 0 {
		t.Errorf("expected empty roles for subsequent user, got %v", doc.Roles)
	}
}

func TestSyncUser_ReturningUserUpdatesOnlyLastLoginAt(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearAllP5(t, client)

	svc := admin.NewService(client)
	ctx := context.Background()

	first, err := svc.SyncUser(ctx, "uid-1", "Alice", "alice@example.com", "")
	if err != nil {
		t.Fatalf("first SyncUser: %v", err)
	}
	time.Sleep(10 * time.Millisecond)
	second, err := svc.SyncUser(ctx, "uid-1", "Alice Changed", "alice@example.com", "")
	if err != nil {
		t.Fatalf("SyncUser error: %v", err)
	}

	if second.PessoaID != first.PessoaID {
		t.Errorf("PessoaID mudou no re-login: era %q, agora %q — cada re-login deve reusar a mesma pessoa", first.PessoaID, second.PessoaID)
	}
	if second.Roles["gestao"] != first.Roles["gestao"] {
		t.Errorf("roles.gestao changed on re-login: was %q, now %q",
			first.Roles["gestao"], second.Roles["gestao"])
	}
	if !second.LastLoginAt.After(first.LastLoginAt) {
		t.Errorf("lastLoginAt not updated")
	}
	if second.Nome != first.Nome {
		t.Errorf("nome (snapshot da Pessoa) foi trocado no re-login: era %q, agora %q — SyncUser não atualiza displayName de login existente", first.Nome, second.Nome)
	}
}

// TestSyncUser_ReturningUser_DoesNotCreateSecondPessoa cobre explicitamente o
// requisito do Step 29: dois logins concorrentes do mesmo uid inexistente (ou,
// aqui, sequenciais) não podem criar duas Pessoas — idempotência por uid
// (Architect Riscos §2).
func TestSyncUser_ReturningUser_DoesNotCreateSecondPessoa(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearAllP5(t, client)

	svc := admin.NewService(client)
	ctx := context.Background()

	for i := 0; i < 3; i++ {
		if _, err := svc.SyncUser(ctx, "uid-repetido", "Repetido", "repetido@example.com", ""); err != nil {
			t.Fatalf("SyncUser #%d: %v", i, err)
		}
	}

	snaps, err := client.Collection(pessoas.Collection).
		Where("uids", "array-contains", "uid-repetido").Documents(ctx).GetAll()
	if err != nil {
		t.Fatalf("query pessoas por uid: %v", err)
	}
	if len(snaps) != 1 {
		t.Fatalf("esperava exatamente 1 Pessoa para uid-repetido após 3 logins, veio %d", len(snaps))
	}
}

// TestSyncUser_CuraPessoaIdOrfao cobre a cura do Architect Riscos §3: um login
// existente cujo pessoaId não resolve a nenhuma Pessoa (documento apagado
// manualmente, cenário de corrupção) ganha uma Pessoa nova com roles:{} no
// próximo login — diferente do caminho de autorização, que NEGA em vez de
// curar.
func TestSyncUser_CuraPessoaIdOrfao(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearAllP5(t, client)

	ctx := context.Background()
	now := time.Now().UTC()
	if _, err := client.Collection("users").Doc("uid-orfao").Set(ctx, map[string]interface{}{
		"uid": "uid-orfao", "displayName": "Orfao", "email": "orfao@example.com",
		"pessoaId": "pessoa-inexistente", "createdAt": now, "lastLoginAt": now,
	}); err != nil {
		t.Fatalf("seed user órfão: %v", err)
	}

	svc := admin.NewService(client)
	doc, err := svc.SyncUser(ctx, "uid-orfao", "Orfao", "orfao@example.com", "")
	if err != nil {
		t.Fatalf("SyncUser (cura): %v", err)
	}
	if doc.PessoaID == "pessoa-inexistente" || doc.PessoaID == "" {
		t.Fatalf("esperava pessoaId novo e não-vazio, veio %q", doc.PessoaID)
	}
	if len(doc.Roles) != 0 {
		t.Errorf("Pessoa curada deveria nascer com roles:{}, veio %v", doc.Roles)
	}

	userSnap, err := client.Collection("users").Doc("uid-orfao").Get(ctx)
	if err != nil {
		t.Fatalf("get user pós-cura: %v", err)
	}
	if userSnap.Data()["pessoaId"] != doc.PessoaID {
		t.Errorf("users/{uid}.pessoaId não foi reapontado para a pessoa curada")
	}
}

// TestSyncUser_CuraPonteiroObsoletoParaTombstone cobre D4 (terceiro caso da
// tabela: pessoaId válido e tombstone) — o bug que a P6 fecha. resolverECurar
// segue a cadeia, re-aponta o ponteiro E garante o vínculo (D3.2), tudo na
// mesma tx, com audit (AD-002).
func TestSyncUser_CuraPonteiroObsoletoParaTombstone(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearAllP5(t, client)
	ctx := context.Background()

	psvc := pessoas.NewService(client)
	viva, err := psvc.CreatePessoa(ctx, pessoas.Principal{PessoaID: "uid-catalogo", Roles: map[string]string{"almoco": "voluntario"}},
		pessoas.CreatePessoaPayload{Name: "Viva Tombstone Test"})
	if err != nil {
		t.Fatalf("criar viva: %v", err)
	}
	duplicada, err := psvc.CreatePessoa(ctx, pessoas.Principal{PessoaID: "uid-catalogo", Roles: map[string]string{"almoco": "voluntario"}},
		pessoas.CreatePessoaPayload{Name: "Absorvida Tombstone Test"})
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
	if _, err := client.Collection("users").Doc("uid-preso").Set(ctx, map[string]interface{}{
		"uid": "uid-preso", "displayName": "Preso", "email": "preso@example.com",
		"pessoaId": duplicada.ID, "createdAt": now, "lastLoginAt": now,
	}); err != nil {
		t.Fatalf("seed user preso: %v", err)
	}
	auditsAntes, err := client.Collection("audit").Documents(ctx).GetAll()
	if err != nil {
		t.Fatalf("listar audit antes: %v", err)
	}

	svc := admin.NewService(client)
	doc, err := svc.SyncUser(ctx, "uid-preso", "Preso", "preso@example.com", "")
	if err != nil {
		t.Fatalf("SyncUser: %v", err)
	}
	if doc.PessoaID != viva.ID {
		t.Errorf("PessoaID = %q, esperava %q (canônico)", doc.PessoaID, viva.ID)
	}

	userSnap, err := client.Collection("users").Doc("uid-preso").Get(ctx)
	if err != nil {
		t.Fatalf("get user: %v", err)
	}
	if userSnap.Data()["pessoaId"] != viva.ID {
		t.Errorf("users/uid-preso.pessoaId = %v, esperava %s (re-apontado)", userSnap.Data()["pessoaId"], viva.ID)
	}
	if userSnap.Data()["lastLoginAt"] == nil {
		t.Errorf("lastLoginAt não foi carimbado")
	}

	vivaSnap, err := client.Collection(pessoas.Collection).Doc(viva.ID).Get(ctx)
	if err != nil {
		t.Fatalf("get viva: %v", err)
	}
	uids, _ := vivaSnap.Data()["uids"].([]interface{})
	found := false
	for _, u := range uids {
		if u == "uid-preso" {
			found = true
		}
	}
	if !found {
		t.Errorf("pessoas/%s.uids = %v, esperava conter uid-preso (vínculo garantido)", viva.ID, uids)
	}

	auditsDepois, err := client.Collection("audit").Documents(ctx).GetAll()
	if err != nil {
		t.Fatalf("listar audit depois: %v", err)
	}
	if len(auditsDepois) != len(auditsAntes)+1 {
		t.Errorf("audit count = %d, esperava %d (+1 da cura, mesma tx — AD-002)", len(auditsDepois), len(auditsAntes)+1)
	}
}

// TestSyncUser_PonteiroCorretoMasUidForaDeUids cobre o edge case do Analyst:
// ponteiro certo + login fora de pessoas/{id}.uids — o backend autorizaria
// normalmente mas o SPA não consegue ler (rule exige uid in uids). Só o
// vínculo é consertado, o ponteiro já estava certo.
func TestSyncUser_PonteiroCorretoMasUidForaDeUids(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearAllP5(t, client)
	ctx := context.Background()

	psvc := pessoas.NewService(client)
	viva, err := psvc.CreatePessoa(ctx, pessoas.Principal{PessoaID: "uid-catalogo", Roles: map[string]string{"almoco": "voluntario"}},
		pessoas.CreatePessoaPayload{Name: "Viva Vinculo Test"})
	if err != nil {
		t.Fatalf("criar viva: %v", err)
	}
	now := time.Now().UTC()
	if _, err := client.Collection("users").Doc("uid-sem-vinculo").Set(ctx, map[string]interface{}{
		"uid": "uid-sem-vinculo", "displayName": "Sem Vinculo", "email": "semvinculo@example.com",
		"pessoaId": viva.ID, "createdAt": now, "lastLoginAt": now,
	}); err != nil {
		t.Fatalf("seed user: %v", err)
	}

	svc := admin.NewService(client)
	doc, err := svc.SyncUser(ctx, "uid-sem-vinculo", "Sem Vinculo", "semvinculo@example.com", "")
	if err != nil {
		t.Fatalf("SyncUser: %v", err)
	}
	if doc.PessoaID != viva.ID {
		t.Errorf("PessoaID = %q, esperava %q (ponteiro já estava certo)", doc.PessoaID, viva.ID)
	}

	vivaSnap, err := client.Collection(pessoas.Collection).Doc(viva.ID).Get(ctx)
	if err != nil {
		t.Fatalf("get viva: %v", err)
	}
	uids, _ := vivaSnap.Data()["uids"].([]interface{})
	found := false
	for _, u := range uids {
		if u == "uid-sem-vinculo" {
			found = true
		}
	}
	if !found {
		t.Errorf("pessoas/%s.uids = %v, esperava conter uid-sem-vinculo (vínculo consertado)", viva.ID, uids)
	}
}

// TestSyncUser_NadaObsoleto_NenhumAuditNovo cobre o caso comum (D3): ponteiro
// correto e vínculo presente → resolverECurar não escreve nada, zero audit —
// "rodada que não escreve não audita" também vale para o caminho de login.
func TestSyncUser_NadaObsoleto_NenhumAuditNovo(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearAllP5(t, client)
	ctx := context.Background()

	svc := admin.NewService(client)
	ctx2 := context.Background()
	// Primeiro SyncUser cria a Pessoa E o vínculo — idempotente por uid.
	if _, err := svc.SyncUser(ctx2, "uid-tranquilo", "Tranquilo", "tranquilo@example.com", ""); err != nil {
		t.Fatalf("primeiro SyncUser: %v", err)
	}
	auditsAntes, err := client.Collection("audit").Documents(ctx).GetAll()
	if err != nil {
		t.Fatalf("listar audit antes: %v", err)
	}

	// Segundo SyncUser (login de retorno): ponteiro e vínculo já corretos.
	if _, err := svc.SyncUser(ctx2, "uid-tranquilo", "Tranquilo", "tranquilo@example.com", ""); err != nil {
		t.Fatalf("segundo SyncUser: %v", err)
	}

	auditsDepois, err := client.Collection("audit").Documents(ctx).GetAll()
	if err != nil {
		t.Fatalf("listar audit depois: %v", err)
	}
	if len(auditsDepois) != len(auditsAntes) {
		t.Errorf("audit count mudou de %d para %d — esperava nenhuma escrita nova (nada obsoleto)", len(auditsAntes), len(auditsDepois))
	}
}

// TestSyncUser_CuraRestauraContagemDeUltimoAdmin cobre R2-W4: uma
// pessoa-admin cujo único login estava preso num tombstone volta a contar
// como admin com login vivo depois do SyncUser, e DesvincularLogin passa a
// rejeitar corretamente com 409.
//
// O mecanismo é o conserto do VÍNCULO (D3.2), não o do PONTEIRO (D3.1) — a
// contagem de vinculo_service.go:139-160 consulta pessoas por
// roles.gestao=="admin" + len(uids)>0 + mergedInto=="" e NUNCA lê
// users/{uid}.pessoaId. O cenário nasce com pessoas/{admin}.uids VAZIO de
// propósito: só a união que o SyncUser faz pode levar len(uids) a 1. Se o
// SyncUser corrigisse só o ponteiro (D3.1) sem unir o uid (D3.2), esta
// asserção falharia (200 em vez de 409) — é o que prova que o teste pega
// regressão do D3.2 especificamente, não só do D3.1.
func TestSyncUser_CuraRestauraContagemDeUltimoAdmin(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearAllP5(t, client)
	ctx := context.Background()

	adminRef := client.Collection(pessoas.Collection).NewDoc()
	now := time.Now().UTC()
	if _, err := adminRef.Set(ctx, map[string]interface{}{
		"name": "Admin Unica", "nameFold": "admin unica", "contact": "", "phoneKey": "",
		"nicknames": []string{}, "uids": []string{}, // vazio DE PROPÓSITO (R2-W4)
		"roles":     map[string]string{"gestao": "admin"},
		"createdAt": now, "createdBy": adminRef.ID, "updatedAt": now,
		"mergedInto": "", "mergedAt": nil,
	}); err != nil {
		t.Fatalf("seed admin-unica: %v", err)
	}
	tombstoneRef := client.Collection(pessoas.Collection).NewDoc()
	if _, err := tombstoneRef.Set(ctx, map[string]interface{}{
		"name": "Admin Tombstone", "nameFold": "admin tombstone", "contact": "", "phoneKey": "",
		"nicknames": []string{}, "uids": []string{}, "roles": map[string]string{},
		"createdAt": now, "createdBy": tombstoneRef.ID, "updatedAt": now,
		"mergedInto": adminRef.ID, "mergedAt": now,
	}); err != nil {
		t.Fatalf("seed tombstone: %v", err)
	}
	if _, err := client.Collection("users").Doc("uid-admin-preso").Set(ctx, map[string]interface{}{
		"uid": "uid-admin-preso", "displayName": "Admin Preso", "email": "adminpreso@example.com",
		"pessoaId": tombstoneRef.ID, "createdAt": now, "lastLoginAt": now,
	}); err != nil {
		t.Fatalf("seed user preso: %v", err)
	}

	svc := admin.NewService(client)

	// Pré-cura: DesvincularLogin ainda opera sobre o ponteiro obsoleto
	// (tombstone com roles:{}) — não é o cenário sob teste, só documenta o
	// estado de partida.

	if _, err := svc.SyncUser(ctx, "uid-admin-preso", "Admin Preso", "adminpreso@example.com", ""); err != nil {
		t.Fatalf("SyncUser (cura): %v", err)
	}

	adminSnap, err := client.Collection(pessoas.Collection).Doc(adminRef.ID).Get(ctx)
	if err != nil {
		t.Fatalf("get admin-unica pós-cura: %v", err)
	}
	uids, _ := adminSnap.Data()["uids"].([]interface{})
	if len(uids) != 1 || uids[0] != "uid-admin-preso" {
		t.Fatalf("pessoas/%s.uids = %v, esperava [uid-admin-preso] (D3.2)", adminRef.ID, uids)
	}

	_, err = svc.DesvincularLogin(ctx, pr(adminRef.ID, "Admin Unica", map[string]string{"gestao": "admin"}), "uid-admin-preso")
	if err == nil {
		t.Fatalf("DesvincularLogin: esperava 409 (último admin), veio nil (sucesso)")
	}
	he, ok := err.(*admin.HTTPError)
	if !ok || he.Code != 409 {
		t.Fatalf("esperava *HTTPError 409, veio %T: %v", err, err)
	}
}

func TestListUsers_AdminCanList(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearAllP5(t, client)

	svc := admin.NewService(client)
	ctx := context.Background()
	svc.SyncUser(ctx, "uid-1", "Alice", "alice@example.com", "")

	users, err := svc.ListUsers(ctx, map[string]string{"gestao": "admin"})
	if err != nil {
		t.Fatalf("ListUsers error: %v", err)
	}
	if len(users) == 0 {
		t.Error("expected at least one user")
	}
	if len(users) > 0 && len(users[0].Logins) == 0 {
		t.Errorf("esperava ao menos 1 login agrupado na pessoa, veio %+v", users[0])
	}
}

func TestListUsers_DelegadorCanList(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearAllP5(t, client)

	svc := admin.NewService(client)
	ctx := context.Background()
	svc.SyncUser(ctx, "uid-1", "Alice", "alice@example.com", "")

	users, err := svc.ListUsers(ctx, map[string]string{"gestao": "delegador"})
	if err != nil {
		t.Fatalf("ListUsers error: %v", err)
	}
	if len(users) == 0 {
		t.Error("expected at least one user")
	}
}

// TestListUsers_PessoaSemLoginNaoAparece cobre o recorte de listarPessoasUsuario
// (D6, realtime-painel-admin): agora que a leitura busca só as pessoas
// apontadas por algum users/{uid}.pessoaId (em vez do catálogo inteiro), uma
// Pessoa sem login vinculado precisa continuar de fora — mesma semântica de
// antes, com o caminho de leitura diferente.
func TestListUsers_PessoaSemLoginNaoAparece(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearAllP5(t, client)

	svc := admin.NewService(client)
	psvc := pessoas.NewService(client)
	ctx := context.Background()

	doc, err := svc.SyncUser(ctx, "uid-com-login", "Com Login", "comlogin@example.com", "")
	if err != nil {
		t.Fatalf("seed com login: %v", err)
	}
	semLogin, err := psvc.CreatePessoa(ctx, pessoas.Principal{PessoaID: doc.PessoaID, Roles: map[string]string{"gestao": "admin"}},
		pessoas.CreatePessoaPayload{Name: "Sem Login Nenhum"})
	if err != nil {
		t.Fatalf("criar pessoa sem login: %v", err)
	}

	users, err := svc.ListUsers(ctx, map[string]string{"gestao": "admin"})
	if err != nil {
		t.Fatalf("ListUsers error: %v", err)
	}
	for _, u := range users {
		if u.PessoaID == semLogin.ID {
			t.Errorf("pessoa sem login (%s) apareceu na lista de usuários", semLogin.ID)
		}
	}
}

// TestListUsers_TombstoneNaoAparece: pessoa com login mas mergedInto
// preenchido (tombstone) continua fora, mesmo lendo por refs em vez do
// catálogo inteiro (D6).
func TestListUsers_TombstoneNaoAparece(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearAllP5(t, client)

	svc := admin.NewService(client)
	ctx := context.Background()

	doc, err := svc.SyncUser(ctx, "uid-tombstone-alvo", "Vai Sumir", "vaisumir@example.com", "")
	if err != nil {
		t.Fatalf("seed pessoa: %v", err)
	}
	now := time.Now().UTC()
	if _, err := client.Collection(pessoas.Collection).Doc(doc.PessoaID).Update(ctx, []firestore.Update{
		{Path: "mergedInto", Value: "outra-pessoa"},
		{Path: "mergedAt", Value: now},
	}); err != nil {
		t.Fatalf("tombstoning: %v", err)
	}

	users, err := svc.ListUsers(ctx, map[string]string{"gestao": "admin"})
	if err != nil {
		t.Fatalf("ListUsers error: %v", err)
	}
	for _, u := range users {
		if u.PessoaID == doc.PessoaID {
			t.Errorf("pessoa tombstoneada (%s) apareceu na lista de usuários", doc.PessoaID)
		}
	}
}

// TestListUsers_PonteiroParaDocInexistenteIgnorado: users/{uid}.pessoaId
// apontando para um documento que não existe (mais) em pessoas não deve
// quebrar ListUsers nem entrar na lista — snap.Exists() == false é pulado
// silenciosamente (D6), diferente de erro.
func TestListUsers_PonteiroParaDocInexistenteIgnorado(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearAllP5(t, client)

	ctx := context.Background()
	now := time.Now().UTC()
	if _, err := client.Collection("users").Doc("uid-pessoa-fantasma").Set(ctx, map[string]interface{}{
		"uid": "uid-pessoa-fantasma", "displayName": "Fantasma", "email": "fantasma@example.com",
		"pessoaId": "pessoa-que-nao-existe", "createdAt": now, "lastLoginAt": now,
	}); err != nil {
		t.Fatalf("seed user com pessoaId inexistente: %v", err)
	}

	svc := admin.NewService(client)
	users, err := svc.ListUsers(ctx, map[string]string{"gestao": "admin"})
	if err != nil {
		t.Fatalf("ListUsers não deveria falhar com ponteiro para doc inexistente: %v", err)
	}
	for _, u := range users {
		if u.PessoaID == "pessoa-que-nao-existe" {
			t.Errorf("pessoa inexistente apareceu na lista")
		}
	}
}

// TestListUsers_VersaoPositivaEmTodaLinha cobre D10: toda linha devolvida
// carrega versao > 0 (UpdateTime do doc em µs Unix).
func TestListUsers_VersaoPositivaEmTodaLinha(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearAllP5(t, client)

	svc := admin.NewService(client)
	ctx := context.Background()
	if _, err := svc.SyncUser(ctx, "uid-versao", "Com Versao", "versao@example.com", ""); err != nil {
		t.Fatalf("seed: %v", err)
	}

	users, err := svc.ListUsers(ctx, map[string]string{"gestao": "admin"})
	if err != nil {
		t.Fatalf("ListUsers error: %v", err)
	}
	if len(users) == 0 {
		t.Fatal("esperava ao menos 1 usuário")
	}
	for _, u := range users {
		if u.Versao <= 0 {
			t.Errorf("pessoa %s: versao = %d, esperava > 0", u.PessoaID, u.Versao)
		}
	}
}

// TestPatchRoles_VersaoSobeERespostaCarregaVersaoNova cobre D10: depois de um
// PatchRoles, a versao da linha aumenta (o UpdateTime do doc avançou), e a
// própria resposta de PatchRoles já vem com a versao nova (lida pós-commit).
func TestPatchRoles_VersaoSobeERespostaCarregaVersaoNova(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearAllP5(t, client)

	svc := admin.NewService(client)
	ctx := context.Background()

	admDoc, err := svc.SyncUser(ctx, "uid-admin-versao", "Admin", "admin-versao@example.com", "")
	if err != nil {
		t.Fatalf("seed admin: %v", err)
	}
	targetDoc, err := svc.SyncUser(ctx, "uid-target-versao", "Target", "target-versao@example.com", "")
	if err != nil {
		t.Fatalf("seed target: %v", err)
	}

	usersAntes, err := svc.ListUsers(ctx, map[string]string{"gestao": "admin"})
	if err != nil {
		t.Fatalf("ListUsers antes: %v", err)
	}
	var versaoAntes int64
	for _, u := range usersAntes {
		if u.PessoaID == targetDoc.PessoaID {
			versaoAntes = u.Versao
		}
	}
	if versaoAntes <= 0 {
		t.Fatalf("esperava versao > 0 antes do patch, veio %d", versaoAntes)
	}

	time.Sleep(10 * time.Millisecond)
	patched, err := svc.PatchRoles(ctx, pr(admDoc.PessoaID, admDoc.Nome, map[string]string{"gestao": "admin"}), targetDoc.PessoaID,
		admin.RolesPayload{Membros: json.RawMessage(`"voluntario"`)})
	if err != nil {
		t.Fatalf("PatchRoles: %v", err)
	}
	if patched.Versao <= versaoAntes {
		t.Errorf("resposta do PatchRoles: versao = %d, esperava > %d (versao antes do patch)", patched.Versao, versaoAntes)
	}

	usersDepois, err := svc.ListUsers(ctx, map[string]string{"gestao": "admin"})
	if err != nil {
		t.Fatalf("ListUsers depois: %v", err)
	}
	var versaoDepois int64
	for _, u := range usersDepois {
		if u.PessoaID == targetDoc.PessoaID {
			versaoDepois = u.Versao
		}
	}
	if versaoDepois <= versaoAntes {
		t.Errorf("versao na lista após PatchRoles = %d, esperava > %d", versaoDepois, versaoAntes)
	}
	if versaoDepois != patched.Versao {
		t.Errorf("versao da lista (%d) diverge da resposta do PatchRoles (%d)", versaoDepois, patched.Versao)
	}
}

func TestPatchRoles_LastAdminConflict_OnGestaoDemote(t *testing.T) {
	t.Run("remove gestao when sole admin", func(t *testing.T) {
		client := newTestClient(t)
		defer client.Close()
		clearAllP5(t, client)

		svc := admin.NewService(client)
		ctx := context.Background()

		doc, err := svc.SyncUser(ctx, "uid-admin", "Admin", "admin@example.com", "")
		if err != nil {
			t.Fatalf("seed admin: %v", err)
		}

		_, err = svc.PatchRoles(ctx, pr(doc.PessoaID, doc.Nome, map[string]string{"gestao": "admin"}), doc.PessoaID,
			admin.RolesPayload{Gestao: json.RawMessage(`null`)})
		if err == nil {
			t.Fatal("expected conflict error")
		}
		he, ok := err.(*admin.HTTPError)
		if !ok || he.Code != 409 {
			t.Errorf("expected 409, got %v", err)
		}
	})

	t.Run("downgrade gestao to delegador when sole admin", func(t *testing.T) {
		client := newTestClient(t)
		defer client.Close()
		clearAllP5(t, client)

		svc := admin.NewService(client)
		ctx := context.Background()

		doc, err := svc.SyncUser(ctx, "uid-admin", "Admin", "admin@example.com", "")
		if err != nil {
			t.Fatalf("seed admin: %v", err)
		}

		_, err = svc.PatchRoles(ctx, pr(doc.PessoaID, doc.Nome, map[string]string{"gestao": "admin"}), doc.PessoaID,
			admin.RolesPayload{Gestao: json.RawMessage(`"delegador"`)})
		if err == nil {
			t.Fatal("expected conflict error")
		}
		he, ok := err.(*admin.HTTPError)
		if !ok || he.Code != 409 {
			t.Errorf("expected 409, got %v", err)
		}
	})
}

// TestPatchRoles_LastAdminConflict_CountsPessoasNotLogins — D7/BR-ACL-010: dois
// logins vinculados à mesma pessoa-admin contam como UM admin. Vincula um
// segundo uid à pessoa-admin diretamente no Firestore (sem depender do fluxo
// de vínculo, que é o Step 11/31) e confirma que a proteção do último admin
// ainda dispara — a contagem é de pessoas com len(uids) > 0, não de
// documentos users.
func TestPatchRoles_LastAdminConflict_CountsPessoasNotLogins(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearAllP5(t, client)

	svc := admin.NewService(client)
	ctx := context.Background()

	doc, err := svc.SyncUser(ctx, "uid-admin-1", "Admin", "admin@example.com", "")
	if err != nil {
		t.Fatalf("seed admin: %v", err)
	}
	// Segundo login da MESMA pessoa — vínculo direto no Firestore.
	now := time.Now().UTC()
	if _, err := client.Collection("users").Doc("uid-admin-2").Set(ctx, map[string]interface{}{
		"uid": "uid-admin-2", "displayName": "Admin", "email": "admin2@example.com",
		"pessoaId": doc.PessoaID, "createdAt": now, "lastLoginAt": now,
	}); err != nil {
		t.Fatalf("seed segundo login: %v", err)
	}
	if _, err := client.Collection(pessoas.Collection).Doc(doc.PessoaID).Update(ctx, []firestore.Update{
		{Path: "uids", Value: []string{"uid-admin-1", "uid-admin-2"}},
	}); err != nil {
		t.Fatalf("semear uids: %v", err)
	}

	_, err = svc.PatchRoles(ctx, pr(doc.PessoaID, doc.Nome, map[string]string{"gestao": "admin"}), doc.PessoaID,
		admin.RolesPayload{Gestao: json.RawMessage(`null`)})
	if err == nil {
		t.Fatal("esperava 409 (única pessoa-admin, apesar de 2 logins)")
	}
	he, ok := err.(*admin.HTTPError)
	if !ok || he.Code != 409 {
		t.Errorf("esperava 409, veio %v", err)
	}
}

// TestPatchRoles_LastAdminConflict_IgnoraAdminSemLogin cobre a SEGUNDA metade
// do D7: a contagem exige `len(uids) > 0`, não só `gestao == "admin"`. Uma
// pessoa-admin sem nenhum uid vinculado (sobra de um desvínculo) não é um
// admin utilizável — ninguém consegue logar como ela. Contá-la deixaria o
// sistema adminless com a proteção "satisfeita", que é o risco #4 do Architect.
//
// Sem o filtro `len(other.uids) == 0` este teste passa a não acusar nada: a
// pessoa órfã vira otherAdmins=1 e o 409 nunca dispara.
func TestPatchRoles_LastAdminConflict_IgnoraAdminSemLogin(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearAllP5(t, client)

	svc := admin.NewService(client)
	ctx := context.Background()

	// Único admin COM login.
	doc, err := svc.SyncUser(ctx, "uid-admin-1", "Admin", "admin@example.com", "")
	if err != nil {
		t.Fatalf("seed admin: %v", err)
	}

	// Pessoa-admin ÓRFÃ: gestao=admin, mas uids vazio — ninguém loga como ela.
	now := time.Now().UTC()
	if _, err := client.Collection(pessoas.Collection).Doc("pessoa-admin-sem-login").Set(ctx, map[string]interface{}{
		"name":      "Admin Sem Login",
		"nameFold":  "admin sem login",
		"contact":   "",
		"phoneKey":  "",
		"uids":      []string{},
		"roles":     map[string]string{"gestao": "admin"},
		"createdAt": now,
		"createdBy": "seed",
		"updatedAt": now,
	}); err != nil {
		t.Fatalf("seed pessoa-admin órfã: %v", err)
	}

	// Rebaixar o admin com login deve dar 409: a órfã não conta.
	_, err = svc.PatchRoles(ctx, pr(doc.PessoaID, doc.Nome, map[string]string{"gestao": "admin"}), doc.PessoaID,
		admin.RolesPayload{Gestao: json.RawMessage(`null`)})
	if err == nil {
		t.Fatal("esperava 409 — a pessoa-admin sem uids não é um admin utilizável (D7)")
	}
	he, ok := err.(*admin.HTTPError)
	if !ok || he.Code != 409 {
		t.Errorf("esperava 409, veio %v", err)
	}

	// Contraprova: dar um login à órfã a torna um admin real, e aí o
	// rebaixamento passa. Garante que o teste acima falha pelo motivo certo
	// (não por qualquer 409 acidental).
	if _, err := client.Collection(pessoas.Collection).Doc("pessoa-admin-sem-login").Update(ctx, []firestore.Update{
		{Path: "uids", Value: []string{"uid-outro-admin"}},
	}); err != nil {
		t.Fatalf("dar login à órfã: %v", err)
	}
	if _, err := svc.PatchRoles(ctx, pr(doc.PessoaID, doc.Nome, map[string]string{"gestao": "admin"}), doc.PessoaID,
		admin.RolesPayload{Gestao: json.RawMessage(`null`)}); err != nil {
		t.Errorf("com um segundo admin COM login, o rebaixamento deveria passar: %v", err)
	}
}

// TestPatchRoles_ChangeVisibleToBothLogins — D1: papéis pertencem à pessoa;
// mudar uma vez vale para todos os logins vinculados. Estrutural (mesmo
// documento), então basta confirmar que a leitura por QUALQUER um dos dois
// uids resolve ao mesmo pessoas/{id}.roles pós-PatchRoles.
func TestPatchRoles_ChangeVisibleToBothLogins(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearAllP5(t, client)

	svc := admin.NewService(client)
	psvc := pessoas.NewService(client)
	ctx := context.Background()

	admDoc, err := svc.SyncUser(ctx, "uid-admin-x", "Admin", "adminx@example.com", "")
	if err != nil {
		t.Fatalf("seed admin: %v", err)
	}
	target, err := svc.SyncUser(ctx, "uid-alvo-1", "Alvo", "alvo@example.com", "")
	if err != nil {
		t.Fatalf("seed alvo: %v", err)
	}
	// Segundo login da MESMA pessoa-alvo.
	now := time.Now().UTC()
	if _, err := client.Collection("users").Doc("uid-alvo-2").Set(ctx, map[string]interface{}{
		"uid": "uid-alvo-2", "displayName": "Alvo", "email": "alvo2@example.com",
		"pessoaId": target.PessoaID, "createdAt": now, "lastLoginAt": now,
	}); err != nil {
		t.Fatalf("seed segundo login do alvo: %v", err)
	}

	if _, err := svc.PatchRoles(ctx, pr(admDoc.PessoaID, admDoc.Nome, map[string]string{"gestao": "admin"}), target.PessoaID,
		admin.RolesPayload{Almoco: json.RawMessage(`"voluntario"`)}); err != nil {
		t.Fatalf("PatchRoles: %v", err)
	}

	// Resolver o Principal por CADA login e confirmar que os dois veem o
	// mesmo roles.almoco — a garantia é estrutural (um documento), não
	// depende de qual uid perguntou.
	for _, uid := range []string{"uid-alvo-1", "uid-alvo-2"} {
		resolved, err := psvc.ResolvePrincipal(ctx, uid)
		if err != nil {
			t.Fatalf("ResolvePrincipal(%s): %v", uid, err)
		}
		if resolved.Roles["almoco"] != "voluntario" {
			t.Errorf("login %s: roles.almoco = %q, esperava voluntario (mudança deveria valer para os dois logins)", uid, resolved.Roles["almoco"])
		}
	}
}

func TestPatchRoles_DelegadorSelfDemote_HappyPath(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearAllP5(t, client)

	svc := admin.NewService(client)
	ctx := context.Background()

	// Seed admin + second user.
	admDoc, err := svc.SyncUser(ctx, "uid-admin", "Admin", "admin@example.com", "")
	if err != nil {
		t.Fatalf("seed admin: %v", err)
	}
	delegDoc, err := svc.SyncUser(ctx, "uid-deleg", "Deleg", "deleg@example.com", "")
	if err != nil {
		t.Fatalf("seed deleg: %v", err)
	}

	// Promote second user to delegador via admin caller.
	if _, err := svc.PatchRoles(ctx, pr(admDoc.PessoaID, admDoc.Nome, map[string]string{"gestao": "admin"}), delegDoc.PessoaID,
		admin.RolesPayload{Gestao: json.RawMessage(`"delegador"`)}); err != nil {
		t.Fatalf("promote to delegador: %v", err)
	}

	// Delegador self-demotes (sets own gestao to null).
	doc, err := svc.PatchRoles(ctx, pr(delegDoc.PessoaID, delegDoc.Nome, map[string]string{"gestao": "delegador"}), delegDoc.PessoaID,
		admin.RolesPayload{Gestao: json.RawMessage(`null`)})
	if err != nil {
		t.Fatalf("self-demote PatchRoles error: %v", err)
	}
	if _, ok := doc.Roles["gestao"]; ok {
		t.Errorf("expected roles.gestao removed, got %v", doc.Roles)
	}

	// Verify audit entry was written with the expected action string.
	entries, err := svc.GetAudit(ctx,
		map[string]string{"gestao": "admin"}, "", delegDoc.PessoaID)
	if err != nil {
		t.Fatalf("GetAudit error: %v", err)
	}
	found := false
	for _, e := range entries {
		if e.Action == "roles.gestao: delegador → null" {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("expected audit entry 'roles.gestao: delegador → null', got %+v", entries)
	}
}

// TestPatchRoles_DelegadorBarradoEmGestao confirma BR-ACL-012: um delegador
// NÃO pode alterar roles.gestao de outra pessoa — 403, mesmo que o delegador
// tenha outros papéis. Cobertura explícita pedida pelo Step 30.
func TestPatchRoles_DelegadorBarradoEmGestao(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearAllP5(t, client)

	svc := admin.NewService(client)
	ctx := context.Background()

	delegDoc, err := svc.SyncUser(ctx, "uid-deleg-2", "Deleg", "deleg2@example.com", "")
	if err != nil {
		t.Fatalf("seed deleg: %v", err)
	}
	targetDoc, err := svc.SyncUser(ctx, "uid-alvo-gestao", "Alvo", "alvogestao@example.com", "")
	if err != nil {
		t.Fatalf("seed alvo: %v", err)
	}

	_, err = svc.PatchRoles(ctx, pr(delegDoc.PessoaID, delegDoc.Nome, map[string]string{"gestao": "delegador"}), targetDoc.PessoaID,
		admin.RolesPayload{Gestao: json.RawMessage(`"admin"`)})
	if err == nil {
		t.Fatal("esperava 403 — delegador não pode mutar roles.gestao de terceiros")
	}
	he, ok := err.(*admin.HTTPError)
	if !ok || he.Code != 403 {
		t.Errorf("esperava 403, veio %v", err)
	}
}

// TestPatchRoles_MembrosOnly_AppliesAndAudits é o teste de regressão do
// Round 2 B1 (CriticReview.md): antes do fix, o guard de early-return
// (`!gestaoPresent && !almocoPresent && !atendimentoPresent`) não incluía
// `!membrosPresent` — um PATCH contendo SÓ `membros` (exatamente o payload
// que o UserRoleControl envia via onMembrosChange) virava 200 no-op e a
// atribuição era descartada em silêncio, sem erro visível. Este teste falha
// se o guard regredir.
func TestPatchRoles_MembrosOnly_AppliesAndAudits(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearAllP5(t, client)

	svc := admin.NewService(client)
	ctx := context.Background()

	admDoc, err := svc.SyncUser(ctx, "uid-admin-membros", "Admin", "admin-membros@example.com", "")
	if err != nil {
		t.Fatalf("seed admin: %v", err)
	}
	targetDoc, err := svc.SyncUser(ctx, "uid-target-membros", "Target", "target-membros@example.com", "")
	if err != nil {
		t.Fatalf("seed target: %v", err)
	}

	doc, err := svc.PatchRoles(ctx, pr(admDoc.PessoaID, admDoc.Nome, map[string]string{"gestao": "admin"}), targetDoc.PessoaID,
		admin.RolesPayload{Membros: json.RawMessage(`"secretario"`)})
	if err != nil {
		t.Fatalf("PatchRoles (só membros): %v", err)
	}
	if doc.Roles["membros"] != "secretario" {
		t.Fatalf("esperava roles.membros=secretario aplicado, veio %v (bug do guard de early-return voltou — Round 2 B1)", doc.Roles)
	}

	entries, err := svc.GetAudit(ctx, map[string]string{"gestao": "admin"}, "", targetDoc.PessoaID)
	if err != nil {
		t.Fatalf("GetAudit error: %v", err)
	}
	found := false
	for _, e := range entries {
		if e.Action == "roles.membros: null → secretario" {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("esperava audit 'roles.membros: null → secretario', veio %+v", entries)
	}
}

// TestPatchRoles_DelegadorWithMembros_CanAssign confirma que BR-ACL-011
// (delegador só atribui o que possui) vale sem exceção para roles.membros —
// mesma regra de almoco/atendimento, sem código especial (Architect Riscos §6).
func TestPatchRoles_DelegadorWithMembros_CanAssign(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearAllP5(t, client)

	svc := admin.NewService(client)
	ctx := context.Background()

	delegDoc, err := svc.SyncUser(ctx, "uid-admin-dm", "Admin", "admin-dm@example.com", "")
	if err != nil {
		t.Fatalf("seed deleg: %v", err)
	}
	targetDoc, err := svc.SyncUser(ctx, "uid-target-dm", "Target", "target-dm@example.com", "")
	if err != nil {
		t.Fatalf("seed target: %v", err)
	}

	doc, err := svc.PatchRoles(ctx, pr(delegDoc.PessoaID, delegDoc.Nome, map[string]string{"gestao": "admin", "membros": "secretario"}), targetDoc.PessoaID,
		admin.RolesPayload{Membros: json.RawMessage(`"voluntario"`)})
	if err != nil {
		t.Fatalf("PatchRoles (delegador com membros): %v", err)
	}
	if doc.Roles["membros"] != "voluntario" {
		t.Errorf("esperava roles.membros=voluntario, veio %v", doc.Roles)
	}
}

func TestGetAudit_AdminCanList(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "audit")

	svc := admin.NewService(client)
	ctx := context.Background()

	entries, err := svc.GetAudit(ctx, map[string]string{"gestao": "admin"}, "", "")
	if err != nil {
		t.Fatalf("GetAudit error: %v", err)
	}
	_ = entries
}

// TestGetAudit_FiltraPorActorPessoaID prova que o filtro por autor de fato
// FILTRA. É a consulta que a tela de auditoria emite (Step 50) e a razão de o
// composto actorPessoaId+timestamp existir (Step 25c) — e era o único caminho
// do GetAudit sem nenhuma rede de regressão.
//
// Sem este teste o ramo do filtro pode ser desligado por inteiro
// (`if actorPessoaID != ""` → `if false`) sem que nada no pacote fique
// vermelho: todos os outros GetAudit da suíte passam "" nesse parâmetro, e o
// e2e assere só sobre a query string que SAI, nunca sobre o conjunto que
// volta. Um erro no nome do campo — `actorPessoaId` → `actorUid`, justamente o
// rename do D8 — devolveria a coleção inteira para qualquer autor escolhido,
// com todos os sensores verdes.
//
// Os audits vêm do write path REAL (PatchRoles), não semeados à mão: assim o
// nome gravado e o nome consultado têm de coincidir de verdade. Um teste com
// documentos semeados casaria com o próprio seed e não provaria nada (R2-N16).
func TestGetAudit_FiltraPorActorPessoaID(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearAllP5(t, client)

	svc := admin.NewService(client)
	ctx := context.Background()
	adminRoles := map[string]string{"gestao": "admin"}

	// Dois admins distintos — sem dois autores não há o que separar.
	admA, err := svc.SyncUser(ctx, "uid-audit-a", "Admin A", "audita@example.com", "")
	if err != nil {
		t.Fatalf("seed admin A: %v", err)
	}
	admB, err := svc.SyncUser(ctx, "uid-audit-b", "Admin B", "auditb@example.com", "")
	if err != nil {
		t.Fatalf("seed admin B: %v", err)
	}
	alvo, err := svc.SyncUser(ctx, "uid-audit-alvo", "Alvo", "alvo@example.com", "")
	if err != nil {
		t.Fatalf("seed alvo: %v", err)
	}
	prA := pr(admA.PessoaID, admA.Nome, adminRoles)

	// A promove B a admin — 1º audit de A.
	if _, err := svc.PatchRoles(ctx, prA, admB.PessoaID,
		admin.RolesPayload{Gestao: json.RawMessage(`"admin"`)}); err != nil {
		t.Fatalf("A promove B: %v", err)
	}
	prB := pr(admB.PessoaID, admB.Nome, adminRoles)

	// A mexe no alvo — 2º audit de A.
	if _, err := svc.PatchRoles(ctx, prA, alvo.PessoaID,
		admin.RolesPayload{Membros: json.RawMessage(`"voluntario"`)}); err != nil {
		t.Fatalf("A patcheia alvo: %v", err)
	}
	// B mexe no alvo — único audit de B.
	if _, err := svc.PatchRoles(ctx, prB, alvo.PessoaID,
		admin.RolesPayload{Atendimento: json.RawMessage(`"voluntario"`)}); err != nil {
		t.Fatalf("B patcheia alvo: %v", err)
	}

	todos, err := svc.GetAudit(ctx, adminRoles, "", "")
	if err != nil {
		t.Fatalf("GetAudit sem filtro: %v", err)
	}
	if len(todos) != 3 {
		t.Fatalf("esperava 3 audits no total (2 de A, 1 de B), veio %d", len(todos))
	}

	// O filtro por B devolve só o de B.
	deB, err := svc.GetAudit(ctx, adminRoles, admB.PessoaID, "")
	if err != nil {
		t.Fatalf("GetAudit por ator B: %v", err)
	}
	if len(deB) != 1 {
		t.Errorf("esperava 1 audit de B, veio %d", len(deB))
	}
	for _, e := range deB {
		if e.ActorPessoaID != admB.PessoaID {
			t.Errorf("entrada de outro autor vazou no filtro: actorPessoaId=%q, esperava %q",
				e.ActorPessoaID, admB.PessoaID)
		}
	}
	// A asserção que mata o mutante: o filtro precisa ESTREITAR. Com o ramo
	// desligado, deB == todos e nada acima acusaria por si só.
	if len(deB) >= len(todos) {
		t.Errorf("o filtro por ator não estreitou nada: %d de %d — o ramo actorPessoaId está sendo ignorado",
			len(deB), len(todos))
	}

	// Contraprova pelo outro lado: A tem os dois que sobraram.
	deA, err := svc.GetAudit(ctx, adminRoles, admA.PessoaID, "")
	if err != nil {
		t.Fatalf("GetAudit por ator A: %v", err)
	}
	if len(deA) != 2 {
		t.Errorf("esperava 2 audits de A, veio %d", len(deA))
	}
	for _, e := range deA {
		if e.ActorPessoaID != admA.PessoaID {
			t.Errorf("entrada de outro autor vazou no filtro de A: actorPessoaId=%q", e.ActorPessoaID)
		}
	}

	// Autor que nunca agiu devolve vazio — e não a coleção inteira.
	nenhum, err := svc.GetAudit(ctx, adminRoles, alvo.PessoaID, "")
	if err != nil {
		t.Fatalf("GetAudit por ator sem ações: %v", err)
	}
	if len(nenhum) != 0 {
		t.Errorf("ator que nunca agiu deveria devolver 0 audits, veio %d", len(nenhum))
	}
}

func TestWriteAudit_PersistsEntry(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearAllP5(t, client)

	svc := admin.NewService(client)
	ctx := context.Background()

	admDoc, err := svc.SyncUser(ctx, "uid-admin", "Admin", "admin@example.com", "")
	if err != nil {
		t.Fatalf("seed admin: %v", err)
	}
	targetDoc, err := svc.SyncUser(ctx, "uid-2", "Bob", "bob@example.com", "")
	if err != nil {
		t.Fatalf("seed target: %v", err)
	}

	_, err = svc.PatchRoles(ctx, pr(admDoc.PessoaID, admDoc.Nome, map[string]string{"gestao": "admin"}), targetDoc.PessoaID,
		admin.RolesPayload{Gestao: json.RawMessage(`"delegador"`)})
	if err != nil {
		t.Fatalf("PatchRoles error: %v", err)
	}

	entries, err := svc.GetAudit(ctx, map[string]string{"gestao": "admin"}, "", targetDoc.PessoaID)
	if err != nil {
		t.Fatalf("GetAudit error: %v", err)
	}
	if len(entries) == 0 {
		t.Fatal("expected at least one audit entry after PatchRoles")
	}
	if entries[0].TargetID != targetDoc.PessoaID {
		t.Errorf("expected targetId=%q, got %q", targetDoc.PessoaID, entries[0].TargetID)
	}
	if entries[0].ActorPessoaID != admDoc.PessoaID {
		t.Errorf("expected actorPessoaId=%q, got %q", admDoc.PessoaID, entries[0].ActorPessoaID)
	}
	if entries[0].ActorNome == "" {
		t.Errorf("expected actorNome preenchido (snapshot do nome, D8), veio vazio")
	}
	if entries[0].Action != "roles.gestao: null → delegador" {
		t.Errorf("expected action 'roles.gestao: null → delegador', got %q", entries[0].Action)
	}
}
