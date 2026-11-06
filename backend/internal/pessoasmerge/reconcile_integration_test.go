package pessoasmerge

import (
	"context"
	"net"
	"testing"
	"time"

	"cloud.google.com/go/firestore"
	"google.golang.org/api/option"

	"github.com/jassg-to/e-vinha/backend/internal/almoco"
	"github.com/jassg-to/e-vinha/backend/internal/atendimento"
	"github.com/jassg-to/e-vinha/backend/internal/membros"
	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

// Desvio técnico do Architect.md (Step 23 previa "estender
// merge_integration_test.go"): reconcileSweep/reconcileRound são não
// exportados, e testar a convergência de uma retardatária GENUÍNA — criada
// DEPOIS do commit principal — não é reproduzível de fora via a API pública.
// reconcileSweep roda de forma síncrona, sem gancho de interrupção, dentro da
// MESMA chamada a Merge; e uma segunda chamada a Merge contra o mesmo
// duplicate já tombstoned é rejeitada antes de qualquer leitura de
// referência (os dois lados resolvem ao mesmo canônico — D11). Plantar a
// retardatária ANTES de chamar reconcileSweep diretamente (white-box, mesmo
// package) é o único jeito determinístico de provar que a varredura em si
// converge e audita — D13 não depende de COMO a referência chegou lá, só de
// que ela ainda aponta para a duplicate quando a varredura roda. Por isso
// este teste fica em package pessoasmerge (não pessoasmerge_test), num
// arquivo separado de merge_integration_test.go.

func newTestClient(t *testing.T) *firestore.Client {
	t.Helper()
	if _, err := net.DialTimeout("tcp", "localhost:8080", 2*time.Second); err != nil {
		t.Skipf("firestore emulator not reachable: %v", err)
	}
	ctx := context.Background()
	client, err := firestore.NewClient(ctx, "test-evinha",
		option.WithEndpoint("localhost:8080"),
		option.WithoutAuthentication(),
	)
	if err != nil {
		t.Skipf("firestore emulator unavailable: %v", err)
	}
	return client
}

func clearCollection(t *testing.T, client *firestore.Client, col string) {
	t.Helper()
	ctx := context.Background()
	snaps, err := client.Collection(col).Documents(ctx).GetAll()
	if err != nil {
		t.Fatalf("clearCollection(%s): %v", col, err)
	}
	for _, snap := range snaps {
		if _, err := snap.Ref.Delete(ctx); err != nil {
			t.Fatalf("delete %s/%s: %v", col, snap.Ref.ID, err)
		}
	}
}

// clearEventosAndReservas varre a subcoleção reservas de cada evento antes de
// apagar o evento — mesmo cuidado de merge_integration_test.go (R2-W4): a
// query de collection group deste teste veria órfãs de runs anteriores.
func clearEventosAndReservas(t *testing.T, client *firestore.Client) {
	t.Helper()
	ctx := context.Background()
	eventoSnaps, err := client.Collection(almoco.EventosCollection).Documents(ctx).GetAll()
	if err != nil {
		t.Fatalf("listar eventos: %v", err)
	}
	for _, ev := range eventoSnaps {
		reservaSnaps, err := ev.Ref.Collection(almoco.ReservasSubcollection).Documents(ctx).GetAll()
		if err != nil {
			t.Fatalf("listar reservas de %s: %v", ev.Ref.ID, err)
		}
		for _, r := range reservaSnaps {
			if _, err := r.Ref.Delete(ctx); err != nil {
				t.Fatalf("delete reserva %s: %v", r.Ref.ID, err)
			}
		}
		if _, err := ev.Ref.Delete(ctx); err != nil {
			t.Fatalf("delete evento %s: %v", ev.Ref.ID, err)
		}
	}
}

func TestIntegration_ReconcileSweep_ConvergeRetardatariaEAudita(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearEventosAndReservas(t, client)
	clearCollection(t, client, atendimento.Collection)
	clearCollection(t, client, pessoas.Collection)
	clearCollection(t, client, "audit")
	ctx := context.Background()

	psvc := pessoas.NewService(client)
	target, err := psvc.CreatePessoa(ctx, pessoas.Principal{PessoaID: "uid-catalogo", Roles: map[string]string{"almoco": "voluntario"}},
		pessoas.CreatePessoaPayload{Name: "Sweep Alvo"})
	if err != nil {
		t.Fatalf("criar target: %v", err)
	}
	duplicate, err := psvc.CreatePessoa(ctx, pessoas.Principal{PessoaID: "uid-catalogo", Roles: map[string]string{"almoco": "voluntario"}},
		pessoas.CreatePessoaPayload{Name: "Sweep Duplicada"})
	if err != nil {
		t.Fatalf("criar duplicate: %v", err)
	}
	// Tombstone manual — simula o estado pós-commit principal que a varredura
	// espera encontrar (não é exigido pelo código da sweep em si, só realismo).
	now := time.Now().UTC()
	if _, err := client.Collection(pessoas.Collection).Doc(duplicate.ID).Update(ctx, []firestore.Update{
		{Path: "mergedInto", Value: target.ID},
		{Path: "mergedAt", Value: now},
	}); err != nil {
		t.Fatalf("tombstoning duplicate: %v", err)
	}

	// Retardatária: um evento+reserva e um agendamento apontando para a
	// duplicate, escritos DIRETO no Firestore (bypass dos services) — depois
	// de tombstoned, o Step 7b (D16) já rejeitaria a criação real, e é
	// exatamente esse buraco fechado permanentemente que D13 NÃO cobre: a
	// varredura só fecha a janela de segundos entre leitura e commit do merge
	// principal. Plantar direto simula o doc que já existia nessa janela.
	almocoSvc := almoco.NewService(client)
	loc, _ := time.LoadLocation("America/Toronto")
	dataEvento := time.Now().In(loc).AddDate(0, 0, 10).Format("2006-01-02")
	ev, err := almocoSvc.CreateEvento(ctx, pessoas.Principal{PessoaID: "uid-almoco", Roles: map[string]string{"almoco": "voluntario"}}, almoco.CreateEventoPayload{
		Date: dataEvento, PrecoAdulto: ptrInt(2500), PrecoInfantil: ptrInt(1000), PrecoPote: ptrInt(1500),
		PrecoTakeoutCompleto: ptrInt(2300), MeatCapacity: ptrInt(90), VeganCapacity: ptrInt(10),
	})
	if err != nil {
		t.Fatalf("criar evento: %v", err)
	}
	rsvRef := client.Collection(almoco.EventosCollection).Doc(ev.ID).Collection(almoco.ReservasSubcollection).NewDoc()
	if _, err := rsvRef.Create(ctx, map[string]interface{}{
		"name": "Retardataria", "pessoaId": duplicate.ID, "createdAt": now, "updatedAt": now, "createdBy": "seed",
	}); err != nil {
		t.Fatalf("plantar reserva retardatária: %v", err)
	}

	agRef := client.Collection(atendimento.Collection).NewDoc()
	if _, err := agRef.Create(ctx, map[string]interface{}{
		"name": "Retardataria AG", "pessoaId": duplicate.ID, "date": time.Now().In(loc).Format("2006-01-02"),
		"status": "walk-in", "createdAt": now, "updatedAt": now, "createdBy": "seed",
	}); err != nil {
		t.Fatalf("plantar agendamento retardatário: %v", err)
	}
	clearCollection(t, client, "audit") // isola: só interessa o audit produzido PELA sweep

	svc := NewService(client)
	reapontadas, residuo := svc.reconcileSweep(ctx, pessoas.Principal{PessoaID: "uid-gestao"}, target.ID, duplicate.ID)

	if reapontadas.Reservas != 1 {
		t.Errorf("reapontadas.Reservas = %d, esperava 1", reapontadas.Reservas)
	}
	if reapontadas.Agendamentos != 1 {
		t.Errorf("reapontadas.Agendamentos = %d, esperava 1", reapontadas.Agendamentos)
	}
	// Passo 22 (auditoria R3, catalogo-pessoas-consistencia) + Passo 19
	// (auditoria af-passes-prescricoes, 2026-08-20): zero-value continua
	// correto com os 9 campos de Referencias — o cenário não popula
	// voluntários, mesclagens anteriores, prescrições nem passes, então a
	// comparação não depende implicitamente de quantos campos o struct tem.
	if residuo != (Referencias{}) {
		t.Errorf("residuo = %+v, esperava zero-value (convergiu na primeira rodada)", residuo)
	}

	rsvSnap, err := client.Collection(almoco.EventosCollection).Doc(ev.ID).
		Collection(almoco.ReservasSubcollection).Doc(rsvRef.ID).Get(ctx)
	if err != nil {
		t.Fatalf("get reserva: %v", err)
	}
	if rsvSnap.Data()["pessoaId"] != target.ID {
		t.Errorf("reserva.pessoaId = %v, esperava %s (re-apontada pela varredura)", rsvSnap.Data()["pessoaId"], target.ID)
	}
	agSnap, err := client.Collection(atendimento.Collection).Doc(agRef.ID).Get(ctx)
	if err != nil {
		t.Fatalf("get agendamento: %v", err)
	}
	if agSnap.Data()["pessoaId"] != target.ID {
		t.Errorf("agendamento.pessoaId = %v, esperava %s (re-apontado pela varredura)", agSnap.Data()["pessoaId"], target.ID)
	}

	audits, err := client.Collection("audit").Documents(ctx).GetAll()
	if err != nil {
		t.Fatalf("listar audit: %v", err)
	}
	if len(audits) != 1 {
		t.Fatalf("esperava 1 audit da rodada de reconciliação, veio %d", len(audits))
	}
	data := audits[0].Data()
	if data["entityType"] != "pessoa" || data["targetId"] != target.ID {
		t.Errorf("audit = %+v, esperava entityType=pessoa targetId=%s", data, target.ID)
	}
	action, _ := data["action"].(string)
	if action == "" {
		t.Errorf("audit sem action")
	}
}

// TestIntegration_ReconcileSweep_SemRetardataria_NaoEscreveNaoAudita cobre o
// caso comum (D13): rodada sem retardatária não escreve e não audita.
func TestIntegration_ReconcileSweep_SemRetardataria_NaoEscreveNaoAudita(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearEventosAndReservas(t, client)
	clearCollection(t, client, atendimento.Collection)
	clearCollection(t, client, pessoas.Collection)
	clearCollection(t, client, "audit")
	ctx := context.Background()

	psvc := pessoas.NewService(client)
	target, err := psvc.CreatePessoa(ctx, pessoas.Principal{PessoaID: "uid-catalogo", Roles: map[string]string{"almoco": "voluntario"}},
		pessoas.CreatePessoaPayload{Name: "Sweep Alvo Vazio"})
	if err != nil {
		t.Fatalf("criar target: %v", err)
	}
	duplicate, err := psvc.CreatePessoa(ctx, pessoas.Principal{PessoaID: "uid-catalogo", Roles: map[string]string{"almoco": "voluntario"}},
		pessoas.CreatePessoaPayload{Name: "Sweep Duplicada Vazia"})
	if err != nil {
		t.Fatalf("criar duplicate: %v", err)
	}
	clearCollection(t, client, "audit") // isola: só interessa o audit produzido PELA sweep

	svc := NewService(client)
	reapontadas, residuo := svc.reconcileSweep(ctx, pessoas.Principal{PessoaID: "uid-gestao"}, target.ID, duplicate.ID)
	// Passo 22 (auditoria R3) + Passo 19 (af-passes-prescricoes, 2026-08-20):
	// zero-value correto p/ 9 campos — nenhuma classe foi semeada, nem as 4
	// originais, nem as 3 do F2/F10, nem prescrições/passes desta mordida.
	if reapontadas != (Referencias{}) || residuo != (Referencias{}) {
		t.Errorf("esperava reapontadas e residuo zero-value, veio reapontadas=%+v residuo=%+v", reapontadas, residuo)
	}

	audits, err := client.Collection("audit").Documents(ctx).GetAll()
	if err != nil {
		t.Fatalf("listar audit: %v", err)
	}
	if len(audits) != 0 {
		t.Errorf("esperava 0 audit (nada a reconciliar), veio %d", len(audits))
	}
}

// TestIntegration_ReconcileSweep_LoginRetardatario_ReapontaEUneUid cobre D5
// (login entra na varredura) e D5/Step 8 (o uid entra em pessoas/{target}.uids
// — não só o ponteiro). Um login retardatário nunca esteve em
// pessoas/{dup}.uids (chegou depois da leitura da tx principal); ponteiro
// certo sem vínculo é o edge case que trava a pessoa mesmo com o backend
// autorizando (rule de pessoas exige uid in uids).
func TestIntegration_ReconcileSweep_LoginRetardatario_ReapontaEUneUid(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "users")
	clearCollection(t, client, pessoas.Collection)
	clearCollection(t, client, "audit")
	ctx := context.Background()

	psvc := pessoas.NewService(client)
	target, err := psvc.CreatePessoa(ctx, pessoas.Principal{PessoaID: "uid-catalogo", Roles: map[string]string{"almoco": "voluntario"}},
		pessoas.CreatePessoaPayload{Name: "Login Sweep Alvo"})
	if err != nil {
		t.Fatalf("criar target: %v", err)
	}
	duplicate, err := psvc.CreatePessoa(ctx, pessoas.Principal{PessoaID: "uid-catalogo", Roles: map[string]string{"almoco": "voluntario"}},
		pessoas.CreatePessoaPayload{Name: "Login Sweep Duplicada"})
	if err != nil {
		t.Fatalf("criar duplicate: %v", err)
	}
	now := time.Now().UTC()
	if _, err := client.Collection(pessoas.Collection).Doc(duplicate.ID).Update(ctx, []firestore.Update{
		{Path: "mergedInto", Value: target.ID},
		{Path: "mergedAt", Value: now},
	}); err != nil {
		t.Fatalf("tombstoning duplicate: %v", err)
	}

	// Login retardatário: users/{uid} apontando pra duplicate, plantado direto
	// (simula chegada depois da leitura da tx principal).
	if _, err := client.Collection("users").Doc("uid-retardatario").Set(ctx, map[string]interface{}{
		"uid": "uid-retardatario", "pessoaId": duplicate.ID, "createdAt": now, "lastLoginAt": now,
	}); err != nil {
		t.Fatalf("plantar login retardatário: %v", err)
	}
	clearCollection(t, client, "audit") // isola: só interessa o audit produzido PELA sweep

	svc := NewService(client)
	reapontadas, residuo := svc.reconcileSweep(ctx, pessoas.Principal{PessoaID: "uid-gestao"}, target.ID, duplicate.ID)

	if reapontadas.Logins != 1 {
		t.Errorf("reapontadas.Logins = %d, esperava 1", reapontadas.Logins)
	}
	// Passo 22 (auditoria R3) + Passo 19 (af-passes-prescricoes, 2026-08-20):
	// zero-value correto p/ 9 campos — só login foi semeado, nenhuma
	// prescrição/passe entra no cenário.
	if residuo != (Referencias{}) {
		t.Errorf("residuo = %+v, esperava zero-value (convergiu)", residuo)
	}

	userSnap, err := client.Collection("users").Doc("uid-retardatario").Get(ctx)
	if err != nil {
		t.Fatalf("get user: %v", err)
	}
	if userSnap.Data()["pessoaId"] != target.ID {
		t.Errorf("users/uid-retardatario.pessoaId = %v, esperava %s (re-apontado)", userSnap.Data()["pessoaId"], target.ID)
	}

	targetSnap, err := client.Collection(pessoas.Collection).Doc(target.ID).Get(ctx)
	if err != nil {
		t.Fatalf("get target: %v", err)
	}
	uids, _ := targetSnap.Data()["uids"].([]interface{})
	found := false
	for _, u := range uids {
		if u == "uid-retardatario" {
			found = true
		}
	}
	if !found {
		t.Errorf("pessoas/%s.uids = %v, esperava conter uid-retardatario (ponteiro sem vínculo trava a pessoa)", target.ID, uids)
	}
}

