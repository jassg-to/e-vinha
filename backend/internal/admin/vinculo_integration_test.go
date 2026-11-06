package admin_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"cloud.google.com/go/firestore"

	"github.com/jassg-to/e-vinha/backend/internal/admin"
	"github.com/jassg-to/e-vinha/backend/internal/membros"
	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

func strPtr(s string) *string { return &s }

// Integration tests do vínculo/desvínculo de login (Steps 11/12 — D4/D6/D7).
// Requerem o emulador Firestore em localhost:8080; skip quando inalcançável
// (newTestClient/clearAllP5, compartilhados com service_integration_test.go).

// TestVincularLogin_UniaoDePapeis_TargetMaisPermissivo cobre D5 num sentido:
// o target já tem o papel mais permissivo (atendente); o login trazia só o
// menos permissivo (voluntario) + um módulo exclusivo (almoco). A pessoa
// resultante deve ter o mais permissivo de cada módulo, união dos dois
// conjuntos — nunca uma escolha de um lado só.
func TestVincularLogin_UniaoDePapeis_TargetMaisPermissivo(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearAllP5(t, client)
	svc := admin.NewService(client)
	ctx := context.Background()

	admDoc, err := svc.SyncUser(ctx, "uid-admin-vinc1", "Admin", "adminvinc1@example.com", "")
	if err != nil {
		t.Fatalf("seed admin: %v", err)
	}
	adminPr := pr(admDoc.PessoaID, admDoc.Nome, map[string]string{"gestao": "admin"})

	targetDoc, err := svc.SyncUser(ctx, "uid-target-vinc1", "Target", "targetvinc1@example.com", "")
	if err != nil {
		t.Fatalf("seed target: %v", err)
	}
	if _, err := svc.PatchRoles(ctx, adminPr, targetDoc.PessoaID,
		admin.RolesPayload{Atendimento: json.RawMessage(`"atendente"`)}); err != nil {
		t.Fatalf("PatchRoles target: %v", err)
	}

	loginDoc, err := svc.SyncUser(ctx, "uid-login-vinc1", "Login", "loginvinc1@example.com", "")
	if err != nil {
		t.Fatalf("seed login: %v", err)
	}
	if _, err := svc.PatchRoles(ctx, adminPr, loginDoc.PessoaID,
		admin.RolesPayload{Atendimento: json.RawMessage(`"voluntario"`), Almoco: json.RawMessage(`"voluntario"`)}); err != nil {
		t.Fatalf("PatchRoles login: %v", err)
	}

	result, err := svc.VincularLogin(ctx, adminPr, "uid-login-vinc1", targetDoc.PessoaID)
	if err != nil {
		t.Fatalf("VincularLogin: %v", err)
	}
	if result.PessoaID != targetDoc.PessoaID {
		t.Errorf("PessoaID resultante = %q, esperava %q (target sobrevive, D4)", result.PessoaID, targetDoc.PessoaID)
	}
	if result.Roles["atendimento"] != "atendente" {
		t.Errorf("atendimento = %q, esperava atendente (mais permissivo, do target)", result.Roles["atendimento"])
	}
	if result.Roles["almoco"] != "voluntario" {
		t.Errorf("almoco = %q, esperava voluntario (só existia no login)", result.Roles["almoco"])
	}

	// D4/Step 18: users/{uid} do login absorvido reaponta para o target.
	resolved, err := pessoas.NewService(client).ResolvePrincipal(ctx, "uid-login-vinc1")
	if err != nil {
		t.Fatalf("ResolvePrincipal: %v", err)
	}
	if resolved.PessoaID != targetDoc.PessoaID {
		t.Errorf("uid-login-vinc1 resolve para %q, esperava %q (repoint do Step 18)", resolved.PessoaID, targetDoc.PessoaID)
	}
}

