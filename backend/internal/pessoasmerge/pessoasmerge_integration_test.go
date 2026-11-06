package pessoasmerge_test

import (
	"context"
	"testing"
	"time"

	"cloud.google.com/go/firestore"

	"github.com/jassg-to/e-vinha/backend/internal/atendimento"
	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
	"github.com/jassg-to/e-vinha/backend/internal/pessoasmerge"
)

// Integration tests do retrofit da P5 (catalogo-pessoas-autorizacao) sobre o
// merge P4: união de roles (D5) e o 5º write path — repointing de
// users/{uid}.pessoaId (D4/Step 18). Helpers (setup, seedPessoa, gestaoRoles,
// …) vêm de merge_integration_test.go, mesmo pacote de teste externo.

// TestIntegration_Merge_UniaoDeRoles exercita UnionRoles dentro do Merge de
// verdade (não via admin.VincularLogin): duas Pessoas com conjuntos
// disjuntos-e-sobrepostos de papéis, a sobrevivente fica com o mais
// permissivo de cada módulo.
func TestIntegration_Merge_UniaoDeRoles(t *testing.T) {
	client, svc := setup(t)
	defer client.Close()
	ctx := context.Background()

	targetID := seedPessoa(t, client, "Union Alvo", "")
	duplicateID := seedPessoa(t, client, "Union Duplicada", "")

	setRoles(t, client, targetID, map[string]string{"atendimento": "voluntario", "gestao": "delegador"})
	setRoles(t, client, duplicateID, map[string]string{"atendimento": "atendente", "almoco": "voluntario"})

	result, err := svc.Merge(ctx, pessoas.Principal{PessoaID: "uid-gestao", Roles: gestaoRoles()}, pessoasmerge.MergePessoasPayload{
		TargetID: targetID, DuplicateID: duplicateID, Name: pessoasmerge.OrigemTarget, Contact: pessoasmerge.OrigemTarget,
	})
	if err != nil {
		t.Fatalf("Merge: %v", err)
	}

	if result.Target.Roles["atendimento"] != "atendente" {
		t.Errorf("atendimento = %q, esperava atendente (mais permissivo, da duplicata)", result.Target.Roles["atendimento"])
	}
	if result.Target.Roles["gestao"] != "delegador" {
		t.Errorf("gestao = %q, esperava delegador (só existia no target)", result.Target.Roles["gestao"])
	}
	if result.Target.Roles["almoco"] != "voluntario" {
		t.Errorf("almoco = %q, esperava voluntario (só existia na duplicata)", result.Target.Roles["almoco"])
	}

	// Tombstone nasce com roles:{} e uids:[] explicitamente (R1-W3+R2-W10).
	dupSnap, err := client.Collection(pessoas.Collection).Doc(duplicateID).Get(ctx)
	if err != nil {
		t.Fatalf("get duplicate pós-merge: %v", err)
	}
	dupRoles, _ := dupSnap.Data()["roles"].(map[string]interface{})
	if len(dupRoles) != 0 {
		t.Errorf("tombstone deveria ter roles:{}, veio %v", dupRoles)
	}
	dupUIDs, _ := dupSnap.Data()["uids"].([]interface{})
	if len(dupUIDs) != 0 {
		t.Errorf("tombstone deveria ter uids:[], veio %v", dupUIDs)
	}
}

// TestIntegration_Merge_RepointUsersPessoaId cobre o 5º write path (Step 18):
// um login vinculado à duplicata precisa reapontar para o target dentro da
// MESMA transação do merge — mesclar duas Pessoas que ambas têm login não
// pode deixar um uid órfão apontando pro tombstone.
func TestIntegration_Merge_RepointUsersPessoaId(t *testing.T) {
	client, svc := setup(t)
	defer client.Close()
	ctx := context.Background()

	targetID := seedPessoa(t, client, "Repoint Alvo", "")
	duplicateID := seedPessoa(t, client, "Repoint Duplicada", "")

	now := time.Now().UTC()
	if _, err := client.Collection("users").Doc("uid-repoint-1").Set(ctx, map[string]interface{}{
		"uid": "uid-repoint-1", "displayName": "Repoint Um", "pessoaId": duplicateID,
		"createdAt": now, "lastLoginAt": now,
	}); err != nil {
		t.Fatalf("seed user 1: %v", err)
	}
	if _, err := client.Collection("users").Doc("uid-repoint-2").Set(ctx, map[string]interface{}{
		"uid": "uid-repoint-2", "displayName": "Repoint Dois", "pessoaId": duplicateID,
		"createdAt": now, "lastLoginAt": now,
	}); err != nil {
		t.Fatalf("seed user 2: %v", err)
	}
	// Um terceiro login já vinculado ao TARGET não deve ser afetado.
	if _, err := client.Collection("users").Doc("uid-repoint-alheio").Set(ctx, map[string]interface{}{
		"uid": "uid-repoint-alheio", "displayName": "Alheio", "pessoaId": targetID,
		"createdAt": now, "lastLoginAt": now,
	}); err != nil {
		t.Fatalf("seed user alheio: %v", err)
	}

	if _, err := svc.Merge(ctx, pessoas.Principal{PessoaID: "uid-gestao", Roles: gestaoRoles()}, pessoasmerge.MergePessoasPayload{
		TargetID: targetID, DuplicateID: duplicateID, Name: pessoasmerge.OrigemTarget, Contact: pessoasmerge.OrigemTarget,
	}); err != nil {
		t.Fatalf("Merge: %v", err)
	}

	for _, uid := range []string{"uid-repoint-1", "uid-repoint-2"} {
		snap, err := client.Collection("users").Doc(uid).Get(ctx)
		if err != nil {
			t.Fatalf("get %s pós-merge: %v", uid, err)
		}
		if snap.Data()["pessoaId"] != targetID {
			t.Errorf("%s.pessoaId = %v, esperava %q (repointed pro target)", uid, snap.Data()["pessoaId"], targetID)
		}
	}

	alheioSnap, err := client.Collection("users").Doc("uid-repoint-alheio").Get(ctx)
	if err != nil {
		t.Fatalf("get uid-repoint-alheio: %v", err)
	}
	if alheioSnap.Data()["pessoaId"] != targetID {
		t.Errorf("uid-repoint-alheio.pessoaId mudou inesperadamente: %v", alheioSnap.Data()["pessoaId"])
	}

	// ResolvePrincipal por qualquer um dos dois uids repontados resolve ao target.
	psvc := pessoas.NewService(client)
	for _, uid := range []string{"uid-repoint-1", "uid-repoint-2"} {
		pr, err := psvc.ResolvePrincipal(ctx, uid)
		if err != nil {
			t.Fatalf("ResolvePrincipal(%s): %v", uid, err)
		}
		if pr.PessoaID != targetID {
			t.Errorf("ResolvePrincipal(%s).PessoaID = %q, esperava %q", uid, pr.PessoaID, targetID)
		}
	}
}