// seedMembroReconcile cria um Membro vinculado a pessoaID. Cópia local do
// seedMembro de merge_integration_test.go — package pessoasmerge_test não
// exporta para package pessoasmerge (mesmo precedente de duplicação já usado
// no arquivo: newTestClient/clearCollection também são locais).
func seedMembroReconcile(t *testing.T, client *firestore.Client, pessoaID, dataRegistro string) string {
	t.Helper()
	svc := membros.NewService(client)
	m, err := svc.CreateMembro(context.Background(), pessoas.Principal{PessoaID: "uid-membros", Roles: map[string]string{"membros": "secretario"}},
		membros.CreateMembroPayload{PessoaID: pessoaID, DataRegistro: strPtrReconcile(dataRegistro)})
	if err != nil {
		t.Fatalf("seedMembroReconcile: %v", err)
	}
	return m.ID
}

func strPtrReconcile(s string) *string { return &s }

// TestIntegration_ReconcileSweep_MembroRetardatario_TargetSemMembro cobre o
// ramo (a) de D5: target ainda sem Membro → re-aponta o retardatário da
// duplicata, entra em Reapontadas.Membros, resíduo zero.
func TestIntegration_ReconcileSweep_MembroRetardatario_TargetSemMembro(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, membros.Collection)
	clearCollection(t, client, pessoas.Collection)
	clearCollection(t, client, "audit")
	ctx := context.Background()

	psvc := pessoas.NewService(client)
	target, err := psvc.CreatePessoa(ctx, pessoas.Principal{PessoaID: "uid-catalogo", Roles: map[string]string{"almoco": "voluntario"}},
		pessoas.CreatePessoaPayload{Name: "Membro Sweep Alvo Vazio"})
	if err != nil {
		t.Fatalf("criar target: %v", err)
	}
	duplicate, err := psvc.CreatePessoa(ctx, pessoas.Principal{PessoaID: "uid-catalogo", Roles: map[string]string{"almoco": "voluntario"}},
		pessoas.CreatePessoaPayload{Name: "Membro Sweep Duplicada"})
	if err != nil {
		t.Fatalf("criar duplicate: %v", err)
	}
	membroDupID := seedMembroReconcile(t, client, duplicate.ID, "2021-01-01")

	now := time.Now().UTC()
	if _, err := client.Collection(pessoas.Collection).Doc(duplicate.ID).Update(ctx, []firestore.Update{
		{Path: "mergedInto", Value: target.ID},
		{Path: "mergedAt", Value: now},
	}); err != nil {
		t.Fatalf("tombstoning duplicate: %v", err)
	}
	clearCollection(t, client, "audit")

	svc := NewService(client)
	reapontadas, residuo := svc.reconcileSweep(ctx, pessoas.Principal{PessoaID: "uid-gestao"}, target.ID, duplicate.ID)

	if reapontadas.Membros != 1 {
		t.Errorf("reapontadas.Membros = %d, esperava 1", reapontadas.Membros)
	}
	// Passo 22 (auditoria R3) + Passo 19 (af-passes-prescricoes, 2026-08-20):
	// zero-value correto p/ 9 campos — só membro foi semeado, nenhuma
	// prescrição/passe entra no cenário.
	if residuo != (Referencias{}) {
		t.Errorf("residuo = %+v, esperava zero-value (convergiu)", residuo)
	}

	membroSnap, err := client.Collection(membros.Collection).Doc(membroDupID).Get(ctx)
	if err != nil {
		t.Fatalf("get membro: %v", err)
	}
	if membroSnap.Data()["pessoaId"] != target.ID {
		t.Errorf("membro.pessoaId = %v, esperava %s (re-apontado)", membroSnap.Data()["pessoaId"], target.ID)
	}
}