// TestVincularLogin_UniaoDePapeis_LoginMaisPermissivo cobre D5 no outro
// sentido — a pessoa do LOGIN é quem tem o papel mais permissivo (admin); o
// target (identidade canônica) só tinha delegador. A união vence por rank,
// não por "quem é o target" — mesmo com o target ficando com a identidade
// (nome/telefone), os papéis do login mais permissivo sobrevivem.
func TestVincularLogin_UniaoDePapeis_LoginMaisPermissivo(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearAllP5(t, client)
	svc := admin.NewService(client)
	ctx := context.Background()

	admDoc, err := svc.SyncUser(ctx, "uid-admin-vinc2", "Admin", "adminvinc2@example.com", "")
	if err != nil {
		t.Fatalf("seed admin: %v", err)
	}
	adminPr := pr(admDoc.PessoaID, admDoc.Nome, map[string]string{"gestao": "admin"})

	targetDoc, err := svc.SyncUser(ctx, "uid-target-vinc2", "Target", "targetvinc2@example.com", "")
	if err != nil {
		t.Fatalf("seed target: %v", err)
	}
	if _, err := svc.PatchRoles(ctx, adminPr, targetDoc.PessoaID,
		admin.RolesPayload{Gestao: json.RawMessage(`"delegador"`)}); err != nil {
		t.Fatalf("PatchRoles target: %v", err)
	}

	loginDoc, err := svc.SyncUser(ctx, "uid-login-vinc2", "Login", "loginvinc2@example.com", "")
	if err != nil {
		t.Fatalf("seed login: %v", err)
	}
	if _, err := svc.PatchRoles(ctx, adminPr, loginDoc.PessoaID,
		admin.RolesPayload{Gestao: json.RawMessage(`"admin"`)}); err != nil {
		t.Fatalf("PatchRoles login: %v", err)
	}

	result, err := svc.VincularLogin(ctx, adminPr, "uid-login-vinc2", targetDoc.PessoaID)
	if err != nil {
		t.Fatalf("VincularLogin: %v", err)
	}
	if result.Roles["gestao"] != "admin" {
		t.Errorf("gestao = %q, esperava admin (mais permissivo, do login) — mesmo o target sobrevivendo como identidade", result.Roles["gestao"])
	}
}

// TestVincularLogin_TombstoneRejeitado — Pessoa mesclada (mergedInto
// preenchido) não pode ser alvo de vínculo, mesma regra que já vale para os
// outros write paths que referenciam pessoaId.
func TestVincularLogin_TombstoneRejeitado(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearAllP5(t, client)
	svc := admin.NewService(client)
	ctx := context.Background()

	admDoc, err := svc.SyncUser(ctx, "uid-admin-tomb", "Admin", "admintomb@example.com", "")
	if err != nil {
		t.Fatalf("seed admin: %v", err)
	}
	if _, err := svc.SyncUser(ctx, "uid-login-tomb", "Login", "logintomb@example.com", ""); err != nil {
		t.Fatalf("seed login: %v", err)
	}

	tombstoneRef := client.Collection(pessoas.Collection).NewDoc()
	if _, err := tombstoneRef.Set(ctx, map[string]interface{}{
		"name": "Tombstone", "nameFold": "tombstone", "uids": []string{}, "roles": map[string]string{},
		"mergedInto": admDoc.PessoaID,
	}); err != nil {
		t.Fatalf("seed tombstone: %v", err)
	}

	_, err = svc.VincularLogin(ctx, pr(admDoc.PessoaID, admDoc.Nome, map[string]string{"gestao": "admin"}),
		"uid-login-tomb", tombstoneRef.ID)
	if err == nil {
		t.Fatal("esperava erro (pessoa mesclada não pode receber vínculo)")
	}
	he, ok := err.(*admin.HTTPError)
	if !ok || he.Code != 400 {
		t.Errorf("esperava 400, veio %v", err)
	}
}