// TestIntegration_TresConsultasNovasNaoPedemIndiceComposto verifica o Passo
// 17 (F2/F10, catalogo-pessoas-consistencia): as três consultas novas que a
// tabela de classes (classesUniformes) acrescentou —
// agendamentos.plannedVolunteerPessoaId, agendamentos.actualVolunteerPessoaId
// e pessoas.mergedInto — são igualdade em campo único, servidas pelo índice
// automático do Firestore, mesmo caso de agendamentos.pessoaId (em produção
// desde a P4). Se qualquer uma delas precisasse de índice composto, o
// emulador devolveria erro em .GetAll() — este teste semeia UM documento por
// classe e confirma que a query volta sem erro E acha o documento certo.
//
// Nota de método (mesma do cabeçalho do arquivo irmão): o emulador não impõe
// índice por si só, então "verde aqui" não é prova de produção — é a
// verificação declarada no Passo 17, que roda contra o emulador de propósito
// (as três consultas são igualdade em campo único, mesmo formato já em
// produção; não há fieldOverride equivalente a conferir).
func TestIntegration_TresConsultasNovasNaoPedemIndiceComposto(t *testing.T) {
	client, _ := setup(t)
	defer client.Close()
	ctx := context.Background()

	alvoID := seedPessoa(t, client, "Alvo Índice", "")

	agRef := client.Collection(atendimento.Collection).NewDoc()
	now := time.Now().UTC()
	if _, err := agRef.Set(ctx, map[string]interface{}{
		"date": "2026-01-01", "slot": "", "status": "agendado",
		"pessoaId": "", "createdAt": now, "createdBy": "uid-seed", "updatedAt": now,
		"isEmergency":              false,
		"plannedVolunteerPessoaId": alvoID,
		"actualVolunteerPessoaId":  alvoID,
	}); err != nil {
		t.Fatalf("seed agendamento com voluntários: %v", err)
	}

	tombstoneID := seedPessoa(t, client, "Tombstone Índice", "")
	if _, err := client.Collection(pessoas.Collection).Doc(tombstoneID).Update(ctx, []firestore.Update{
		{Path: "mergedInto", Value: alvoID},
	}); err != nil {
		t.Fatalf("seed tombstone com mergedInto: %v", err)
	}

	plannedSnaps, err := client.Collection(atendimento.Collection).
		Where("plannedVolunteerPessoaId", "==", alvoID).Documents(ctx).GetAll()
	if err != nil {
		t.Fatalf("query plannedVolunteerPessoaId pediu índice? %v", err)
	}
	if len(plannedSnaps) != 1 || plannedSnaps[0].Ref.ID != agRef.ID {
		t.Errorf("plannedVolunteerPessoaId: esperava 1 resultado (%s), veio %d", agRef.ID, len(plannedSnaps))
	}

	actualSnaps, err := client.Collection(atendimento.Collection).
		Where("actualVolunteerPessoaId", "==", alvoID).Documents(ctx).GetAll()
	if err != nil {
		t.Fatalf("query actualVolunteerPessoaId pediu índice? %v", err)
	}
	if len(actualSnaps) != 1 || actualSnaps[0].Ref.ID != agRef.ID {
		t.Errorf("actualVolunteerPessoaId: esperava 1 resultado (%s), veio %d", agRef.ID, len(actualSnaps))
	}

	mergedIntoSnaps, err := client.Collection(pessoas.Collection).
		Where("mergedInto", "==", alvoID).Documents(ctx).GetAll()
	if err != nil {
		t.Fatalf("query mergedInto pediu índice? %v", err)
	}
	if len(mergedIntoSnaps) != 1 || mergedIntoSnaps[0].Ref.ID != tombstoneID {
		t.Errorf("mergedInto: esperava 1 resultado (%s), veio %d", tombstoneID, len(mergedIntoSnaps))
	}
}

// setRoles escreve roles diretamente no doc pessoas/{id} — atalho de seed,
// evita depender de admin.PatchRoles (importaria pessoasmerge→admin e
// criaria ciclo, já que admin importa pessoasmerge — D3).
func setRoles(t *testing.T, client *firestore.Client, pessoaID string, roles map[string]string) {
	t.Helper()
	if _, err := client.Collection(pessoas.Collection).Doc(pessoaID).Update(context.Background(), []firestore.Update{
		{Path: "roles", Value: roles},
	}); err != nil {
		t.Fatalf("setRoles(%s): %v", pessoaID, err)
	}
}