// TestIntegration_ReconcileSweep_MembroRetardatario_TargetJaTemMembro cobre o
// ramo (b) de D5: target já tem Membro → a rodada NÃO escreve nada no membro
// da duplicata (re-apontar criaria dois registros de filiação para a mesma
// pessoa, o mesmo estado que CreateMembro rejeita com 409); ele conta como
// resíduo do tipo membros.
func TestIntegration_ReconcileSweep_MembroRetardatario_TargetJaTemMembro(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, membros.Collection)
	clearCollection(t, client, pessoas.Collection)
	clearCollection(t, client, "audit")
	ctx := context.Background()

	psvc := pessoas.NewService(client)
	target, err := psvc.CreatePessoa(ctx, pessoas.Principal{PessoaID: "uid-catalogo", Roles: map[string]string{"almoco": "voluntario"}},
		pessoas.CreatePessoaPayload{Name: "Membro Sweep Alvo Com Membro"})
	if err != nil {
		t.Fatalf("criar target: %v", err)
	}
	duplicate, err := psvc.CreatePessoa(ctx, pessoas.Principal{PessoaID: "uid-catalogo", Roles: map[string]string{"almoco": "voluntario"}},
		pessoas.CreatePessoaPayload{Name: "Membro Sweep Duplicada Bloqueada"})
	if err != nil {
		t.Fatalf("criar duplicate: %v", err)
	}
	seedMembroReconcile(t, client, target.ID, "2022-01-01")
	membroDupID := seedMembroReconcile(t, client, duplicate.ID, "2020-01-01")

	now := time.Now().UTC()
	if _, err := client.Collection(pessoas.Collection).Doc(duplicate.ID).Update(ctx, []firestore.Update{
		{Path: "mergedInto", Value: target.ID},
		{Path: "mergedAt", Value: now},
	}); err != nil {
		t.Fatalf("tombstoning duplicate: %v", err)
	}
	membroDupSnapAntes, err := client.Collection(membros.Collection).Doc(membroDupID).Get(ctx)
	if err != nil {
		t.Fatalf("get membro antes: %v", err)
	}
	updatedAtAntes := membroDupSnapAntes.Data()["updatedAt"]
	clearCollection(t, client, "audit")

	svc := NewService(client)
	reapontadas, residuo := svc.reconcileSweep(ctx, pessoas.Principal{PessoaID: "uid-gestao"}, target.ID, duplicate.ID)

	if reapontadas.Membros != 0 {
		t.Errorf("reapontadas.Membros = %d, esperava 0 (target já tem membro — bloqueado)", reapontadas.Membros)
	}
	if residuo.Membros != 1 {
		t.Errorf("residuo.Membros = %d, esperava 1", residuo.Membros)
	}

	membroDupSnapDepois, err := client.Collection(membros.Collection).Doc(membroDupID).Get(ctx)
	if err != nil {
		t.Fatalf("get membro depois: %v", err)
	}
	if membroDupSnapDepois.Data()["pessoaId"] != duplicate.ID {
		t.Errorf("membro da duplicata foi re-apontado — esperava permanecer em %s (bloqueado por target já ter membro)", duplicate.ID)
	}
	if membroDupSnapDepois.Data()["updatedAt"] != updatedAtAntes {
		t.Errorf("membro da duplicata foi escrito (updatedAt mudou) — esperava nenhuma escrita")
	}
}