// TestVincularLogin_DelegadorForbidden — gate é admin EXCLUSIVAMENTE (mais
// restrito que requireCatalogo e que o merge, que aceita delegador) — a
// união pode conceder gestao a um login que não o tinha (Analyst).
func TestVincularLogin_DelegadorForbidden(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearAllP5(t, client)
	svc := admin.NewService(client)
	ctx := context.Background()

	admDoc, err := svc.SyncUser(ctx, "uid-admin-deleg-vinc", "Admin", "admindelegvinc@example.com", "")
	if err != nil {
		t.Fatalf("seed admin: %v", err)
	}
	adminPr := pr(admDoc.PessoaID, admDoc.Nome, map[string]string{"gestao": "admin"})

	delegDoc, err := svc.SyncUser(ctx, "uid-deleg-vinc", "Deleg", "delegvinc@example.com", "")
	if err != nil {
		t.Fatalf("seed deleg: %v", err)
	}
	if _, err := svc.PatchRoles(ctx, adminPr, delegDoc.PessoaID,
		admin.RolesPayload{Gestao: json.RawMessage(`"delegador"`)}); err != nil {
		t.Fatalf("promote to delegador: %v", err)
	}

	targetDoc, err := svc.SyncUser(ctx, "uid-target-deleg-vinc", "Target", "targetdelegvinc@example.com", "")
	if err != nil {
		t.Fatalf("seed target: %v", err)
	}
	if _, err := svc.SyncUser(ctx, "uid-login-deleg-vinc", "Login", "logindelegvinc@example.com", ""); err != nil {
		t.Fatalf("seed login: %v", err)
	}

	_, err = svc.VincularLogin(ctx, pr(delegDoc.PessoaID, delegDoc.Nome, map[string]string{"gestao": "delegador"}),
		"uid-login-deleg-vinc", targetDoc.PessoaID)
	if err == nil {
		t.Fatal("esperava 403 — delegador não pode vincular logins")
	}
	he, ok := err.(*admin.HTTPError)
	if !ok || he.Code != 403 {
		t.Errorf("esperava 403, veio %v", err)
	}
}

// TestVincularLogin_LoginJaPertenceAPessoa — 409 quando o login já aponta
// para a pessoa de destino (não há vínculo a fazer).
func TestVincularLogin_LoginJaPertenceAPessoa(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearAllP5(t, client)
	svc := admin.NewService(client)
	ctx := context.Background()

	admDoc, err := svc.SyncUser(ctx, "uid-admin-jap", "Admin", "adminjap@example.com", "")
	if err != nil {
		t.Fatalf("seed admin: %v", err)
	}

	_, err = svc.VincularLogin(ctx, pr(admDoc.PessoaID, admDoc.Nome, map[string]string{"gestao": "admin"}),
		"uid-admin-jap", admDoc.PessoaID)
	if err == nil {
		t.Fatal("esperava 409 — login já pertence a esta pessoa")
	}
	he, ok := err.(*admin.HTTPError)
	if !ok || he.Code != 409 {
		t.Errorf("esperava 409, veio %v", err)
	}
}

// TestVincularLogin_MembroNosDoisLados_NaoQuebraPorSeletorAusente cobre o
// blocker do harden (R1-B2): VincularLogin delega ao merge com TODOS os
// seletores em OrigemTarget (vinculo_service.go). Antes de TelefoneMembro
// existir no payload, esquecê-lo compilava limpo e só falhava em RUNTIME —
// e só quando os dois lados (a Pessoa do catálogo E a Pessoa nascida do
// login) tinham Membro, o caso mais raro e mais tardio de aparecer.
// resolveOrigem devolve 400 "seletor de origem inválido" para um Origem
// vazio ("" não é "target" nem "duplicate") — exatamente o sintoma que um
// TelefoneMembro esquecido produziria.
func TestVincularLogin_MembroNosDoisLados_NaoQuebraPorSeletorAusente(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearAllP5(t, client)
	clearCollection(t, client, membros.Collection)
	svc := admin.NewService(client)
	msvc := membros.NewService(client)
	ctx := context.Background()

	admDoc, err := svc.SyncUser(ctx, "uid-admin-membrosvinc", "Admin", "adminmembrosvinc@example.com", "")
	if err != nil {
		t.Fatalf("seed admin: %v", err)
	}
	// gestao:admin sozinho NÃO basta quando a mesclagem consolida Membro —
	// D15/podeConcluir exige membros:secretario também. Sem os dois papéis
	// o teste pegaria um 403 aqui, não o 400 que R1-B2 realmente testa.
	adminPr := pr(admDoc.PessoaID, admDoc.Nome, map[string]string{"gestao": "admin", "membros": "secretario"})

	targetDoc, err := svc.SyncUser(ctx, "uid-target-membrosvinc", "Target", "targetmembrosvinc@example.com", "")
	if err != nil {
		t.Fatalf("seed target: %v", err)
	}
	loginDoc, err := svc.SyncUser(ctx, "uid-login-membrosvinc", "Login", "loginmembrosvinc@example.com", "")
	if err != nil {
		t.Fatalf("seed login: %v", err)
	}

	// AMBOS os lados (catálogo E o login) têm registro de Membro — o cenário
	// que só aparece em runtime.
	secretarioPr := pessoas.Principal{PessoaID: admDoc.PessoaID, Nome: admDoc.Nome, Roles: map[string]string{"membros": "secretario"}}
	if _, err := msvc.CreateMembro(ctx, secretarioPr,
		membros.CreateMembroPayload{PessoaID: targetDoc.PessoaID, Telefone: strPtr("+15145557001")}); err != nil {
		t.Fatalf("CreateMembro target: %v", err)
	}
	if _, err := msvc.CreateMembro(ctx, secretarioPr,
		membros.CreateMembroPayload{PessoaID: loginDoc.PessoaID, Telefone: strPtr("+15145557002")}); err != nil {
		t.Fatalf("CreateMembro login: %v", err)
	}

	result, err := svc.VincularLogin(ctx, adminPr, "uid-login-membrosvinc", targetDoc.PessoaID)
	if err != nil {
		t.Fatalf("VincularLogin com Membro nos dois lados: %v (o seletor TelefoneMembro deveria evitar o 400)", err)
	}
	if result.PessoaID != targetDoc.PessoaID {
		t.Errorf("PessoaID resultante = %q, esperava %q", result.PessoaID, targetDoc.PessoaID)
	}

	// O Membro do target sobrevive (consolidação, D4); o telefone consolidado
	// é o do target — TelefoneMembro: OrigemTarget, mesma justificativa do
	// Endereco (o cadastro curado do catálogo vence o nascido do login).
	membrosRestantes, err := client.Collection(membros.Collection).Documents(ctx).GetAll()
	if err != nil {
		t.Fatalf("listar membros: %v", err)
	}
	if len(membrosRestantes) != 1 {
		t.Fatalf("esperava 1 Membro sobrevivente após consolidação, veio %d", len(membrosRestantes))
	}
	if membrosRestantes[0].Data()["telefone"] != "+15145557001" {
		t.Errorf("telefone consolidado = %v, esperava '+15145557001' (do target, TelefoneMembro: OrigemTarget)",
			membrosRestantes[0].Data()["telefone"])
	}
}

// TestDesvincularLogin_CriaPessoaNovaComRolesVazio — D6: o login que sai
// nunca fica órfão. Ganha Pessoa nova com roles:{}, nome vindo do
// displayName do login.
func TestDesvincularLogin_CriaPessoaNovaComRolesVazio(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearAllP5(t, client)
	svc := admin.NewService(client)
	ctx := context.Background()

	admDoc, err := svc.SyncUser(ctx, "uid-admin-desv1", "Admin", "admindesv1@example.com", "")
	if err != nil {
		t.Fatalf("seed admin: %v", err)
	}
	adminPr := pr(admDoc.PessoaID, admDoc.Nome, map[string]string{"gestao": "admin"})

	targetDoc, err := svc.SyncUser(ctx, "uid-target-desv1", "Alvo Desvinculo", "targetdesv1@example.com", "")
	if err != nil {
		t.Fatalf("seed target: %v", err)
	}
	if _, err := svc.PatchRoles(ctx, adminPr, targetDoc.PessoaID,
		admin.RolesPayload{Almoco: json.RawMessage(`"voluntario"`)}); err != nil {
		t.Fatalf("PatchRoles target: %v", err)
	}

	novaPessoa, err := svc.DesvincularLogin(ctx, adminPr, "uid-target-desv1")
	if err != nil {
		t.Fatalf("DesvincularLogin: %v", err)
	}
	if novaPessoa.PessoaID == targetDoc.PessoaID {
		t.Fatalf("esperava pessoa NOVA, veio a mesma %q", novaPessoa.PessoaID)
	}
	if len(novaPessoa.Roles) != 0 {
		t.Errorf("esperava roles:{} na pessoa nova, veio %v", novaPessoa.Roles)
	}
	if novaPessoa.Nome != "Alvo Desvinculo" {
		t.Errorf("nome da pessoa nova = %q, esperava o displayName do login", novaPessoa.Nome)
	}

	resolved, err := pessoas.NewService(client).ResolvePrincipal(ctx, "uid-target-desv1")
	if err != nil {
		t.Fatalf("ResolvePrincipal pós-desvínculo: %v", err)
	}
	if resolved.PessoaID != novaPessoa.PessoaID {
		t.Errorf("uid-target-desv1 resolve para %q, esperava %q (pessoa nova)", resolved.PessoaID, novaPessoa.PessoaID)
	}
	if len(resolved.Roles) != 0 {
		t.Errorf("login desvinculado deveria cair na tela de espera (roles:{}), veio %v", resolved.Roles)
	}
}