// TestIntegration_ReconcileSweep_ResiduoDiscriminadoPorTipo planta uma
// retardatária de tipo DIFERENTE em cada classe e força o teto de rodadas
// (sem convergir) para provar que Residuo discrimina por tipo — um teste que
// só somasse o total passaria com os tipos trocados (D7/Analyst).
//
// Forçar resíduo sem convergência: o membro retardatário bloqueado (target já
// tem membro) nunca converge — a rodada sempre encontra o mesmo membro
// pendente até esgotar as 3 rodadas do sweep. Reserva/agendamento/login são
// plantados de propósito para convergirem (Reapontadas > 0) na mesma
// primeira rodada em que o membro fica bloqueado, e o resíduo final é medido
// pelo estado real: reserva/agendamento/login = 0 (já re-apontados), membro = 1.
func TestIntegration_ReconcileSweep_ResiduoDiscriminadoPorTipo(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearEventosAndReservas(t, client)
	clearCollection(t, client, atendimento.Collection)
	clearCollection(t, client, "users")
	clearCollection(t, client, membros.Collection)
	clearCollection(t, client, pessoas.Collection)
	clearCollection(t, client, "audit")
	ctx := context.Background()

	psvc := pessoas.NewService(client)
	target, err := psvc.CreatePessoa(ctx, pessoas.Principal{PessoaID: "uid-catalogo", Roles: map[string]string{"almoco": "voluntario"}},
		pessoas.CreatePessoaPayload{Name: "Residuo Alvo"})
	if err != nil {
		t.Fatalf("criar target: %v", err)
	}
	duplicate, err := psvc.CreatePessoa(ctx, pessoas.Principal{PessoaID: "uid-catalogo", Roles: map[string]string{"almoco": "voluntario"}},
		pessoas.CreatePessoaPayload{Name: "Residuo Duplicada"})
	if err != nil {
		t.Fatalf("criar duplicate: %v", err)
	}
	seedMembroReconcile(t, client, target.ID, "2022-01-01") // target já tem membro → duplicata nunca converge
	seedMembroReconcile(t, client, duplicate.ID, "2020-01-01")

	now := time.Now().UTC()
	if _, err := client.Collection(pessoas.Collection).Doc(duplicate.ID).Update(ctx, []firestore.Update{
		{Path: "mergedInto", Value: target.ID},
		{Path: "mergedAt", Value: now},
	}); err != nil {
		t.Fatalf("tombstoning duplicate: %v", err)
	}

	almocoSvc := almoco.NewService(client)
	loc, _ := time.LoadLocation("America/Toronto")
	dataEvento := time.Now().In(loc).AddDate(0, 0, 11).Format("2006-01-02")
	ev, err := almocoSvc.CreateEvento(ctx, pessoas.Principal{PessoaID: "uid-almoco", Roles: map[string]string{"almoco": "voluntario"}}, almoco.CreateEventoPayload{
		Date: dataEvento, PrecoAdulto: ptrInt(2500), PrecoInfantil: ptrInt(1000), PrecoPote: ptrInt(1500),
		PrecoTakeoutCompleto: ptrInt(2300), MeatCapacity: ptrInt(90), VeganCapacity: ptrInt(10),
	})
	if err != nil {
		t.Fatalf("criar evento: %v", err)
	}
	rsvRef := client.Collection(almoco.EventosCollection).Doc(ev.ID).Collection(almoco.ReservasSubcollection).NewDoc()
	if _, err := rsvRef.Create(ctx, map[string]interface{}{
		"name": "Residuo Reserva", "pessoaId": duplicate.ID, "createdAt": now, "updatedAt": now, "createdBy": "seed",
	}); err != nil {
		t.Fatalf("plantar reserva: %v", err)
	}
	agRef := client.Collection(atendimento.Collection).NewDoc()
	if _, err := agRef.Create(ctx, map[string]interface{}{
		"name": "Residuo AG", "pessoaId": duplicate.ID, "date": time.Now().In(loc).Format("2006-01-02"),
		"status": "walk-in", "createdAt": now, "updatedAt": now, "createdBy": "seed",
	}); err != nil {
		t.Fatalf("plantar agendamento: %v", err)
	}
	if _, err := client.Collection("users").Doc("uid-residuo-login").Set(ctx, map[string]interface{}{
		"uid": "uid-residuo-login", "pessoaId": duplicate.ID, "createdAt": now, "lastLoginAt": now,
	}); err != nil {
		t.Fatalf("plantar login: %v", err)
	}
	clearCollection(t, client, "audit")

	svc := NewService(client)
	_, residuo := svc.reconcileSweep(ctx, pessoas.Principal{PessoaID: "uid-gestao"}, target.ID, duplicate.ID)

	if residuo.Reservas != 0 {
		t.Errorf("residuo.Reservas = %d, esperava 0 (convergiu)", residuo.Reservas)
	}
	if residuo.Agendamentos != 0 {
		t.Errorf("residuo.Agendamentos = %d, esperava 0 (convergiu)", residuo.Agendamentos)
	}
	if residuo.Logins != 0 {
		t.Errorf("residuo.Logins = %d, esperava 0 (convergiu)", residuo.Logins)
	}
	if residuo.Membros != 1 {
		t.Errorf("residuo.Membros = %d, esperava 1 (bloqueado — target já tem membro)", residuo.Membros)
	}
}

func ptrInt(n int) *int { return &n }