// TestDesvincularLogin_AutoriaHistoricaIntacta — Analyst: registros criados
// antes do desvínculo seguem apontando a pessoa antiga; nada é reescrito.
func TestDesvincularLogin_AutoriaHistoricaIntacta(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearAllP5(t, client)
	svc := admin.NewService(client)
	psvc := pessoas.NewService(client)
	ctx := context.Background()

	admDoc, err := svc.SyncUser(ctx, "uid-admin-desv2", "Admin", "admindesv2@example.com", "")
	if err != nil {
		t.Fatalf("seed admin: %v", err)
	}
	adminPr := pr(admDoc.PessoaID, admDoc.Nome, map[string]string{"gestao": "admin"})

	autorDoc, err := svc.SyncUser(ctx, "uid-autor-desv2", "Autor", "autordesv2@example.com", "")
	if err != nil {
		t.Fatalf("seed autor: %v", err)
	}
	// Registro criado pela pessoa ANTES do desvínculo — Pessoa criada pela
	// própria pessoa-autor, autoria = pessoaId da época.
	criado, err := psvc.CreatePessoa(ctx, pessoas.Principal{PessoaID: autorDoc.PessoaID, Nome: autorDoc.Nome, Roles: map[string]string{"atendimento": "voluntario"}},
		pessoas.CreatePessoaPayload{Name: "Registro Antigo"})
	if err != nil {
		t.Fatalf("CreatePessoa (registro de época): %v", err)
	}
	if criado.CreatedBy != autorDoc.PessoaID {
		t.Fatalf("pré-condição falhou: createdBy = %q, esperava %q", criado.CreatedBy, autorDoc.PessoaID)
	}

	if _, err := svc.DesvincularLogin(ctx, adminPr, "uid-autor-desv2"); err != nil {
		t.Fatalf("DesvincularLogin: %v", err)
	}

	snap, err := client.Collection(pessoas.Collection).Doc(criado.ID).Get(ctx)
	if err != nil {
		t.Fatalf("get registro antigo pós-desvínculo: %v", err)
	}
	if snap.Data()["createdBy"] != autorDoc.PessoaID {
		t.Errorf("createdBy foi reescrito após o desvínculo: %v, esperava %q (autoria é histórica)", snap.Data()["createdBy"], autorDoc.PessoaID)
	}
}

// TestDesvincularLogin_UltimoLoginDoUltimoAdmin_Returns409 — D7: desvincular
// o último login de uma pessoa-admin, sem sobrar outra pessoa-admin com
// login, deixaria o sistema adminless — rejeitado.
func TestDesvincularLogin_UltimoLoginDoUltimoAdmin_Returns409(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearAllP5(t, client)
	svc := admin.NewService(client)
	ctx := context.Background()

	admDoc, err := svc.SyncUser(ctx, "uid-unico-admin", "Único Admin", "unicoadmin@example.com", "")
	if err != nil {
		t.Fatalf("seed admin: %v", err)
	}

	_, err = svc.DesvincularLogin(ctx, pr(admDoc.PessoaID, admDoc.Nome, map[string]string{"gestao": "admin"}), "uid-unico-admin")
	if err == nil {
		t.Fatal("esperava 409 — desvincular o último login do último admin")
	}
	he, ok := err.(*admin.HTTPError)
	if !ok || he.Code != 409 {
		t.Errorf("esperava 409, veio %v", err)
	}
}

// TestDesvincularLogin_IgnoraAdminSemLogin cobre a SEGUNDA metade do D7 no
// caminho do desvínculo: a contagem exige `len(uids) > 0`. Uma pessoa-admin
// órfã (sem uid vinculado) não salva o sistema — desvincular o último login do
// último admin utilizável continua sendo 409.
//
// Sem o filtro `len(other.uids) == 0` a órfã vira otherAdmins=1, o desvínculo
// passa, e o sistema fica sem nenhum humano capaz de logar como admin.
func TestDesvincularLogin_IgnoraAdminSemLogin(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearAllP5(t, client)
	svc := admin.NewService(client)
	ctx := context.Background()

	admDoc, err := svc.SyncUser(ctx, "uid-unico-admin-2", "Único Admin", "unicoadmin2@example.com", "")
	if err != nil {
		t.Fatalf("seed admin: %v", err)
	}

	// Pessoa-admin órfã: gestao=admin, uids vazio.
	now := time.Now().UTC()
	if _, err := client.Collection(pessoas.Collection).Doc("pessoa-admin-orfa-desv").Set(ctx, map[string]interface{}{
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

	_, err = svc.DesvincularLogin(ctx, pr(admDoc.PessoaID, admDoc.Nome, map[string]string{"gestao": "admin"}), "uid-unico-admin-2")
	if err == nil {
		t.Fatal("esperava 409 — a pessoa-admin sem uids não substitui o admin que sai (D7)")
	}
	he, ok := err.(*admin.HTTPError)
	if !ok || he.Code != 409 {
		t.Errorf("esperava 409, veio %v", err)
	}
}

// TestDesvincularLogin_SegundoLoginDeAdmin_NaoBloqueado — a proteção do
// último admin conta PESSOAS, não logins: desvincular um dos DOIS logins de
// uma pessoa-admin é permitido, porque ela continua tendo outro login vivo.
func TestDesvincularLogin_SegundoLoginDeAdmin_NaoBloqueado(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearAllP5(t, client)
	svc := admin.NewService(client)
	ctx := context.Background()

	admDoc, err := svc.SyncUser(ctx, "uid-admin-2log-a", "Admin", "admin2loga@example.com", "")
	if err != nil {
		t.Fatalf("seed admin: %v", err)
	}
	// Segundo login da mesma pessoa-admin — vínculo direto no Firestore.
	if _, err := client.Collection("users").Doc("uid-admin-2log-b").Set(ctx, map[string]interface{}{
		"uid": "uid-admin-2log-b", "displayName": "Admin B", "email": "admin2logb@example.com",
		"pessoaId": admDoc.PessoaID, "createdAt": admDoc.CreatedAt, "lastLoginAt": admDoc.LastLoginAt,
	}); err != nil {
		t.Fatalf("seed segundo login: %v", err)
	}
	if _, err := client.Collection(pessoas.Collection).Doc(admDoc.PessoaID).Update(ctx, []firestore.Update{
		{Path: "uids", Value: []string{"uid-admin-2log-a", "uid-admin-2log-b"}},
	}); err != nil {
		t.Fatalf("semear uids: %v", err)
	}

	novaPessoa, err := svc.DesvincularLogin(ctx, pr(admDoc.PessoaID, admDoc.Nome, map[string]string{"gestao": "admin"}), "uid-admin-2log-b")
	if err != nil {
		t.Fatalf("DesvincularLogin (segundo login, não deveria bloquear): %v", err)
	}
	if novaPessoa.PessoaID == admDoc.PessoaID {
		t.Errorf("esperava pessoa nova para o login desvinculado, veio a mesma pessoa-admin")
	}
}
