package membros

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"cloud.google.com/go/firestore"

	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
	"github.com/jassg-to/e-vinha/backend/internal/testsupport"
)

// Integration tests que exercitam transação/batch real contra o emulador
// Firestore em localhost:8080. Dão Skip quando inalcançável (AD-008). Rodar
// com FIRESTORE_EMULATOR_HOST setado (AD-011 — via `just test`). Testes de
// permissão/validação/funções puras vivem em service_test.go e rodam sempre.
//
// now é fixado (19/07/2026, ano corrente 2026) para que os bounds de
// renovação (retroativa/antecipada/virada de ano) sejam determinísticos —
// não dependem da data real de execução do teste.

var fixedTestNow = time.Date(2026, 7, 19, 12, 0, 0, 0, time.UTC)

func newTestClient(t *testing.T) *firestore.Client {
	t.Helper()
	return testsupport.NewClient(t)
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

func testService(client *firestore.Client) *Service {
	return &Service{fs: client, now: fixedNow(fixedTestNow)}
}

// createTestPessoa cria uma Pessoa no catálogo via pessoas.Service (mesmo
// caminho de produção) para servir de vínculo aos testes de membros.
func createTestPessoa(t *testing.T, client *firestore.Client, name string, nicknames []string) string {
	t.Helper()
	psvc := pessoas.NewService(client)
	p, err := psvc.CreatePessoa(context.Background(),
		pessoas.Principal{PessoaID: "uid-catalogo", Roles: map[string]string{"atendimento": "voluntario"}},
		pessoas.CreatePessoaPayload{Name: name, Nicknames: nicknames})
	if err != nil {
		t.Fatalf("createTestPessoa(%s): %v", name, err)
	}
	return p.ID
}

// createTestPessoaComTelefone é o mesmo helper com telefone — usado onde a
// asserção é sobre a visibilidade do `contact` no MembroView (P8), que só é
// significativa se a Pessoa de fato tiver um.
func createTestPessoaComTelefone(t *testing.T, client *firestore.Client, name, contact string) string {
	t.Helper()
	psvc := pessoas.NewService(client)
	p, err := psvc.CreatePessoa(context.Background(),
		pessoas.Principal{PessoaID: "uid-catalogo", Roles: map[string]string{"atendimento": "voluntario"}},
		pessoas.CreatePessoaPayload{Name: name, Contact: &contact})
	if err != nil {
		t.Fatalf("createTestPessoaComTelefone(%s): %v", name, err)
	}
	return p.ID
}

func setup(t *testing.T) (*firestore.Client, *Service) {
	client := newTestClient(t)
	clearCollection(t, client, Collection)
	clearCollection(t, client, pessoas.Collection)
	clearCollection(t, client, "audit")
	return client, testService(client)
}

// lastAuditAction devolve a entrada de audit mais recente por timestamp —
// Documents(ctx).GetAll() sem OrderBy não garante ordem de inserção.
func lastAuditAction(t *testing.T, client *firestore.Client) map[string]interface{} {
	t.Helper()
	snaps, err := client.Collection("audit").OrderBy("timestamp", firestore.Asc).Documents(context.Background()).GetAll()
	if err != nil {
		t.Fatalf("listar audit: %v", err)
	}
	if len(snaps) == 0 {
		t.Fatalf("esperava ao menos 1 audit, veio 0")
	}
	return snaps[len(snaps)-1].Data()
}

func TestIntegration_CreateMembro_AuditInSameTx(t *testing.T) {
	client, svc := setup(t)
	defer client.Close()
	ctx := context.Background()

	pid := createTestPessoa(t, client, "José Silva", nil)
	clearCollection(t, client, "audit") // descarta o audit da criação da Pessoa — foco no audit do Membro

	view, err := svc.CreateMembro(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: secretarioRoles()}, CreateMembroPayload{PessoaID: pid})
	if err != nil {
		t.Fatalf("CreateMembro: %v", err)
	}
	if view.Name != "José Silva" {
		t.Errorf("Name = %q, esperava José Silva", view.Name)
	}
	if !view.EmDia {
		t.Errorf("esperava emDia=true (registrado no ano corrente)")
	}
	if view.DataRegistro != "2026-07-19" {
		t.Errorf("DataRegistro = %q, esperava default hoje 2026-07-19", view.DataRegistro)
	}

	snap, err := client.Collection(Collection).Doc(view.ID).Get(ctx)
	if err != nil {
		t.Fatalf("get membro: %v", err)
	}
	if snap.Data()["pessoaId"] != pid {
		t.Errorf("pessoaId persistido = %v, esperava %s", snap.Data()["pessoaId"], pid)
	}

	audits, err := client.Collection("audit").Documents(ctx).GetAll()
	if err != nil {
		t.Fatalf("listar audit: %v", err)
	}
	if len(audits) != 1 {
		t.Fatalf("esperava 1 audit, veio %d", len(audits))
	}
	data := audits[0].Data()
	if data["entityType"] != "membro" {
		t.Errorf("entityType = %v, esperava membro", data["entityType"])
	}
	if data["targetId"] != view.ID {
		t.Errorf("targetId = %v, esperava %s", data["targetId"], view.ID)
	}
}

// TestIntegration_CreateMembro_CreatedByIsPessoaID é a regressão do retrofit
// de autoria da P5 (catalogo-pessoas-autorizacao, Step 34): o autor gravado é
// a Pessoa do ator, nunca o uid do login. O Principal leva UID e PessoaID
// DISTINTOS de propósito — com um dos dois vazio a asserção passaria mesmo se
// o service gravasse o campo errado.
func TestIntegration_CreateMembro_CreatedByIsPessoaID(t *testing.T) {
	client, svc := setup(t)
	defer client.Close()
	ctx := context.Background()

	pid := createTestPessoa(t, client, "Joana Autoria", nil)
	clearCollection(t, client, "audit") // descarta o audit da criação da Pessoa

	pr := pessoas.Principal{
		UID:      "uid-do-login",
		PessoaID: "pessoa-do-ator",
		Nome:     "Ator P5",
		Roles:    secretarioRoles(),
	}
	view, err := svc.CreateMembro(ctx, pr, CreateMembroPayload{PessoaID: pid})
	if err != nil {
		t.Fatalf("CreateMembro: %v", err)
	}
	if view.CreatedBy != pr.PessoaID {
		t.Errorf("CreatedBy = %q, esperava o pessoaId %q", view.CreatedBy, pr.PessoaID)
	}
	if view.CreatedBy == pr.UID {
		t.Errorf("CreatedBy gravou o uid %q — a autoria é da Pessoa (D8)", pr.UID)
	}

	// Persistido no doc, não só no retorno. `pid` (a Pessoa do MEMBRO) é
	// diferente de `pr.PessoaID` (a Pessoa do ATOR) de propósito: os dois
	// campos não podem ser confundidos um com o outro.
	snap, err := client.Collection(Collection).Doc(view.ID).Get(ctx)
	if err != nil {
		t.Fatalf("get membro: %v", err)
	}
	if snap.Data()["createdBy"] != pr.PessoaID {
		t.Errorf("createdBy persistido = %v, esperava %s", snap.Data()["createdBy"], pr.PessoaID)
	}
	if snap.Data()["pessoaId"] != pid {
		t.Errorf("pessoaId persistido = %v, esperava %s (a Pessoa do membro, não a do ator)", snap.Data()["pessoaId"], pid)
	}

	// O ator do audit é a mesma Pessoa, com o nome em snapshot (D8).
	data := lastAuditAction(t, client)
	if data["actorPessoaId"] != pr.PessoaID {
		t.Errorf("actorPessoaId = %v, esperava %s", data["actorPessoaId"], pr.PessoaID)
	}
	if data["actorNome"] != pr.Nome {
		t.Errorf("actorNome = %v, esperava %s", data["actorNome"], pr.Nome)
	}
}

func TestIntegration_CreateMembro_DuplicatePessoa_Returns409(t *testing.T) {
	client, svc := setup(t)
	defer client.Close()
	ctx := context.Background()

	pid := createTestPessoa(t, client, "Maria Duplicada", nil)
	if _, err := svc.CreateMembro(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: secretarioRoles()}, CreateMembroPayload{PessoaID: pid}); err != nil {
		t.Fatalf("primeira criação: %v", err)
	}
	_, err := svc.CreateMembro(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: secretarioRoles()}, CreateMembroPayload{PessoaID: pid})
	expectHTTPError(t, err, 409)
}

// D16/R2-B1: CreateMembro rejeita vínculo com Pessoa tombstoned, mesmo que o
// documento exista — o mergedInto que sangra é exatamente este: sem a
// checagem, a pessoa canônica ganharia um SEGUNDO Membro, quebrando BR-MBR-001
// "em todo estado observável" (Analyst.md). Nenhum Membro deve ser criado.
func TestIntegration_CreateMembro_PessoaTombstoned_Returns400_SemCriarMembro(t *testing.T) {
	client, svc := setup(t)
	defer client.Close()
	ctx := context.Background()

	pid := createTestPessoa(t, client, "Mesclada Fantasma", nil)
	if _, err := client.Collection(pessoas.Collection).Doc(pid).Update(ctx, []firestore.Update{
		{Path: "mergedInto", Value: "pessoa-canonica-x"},
	}); err != nil {
		t.Fatalf("tombstoning pessoa: %v", err)
	}

	_, err := svc.CreateMembro(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: secretarioRoles()}, CreateMembroPayload{PessoaID: pid})
	expectHTTPError(t, err, 400)

	snaps, err := client.Collection(Collection).Documents(ctx).GetAll()
	if err != nil {
		t.Fatalf("listar membros: %v", err)
	}
	if len(snaps) != 0 {
		t.Fatalf("esperava 0 Membro criado após rejeição de tombstone, veio %d — BR-MBR-001 quebrada", len(snaps))
	}
}

func TestIntegration_CreateMembro_PessoaNaoEncontrada_Returns400(t *testing.T) {
	client, svc := setup(t)
	defer client.Close()
	ctx := context.Background()

	_, err := svc.CreateMembro(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: secretarioRoles()}, CreateMembroPayload{PessoaID: "id-inexistente"})
	expectHTTPError(t, err, 400)
}

func TestIntegration_RegistrarRenovacao_AppendAndAudit(t *testing.T) {
	client, svc := setup(t)
	defer client.Close()
	ctx := context.Background()

	pid := createTestPessoa(t, client, "Carlos Antigo", nil)
	m, err := svc.CreateMembro(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: secretarioRoles()},
		CreateMembroPayload{PessoaID: pid, DataRegistro: strPtr("2020-06-01")})
	if err != nil {
		t.Fatalf("CreateMembro: %v", err)
	}
	if m.EmDia {
		t.Fatalf("esperava emDia=false logo após criar com registro em 2020 (sem renovação do ano corrente)")
	}

	updated, err := svc.RegistrarRenovacao(ctx, pessoas.Principal{PessoaID: "uid-2", Roles: voluntarioRoles()}, m.ID, RenovacaoPayload{Ano: 2026})
	if err != nil {
		t.Fatalf("RegistrarRenovacao: %v", err)
	}
	if !updated.EmDia {
		t.Fatalf("esperava emDia=true após renovar o ano corrente")
	}
	if len(updated.Renovacoes) != 1 || updated.Renovacoes[0].Ano != 2026 {
		t.Fatalf("esperava 1 renovação de 2026, veio %v", updated.Renovacoes)
	}
	if updated.Renovacoes[0].Data != "2026-07-19" {
		t.Errorf("data da renovação = %q, esperava default hoje", updated.Renovacoes[0].Data)
	}

	audit := lastAuditAction(t, client)
	if audit["entityType"] != "membro" {
		t.Errorf("entityType = %v, esperava membro", audit["entityType"])
	}
	action, _ := audit["action"].(string)
	if action != "renovação registrada: Carlos Antigo 2026" {
		t.Errorf("action = %q, esperava 'renovação registrada: Carlos Antigo 2026'", action)
	}
}

func TestIntegration_RegistrarRenovacao_Duplicata_Returns409(t *testing.T) {
	client, svc := setup(t)
	defer client.Close()
	ctx := context.Background()

	pid := createTestPessoa(t, client, "Duplicata Renovação", nil)
	m, err := svc.CreateMembro(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: secretarioRoles()},
		CreateMembroPayload{PessoaID: pid, DataRegistro: strPtr("2020-06-01")})
	if err != nil {
		t.Fatalf("CreateMembro: %v", err)
	}
	if _, err := svc.RegistrarRenovacao(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: voluntarioRoles()}, m.ID, RenovacaoPayload{Ano: 2024}); err != nil {
		t.Fatalf("primeira renovação: %v", err)
	}
	_, err = svc.RegistrarRenovacao(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: voluntarioRoles()}, m.ID, RenovacaoPayload{Ano: 2024})
	expectHTTPError(t, err, 409)
}

func TestIntegration_RegistrarRenovacao_AnoDeRegistro_Duplicata(t *testing.T) {
	client, svc := setup(t)
	defer client.Close()
	ctx := context.Background()

	pid := createTestPessoa(t, client, "Registro Corrente", nil)
	// DataRegistro default = hoje (ano corrente 2026) — renovar 2026 é duplicata.
	m, err := svc.CreateMembro(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: secretarioRoles()}, CreateMembroPayload{PessoaID: pid})
	if err != nil {
		t.Fatalf("CreateMembro: %v", err)
	}
	_, err = svc.RegistrarRenovacao(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: voluntarioRoles()}, m.ID, RenovacaoPayload{Ano: 2026})
	expectHTTPError(t, err, 409)
}

func TestIntegration_RegistrarRenovacao_RetroativaEAntecipada(t *testing.T) {
	client, svc := setup(t)
	defer client.Close()
	ctx := context.Background()

	pid := createTestPessoa(t, client, "Retro Antecipada", nil)
	m, err := svc.CreateMembro(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: secretarioRoles()},
		CreateMembroPayload{PessoaID: pid, DataRegistro: strPtr("2020-01-01")})
	if err != nil {
		t.Fatalf("CreateMembro: %v", err)
	}

	// Retroativa (2022 >= ano de registro 2020).
	if _, err := svc.RegistrarRenovacao(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: voluntarioRoles()}, m.ID, RenovacaoPayload{Ano: 2022}); err != nil {
		t.Fatalf("renovação retroativa: %v", err)
	}
	// Antecipada (2027 == ano corrente 2026 + 1).
	if _, err := svc.RegistrarRenovacao(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: voluntarioRoles()}, m.ID, RenovacaoPayload{Ano: 2027}); err != nil {
		t.Fatalf("renovação antecipada: %v", err)
	}
	// Além do seguinte (2028 == ano corrente 2026 + 2) → rejeitada.
	_, err = svc.RegistrarRenovacao(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: voluntarioRoles()}, m.ID, RenovacaoPayload{Ano: 2028})
	expectHTTPError(t, err, 400)
	// Anterior ao registro (2019 < 2020) → rejeitada.
	_, err = svc.RegistrarRenovacao(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: voluntarioRoles()}, m.ID, RenovacaoPayload{Ano: 2019})
	expectHTTPError(t, err, 400)
}

func TestIntegration_ListMembros_EmDiaDerivadoEJoinComPessoa(t *testing.T) {
	client, svc := setup(t)
	defer client.Close()
	ctx := context.Background()

	pidEmDia := createTestPessoa(t, client, "Ana Em Dia", []string{"Aninha"})
	pidPendente := createTestPessoa(t, client, "Bruno Pendente", nil)

	if _, err := svc.CreateMembro(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: secretarioRoles()}, CreateMembroPayload{PessoaID: pidEmDia}); err != nil {
		t.Fatalf("create Ana: %v", err)
	}
	if _, err := svc.CreateMembro(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: secretarioRoles()},
		CreateMembroPayload{PessoaID: pidPendente, DataRegistro: strPtr("2020-01-01")}); err != nil {
		t.Fatalf("create Bruno: %v", err)
	}

	views, err := svc.ListMembros(ctx, secretarioRoles())
	if err != nil {
		t.Fatalf("ListMembros: %v", err)
	}
	if len(views) != 2 {
		t.Fatalf("esperava 2 membros, veio %d", len(views))
	}
	// Ordenado por nome: Ana antes de Bruno.
	if views[0].Name != "Ana Em Dia" || views[1].Name != "Bruno Pendente" {
		t.Fatalf("esperava ordem [Ana, Bruno], veio [%s, %s]", views[0].Name, views[1].Name)
	}
	if !views[0].EmDia {
		t.Errorf("Ana: esperava emDia=true (registrada no ano corrente)")
	}
	if views[1].EmDia {
		t.Errorf("Bruno: esperava emDia=false (registrado em 2020, sem renovação)")
	}
	if len(views[0].Nicknames) != 1 || views[0].Nicknames[0] != "Aninha" {
		t.Errorf("Nicknames = %v, esperava [Aninha] via join com Pessoa", views[0].Nicknames)
	}
}

func TestIntegration_UpdateMembro_EnderecoNullLimpaEAudit(t *testing.T) {
	client, svc := setup(t)
	defer client.Close()
	ctx := context.Background()

	pid := createTestPessoa(t, client, "Endereco Update", nil)
	m, err := svc.CreateMembro(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: secretarioRoles()},
		CreateMembroPayload{PessoaID: pid, Endereco: strPtr("Rua Antiga, 1")})
	if err != nil {
		t.Fatalf("CreateMembro: %v", err)
	}
	if m.Endereco == nil || *m.Endereco != "Rua Antiga, 1" {
		t.Fatalf("esperava endereco 'Rua Antiga, 1' na criação (secretario vê), veio %v", m.Endereco)
	}

	updated, err := svc.UpdateMembro(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: secretarioRoles()}, m.ID,
		UpdateMembroPayload{Endereco: json.RawMessage(`null`), AutorizaImagem: boolPtr(true)})
	if err != nil {
		t.Fatalf("UpdateMembro: %v", err)
	}
	if updated.Endereco == nil || *updated.Endereco != "" {
		t.Fatalf("esperava endereco limpo (''), veio %v", updated.Endereco)
	}
	if !updated.AutorizaImagem {
		t.Errorf("esperava autorizaImagem=true após update")
	}

	snap, err := client.Collection(Collection).Doc(m.ID).Get(ctx)
	if err != nil {
		t.Fatalf("get membro: %v", err)
	}
	if snap.Data()["endereco"] != "" {
		t.Errorf("endereco persistido = %v, esperava ''", snap.Data()["endereco"])
	}

	audit := lastAuditAction(t, client)
	action, _ := audit["action"].(string)
	if action != "membro atualizado: Endereco Update" {
		t.Errorf("action = %q, esperava 'membro atualizado: Endereco Update'", action)
	}
}

// TestIntegration_UpdateMembro_Telefone_TresEstados cobre a semântica AD-003
// (ausente=no-op, null=limpa, valor=seta) para o campo NOVO — mesmo padrão
// de endereco, mas testado em separado porque é campo próprio (D4).
func TestIntegration_UpdateMembro_Telefone_TresEstados(t *testing.T) {
	client, svc := setup(t)
	defer client.Close()
	ctx := context.Background()
	secretario := pessoas.Principal{PessoaID: "uid-sec", Roles: secretarioRoles()}

	pid := createTestPessoa(t, client, "Telefone Tres Estados", nil)
	m, err := svc.CreateMembro(ctx, secretario, CreateMembroPayload{PessoaID: pid, Telefone: strPtr("+15145551111")})
	if err != nil {
		t.Fatalf("CreateMembro: %v", err)
	}
	if m.Telefone == nil || *m.Telefone != "+15145551111" {
		t.Fatalf("esperava telefone '+15145551111' na criação, veio %v", m.Telefone)
	}

	// valor: seta um telefone diferente.
	updated, err := svc.UpdateMembro(ctx, secretario, m.ID, UpdateMembroPayload{Telefone: json.RawMessage(`"+15145552222"`)})
	if err != nil {
		t.Fatalf("UpdateMembro (valor): %v", err)
	}
	if updated.Telefone == nil || *updated.Telefone != "+15145552222" {
		t.Fatalf("esperava telefone '+15145552222', veio %v", updated.Telefone)
	}

	// null: limpa.
	limpo, err := svc.UpdateMembro(ctx, secretario, m.ID, UpdateMembroPayload{Telefone: json.RawMessage(`null`)})
	if err != nil {
		t.Fatalf("UpdateMembro (null): %v", err)
	}
	if limpo.Telefone == nil || *limpo.Telefone != "" {
		t.Fatalf("esperava telefone limpo (''), veio %v", limpo.Telefone)
	}
	snap, err := client.Collection(Collection).Doc(m.ID).Get(ctx)
	if err != nil {
		t.Fatalf("get membro: %v", err)
	}
	if snap.Data()["telefone"] != "" {
		t.Errorf("telefone persistido = %v, esperava ''", snap.Data()["telefone"])
	}

	// ausente: no-op — reseta para um valor conhecido e confirma que um PATCH
	// sem telefone não mexe nele.
	if _, err := svc.UpdateMembro(ctx, secretario, m.ID, UpdateMembroPayload{Telefone: json.RawMessage(`"+15145553333"`)}); err != nil {
		t.Fatalf("UpdateMembro (reset): %v", err)
	}
	ausente, err := svc.UpdateMembro(ctx, secretario, m.ID, UpdateMembroPayload{Endereco: json.RawMessage(`"Rua Nova"`)})
	if err != nil {
		t.Fatalf("UpdateMembro (só endereco): %v", err)
	}
	if ausente.Telefone == nil || *ausente.Telefone != "+15145553333" {
		t.Fatalf("PATCH de endereco sem telefone não pode mexer no telefone — esperava '+15145553333', veio %v", ausente.Telefone)
	}
}

// TestIntegration_UpdateMembro_SoTelefonePresente_NaoEhNoOp prova que o
// early-return (nenhum campo presente → 200 sem I/O) NÃO dispara quando só
// `telefone` está presente — a condição precisa considerar os TRÊS campos
// (endereco, telefone, autorizaImagem), não só os dois antigos.
func TestIntegration_UpdateMembro_SoTelefonePresente_NaoEhNoOp(t *testing.T) {
	client, svc := setup(t)
	defer client.Close()
	ctx := context.Background()
	secretario := pessoas.Principal{PessoaID: "uid-sec", Roles: secretarioRoles()}

	pid := createTestPessoa(t, client, "So Telefone Presente", nil)
	m, err := svc.CreateMembro(ctx, secretario, CreateMembroPayload{PessoaID: pid})
	if err != nil {
		t.Fatalf("CreateMembro: %v", err)
	}
	clearCollection(t, client, "audit")

	updated, err := svc.UpdateMembro(ctx, secretario, m.ID, UpdateMembroPayload{Telefone: json.RawMessage(`"+15145554444"`)})
	if err != nil {
		t.Fatalf("UpdateMembro (só telefone): %v", err)
	}
	if updated.Telefone == nil || *updated.Telefone != "+15145554444" {
		t.Fatalf("esperava telefone gravado mesmo sendo o único campo do PATCH, veio %v", updated.Telefone)
	}
	// Gerou audit — prova de que o early-return NÃO disparou.
	audits, err := client.Collection("audit").Documents(ctx).GetAll()
	if err != nil {
		t.Fatalf("listar audit: %v", err)
	}
	if len(audits) != 1 {
		t.Fatalf("esperava 1 audit (PATCH aplicado, não early-return), veio %d", len(audits))
	}
}

// TestIntegration_RegistrarRenovacao_PreservaTelefone: RegistrarRenovacao
// regrava o documento INTEIRO via tx.Set(ref, MembroData(m)) por outro
// motivo (a cura de carona, A4) — se SnapToMembro esquecesse de ler
// `telefone`, essa regravação apagaria o campo em silêncio (R2-N3).
func TestIntegration_RegistrarRenovacao_PreservaTelefone(t *testing.T) {
	client, svc := setup(t)
	defer client.Close()
	ctx := context.Background()

	pid := createTestPessoa(t, client, "Renovacao Preserva Telefone", nil)
	// DataRegistro no passado (fixedTestNow é 2026-07-19): renovar o ANO
	// CORRENTE só é aceito se ele ainda não estiver coberto pelo próprio
	// registro (renovacaoDuplicada trata ano==anoRegistro como duplicata).
	m, err := svc.CreateMembro(ctx, pessoas.Principal{PessoaID: "uid-sec", Roles: secretarioRoles()},
		CreateMembroPayload{PessoaID: pid, Telefone: strPtr("+15145555555"), DataRegistro: strPtr("2020-01-01")})
	if err != nil {
		t.Fatalf("CreateMembro: %v", err)
	}

	renov, err := svc.RegistrarRenovacao(ctx, pessoas.Principal{PessoaID: "uid-vol", Roles: voluntarioRoles()}, m.ID, RenovacaoPayload{Ano: 2026})
	if err != nil {
		t.Fatalf("RegistrarRenovacao: %v", err)
	}
	// voluntario não vê o campo de volta (esperado), mas o valor PERSISTIDO
	// precisa ter sobrevivido — relido pelo secretario.
	_ = renov
	relido, err := svc.GetMembro(ctx, secretarioRoles(), m.ID)
	if err != nil {
		t.Fatalf("GetMembro pós-renovação: %v", err)
	}
	if relido.Telefone == nil || *relido.Telefone != "+15145555555" {
		t.Fatalf("telefone não sobreviveu à renovação (regravação via MembroData) — esperava '+15145555555', veio %v", relido.Telefone)
	}
}

func TestIntegration_DeleteMembro_AuditAndPessoaIntact(t *testing.T) {
	client, svc := setup(t)
	defer client.Close()
	ctx := context.Background()

	pid := createTestPessoa(t, client, "A Excluir", nil)
	m, err := svc.CreateMembro(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: secretarioRoles()}, CreateMembroPayload{PessoaID: pid})
	if err != nil {
		t.Fatalf("CreateMembro: %v", err)
	}

	if err := svc.DeleteMembro(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: secretarioRoles()}, m.ID); err != nil {
		t.Fatalf("DeleteMembro: %v", err)
	}

	_, err = client.Collection(Collection).Doc(m.ID).Get(ctx)
	if err == nil {
		t.Fatalf("esperava doc do membro removido")
	}

	pessoaSnap, err := client.Collection(pessoas.Collection).Doc(pid).Get(ctx)
	if err != nil || !pessoaSnap.Exists() {
		t.Fatalf("esperava Pessoa intacta no catálogo após exclusão do membro: %v", err)
	}

	audit := lastAuditAction(t, client)
	action, _ := audit["action"].(string)
	if action != "membro excluído: A Excluir" {
		t.Errorf("action = %q, esperava 'membro excluído: A Excluir'", action)
	}
}

// Finding 1 (EvalReport): o par unit+integration que o Architect (§Riscos 2)
// nomeou como gate do risco central — omissão de campos restritos para
// voluntario exercitada fim-a-fim (Create/List/Get/Renovacao), não só no unit
// puro de toView. Secretario semeia o endereço; voluntario nunca o vê de volta.
//
// P8: o campo restrito é só `endereco`. O `contact` é assertado no sentido
// oposto — voluntario TEM de vê-lo (BR-MBR-009 reescrita), senão alguém
// "restaura" o gate antigo e reintroduz a inconsistência com GET /pessoas.
func TestIntegration_Voluntario_OmiteCamposRestritosFimAFim(t *testing.T) {
	client, svc := setup(t)
	defer client.Close()
	ctx := context.Background()

	pid := createTestPessoaComTelefone(t, client, "Restrito Fim A Fim", "+14165551234")
	created, err := svc.CreateMembro(ctx, pessoas.Principal{PessoaID: "uid-sec", Roles: secretarioRoles()},
		CreateMembroPayload{PessoaID: pid, Endereco: strPtr("Rua Secreta, 42"), Telefone: strPtr("+15145550001"), DataRegistro: strPtr("2020-06-01")})
	if err != nil {
		t.Fatalf("CreateMembro (secretario): %v", err)
	}
	if created.Endereco == nil || *created.Endereco != "Rua Secreta, 42" {
		t.Fatalf("secretario deveria ver o endereço na criação, veio %v", created.Endereco)
	}
	if created.Telefone == nil || *created.Telefone != "+15145550001" {
		t.Fatalf("secretario deveria ver o telefone de filiação na criação, veio %v", created.Telefone)
	}

	assertOmitidos := func(label string, v *MembroView) {
		t.Helper()
		if v.Endereco != nil {
			t.Errorf("%s: esperava endereco nil para voluntario, veio %q", label, *v.Endereco)
		}
		if v.Telefone != nil {
			t.Errorf("%s: esperava telefone (filiação) nil para voluntario, veio %q", label, *v.Telefone)
		}
		if v.Contact == nil || *v.Contact != "+14165551234" {
			t.Errorf("%s: contact deveria ser visível a voluntario (P8), veio %v", label, v.Contact)
		}
		if v.Name != "Restrito Fim A Fim" {
			t.Errorf("%s: name deveria ser visível a voluntario, veio %q", label, v.Name)
		}
	}

	got, err := svc.GetMembro(ctx, voluntarioRoles(), created.ID)
	if err != nil {
		t.Fatalf("GetMembro (voluntario): %v", err)
	}
	assertOmitidos("GetMembro", got)

	list, err := svc.ListMembros(ctx, voluntarioRoles())
	if err != nil {
		t.Fatalf("ListMembros (voluntario): %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("esperava 1 membro na lista, veio %d", len(list))
	}
	assertOmitidos("ListMembros", list[0])

	// Fato aditivo é permitido a voluntario; a view devolvida continua filtrada.
	renov, err := svc.RegistrarRenovacao(ctx, pessoas.Principal{PessoaID: "uid-vol", Roles: voluntarioRoles()}, created.ID, RenovacaoPayload{Ano: 2026})
	if err != nil {
		t.Fatalf("RegistrarRenovacao (voluntario): %v", err)
	}
	assertOmitidos("RegistrarRenovacao", renov)

	// Voluntario também cria (requireMembros aceita qualquer valor) — o 201 sai filtrado.
	// BR-MBR-007 (agora também para telefone, D4): o voluntario PODE informar
	// o telefone no cadastro, mas não o vê de volta na resposta — mesma
	// assimetria já estabelecida para endereco.
	pid2 := createTestPessoaComTelefone(t, client, "Zeta Voluntario Cria", "+14165559876")
	vcreated, err := svc.CreateMembro(ctx, pessoas.Principal{PessoaID: "uid-vol", Roles: voluntarioRoles()},
		CreateMembroPayload{PessoaID: pid2, Endereco: strPtr("Rua Também Secreta, 7"), Telefone: strPtr("+15145559999")})
	if err != nil {
		t.Fatalf("CreateMembro (voluntario): %v", err)
	}
	if vcreated.Endereco != nil {
		t.Errorf("esperava endereco nil no 201 do voluntario, veio %q", *vcreated.Endereco)
	}
	if vcreated.Telefone != nil {
		t.Errorf("esperava telefone nil no 201 do voluntario (informou mas não vê de volta), veio %q", *vcreated.Telefone)
	}
	if vcreated.Contact == nil || *vcreated.Contact != "+14165559876" {
		t.Errorf("esperava contact visível no 201 do voluntario (P8), veio %v", vcreated.Contact)
	}
	// O valor foi GRAVADO mesmo sem aparecer na resposta ao voluntario — só o
	// secretario relendo prova que não foi silenciosamente descartado.
	relido, err := svc.GetMembro(ctx, secretarioRoles(), vcreated.ID)
	if err != nil {
		t.Fatalf("GetMembro (secretario, conferindo gravação): %v", err)
	}
	if relido.Telefone == nil || *relido.Telefone != "+15145559999" {
		t.Fatalf("telefone informado pelo voluntario não foi persistido — esperava '+15145559999', veio %v", relido.Telefone)
	}
}

// Finding 3 (EvalReport): PATCH sem nenhum campo presente → 200 com o doc
// atual e SEM audit (early-return antes do batch — service.go:578-581).
func TestIntegration_UpdateMembro_NoOp_RetornaDocAtualSemAudit(t *testing.T) {
	client, svc := setup(t)
	defer client.Close()
	ctx := context.Background()

	pid := createTestPessoa(t, client, "No-Op Update", nil)
	m, err := svc.CreateMembro(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: secretarioRoles()},
		CreateMembroPayload{PessoaID: pid, Endereco: strPtr("Rua Original, 9"), Telefone: strPtr("+15145550009"), AutorizaImagem: boolPtr(true)})
	if err != nil {
		t.Fatalf("CreateMembro: %v", err)
	}
	clearCollection(t, client, "audit") // isola: só interessa o efeito (nenhum) do no-op

	updated, err := svc.UpdateMembro(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: secretarioRoles()}, m.ID, UpdateMembroPayload{})
	if err != nil {
		t.Fatalf("UpdateMembro no-op: %v", err)
	}
	if updated.Endereco == nil || *updated.Endereco != "Rua Original, 9" {
		t.Errorf("esperava endereco inalterado, veio %v", updated.Endereco)
	}
	if updated.Telefone == nil || *updated.Telefone != "+15145550009" {
		t.Errorf("esperava telefone inalterado, veio %v", updated.Telefone)
	}
	if !updated.AutorizaImagem {
		t.Errorf("esperava autorizaImagem inalterado (true)")
	}

	audits, err := client.Collection("audit").Documents(ctx).GetAll()
	if err != nil {
		t.Fatalf("listar audit: %v", err)
	}
	if len(audits) != 0 {
		t.Errorf("esperava 0 audit no PATCH no-op, veio %d", len(audits))
	}
}

// Finding 4 (EvalReport): Update/Delete de membro inexistente → 404 (só Get e
// RegistrarRenovacao tinham o caso).
func TestIntegration_UpdateMembro_NotFound_Returns404(t *testing.T) {
	client, svc := setup(t)
	defer client.Close()
	ctx := context.Background()

	_, err := svc.UpdateMembro(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: secretarioRoles()}, "id-inexistente",
		UpdateMembroPayload{AutorizaImagem: boolPtr(true)})
	expectHTTPError(t, err, 404)
}

func TestIntegration_DeleteMembro_NotFound_Returns404(t *testing.T) {
	client, svc := setup(t)
	defer client.Close()
	ctx := context.Background()

	err := svc.DeleteMembro(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: secretarioRoles()}, "id-inexistente")
	expectHTTPError(t, err, 404)
}

func TestIntegration_GetMembro_NotFound_Returns404(t *testing.T) {
	client, svc := setup(t)
	defer client.Close()
	ctx := context.Background()

	_, err := svc.GetMembro(ctx, secretarioRoles(), "id-inexistente")
	expectHTTPError(t, err, 404)
}

func TestIntegration_RegistrarRenovacao_NotFound_Returns404(t *testing.T) {
	client, svc := setup(t)
	defer client.Close()
	ctx := context.Background()

	_, err := svc.RegistrarRenovacao(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: voluntarioRoles()}, "id-inexistente", RenovacaoPayload{Ano: 2026})
	expectHTTPError(t, err, 404)
}

// TestIntegration_Membro_Telefone_GravadoENormalizado cobre o passo 6 do
// telefone-padrao-busca-final: criar e atualizar gravam `telefone` em E.164
// (mesma regra de pessoas.NormalizarContato) e a resposta já devolve o valor
// normalizado; o que não é telefone canonizável fica como veio (só trim).
func TestIntegration_Membro_Telefone_GravadoENormalizado(t *testing.T) {
	client, svc := setup(t)
	defer client.Close()
	ctx := context.Background()
	secretario := pessoas.Principal{PessoaID: "uid-sec", Roles: secretarioRoles()}

	pid := createTestPessoa(t, client, "Telefone Normalizado", nil)
	m, err := svc.CreateMembro(ctx, secretario, CreateMembroPayload{PessoaID: pid, Telefone: strPtr(" (514) 555-1111 ")})
	if err != nil {
		t.Fatalf("CreateMembro: %v", err)
	}
	if m.Telefone == nil || *m.Telefone != "+15145551111" {
		t.Fatalf("telefone na criação = %v, esperava '+15145551111'", m.Telefone)
	}
	snap, err := client.Collection(Collection).Doc(m.ID).Get(ctx)
	if err != nil {
		t.Fatalf("get membro: %v", err)
	}
	if snap.Data()["telefone"] != "+15145551111" {
		t.Errorf("telefone persistido = %v, esperava '+15145551111'", snap.Data()["telefone"])
	}

	updated, err := svc.UpdateMembro(ctx, secretario, m.ID, UpdateMembroPayload{Telefone: json.RawMessage(`"514 555 2222"`)})
	if err != nil {
		t.Fatalf("UpdateMembro: %v", err)
	}
	if updated.Telefone == nil || *updated.Telefone != "+15145552222" {
		t.Fatalf("telefone na atualização = %v, esperava '+15145552222'", updated.Telefone)
	}

	naoCanonico, err := svc.UpdateMembro(ctx, secretario, m.ID, UpdateMembroPayload{Telefone: json.RawMessage(`"  Recado  "`)})
	if err != nil {
		t.Fatalf("UpdateMembro (livre): %v", err)
	}
	if naoCanonico.Telefone == nil || *naoCanonico.Telefone != "Recado" {
		t.Fatalf("telefone livre = %v, esperava 'Recado' (só trim)", naoCanonico.Telefone)
	}
}

// TestIntegration_Telefone_FormatadoVoluntarioNuncaRecebe (passo 10 do
// telefone-padrao-busca-final): o telefone de filiação digitado formatado é
// gravado E.164 e devolvido ao secretário nessa forma; o voluntário nunca o
// recebe, nem na criação, nem em Get, nem em List (BR-MBR-007/009).
func TestIntegration_Telefone_FormatadoVoluntarioNuncaRecebe(t *testing.T) {
	client, svc := setup(t)
	defer client.Close()
	ctx := context.Background()

	pid := createTestPessoaComTelefone(t, client, "Filiacao Formatada", "+14165551234")
	created, err := svc.CreateMembro(ctx, pessoas.Principal{PessoaID: "uid-sec", Roles: secretarioRoles()},
		CreateMembroPayload{PessoaID: pid, Telefone: strPtr("+1 (514) 555-0042")})
	if err != nil {
		t.Fatalf("CreateMembro: %v", err)
	}
	if created.Telefone == nil || *created.Telefone != "+15145550042" {
		t.Fatalf("secretário: telefone = %v, esperava '+15145550042'", created.Telefone)
	}

	got, err := svc.GetMembro(ctx, voluntarioRoles(), created.ID)
	if err != nil {
		t.Fatalf("GetMembro (voluntario): %v", err)
	}
	if got.Telefone != nil {
		t.Errorf("voluntário recebeu telefone de filiação em Get: %q", *got.Telefone)
	}
	list, err := svc.ListMembros(ctx, voluntarioRoles())
	if err != nil {
		t.Fatalf("ListMembros (voluntario): %v", err)
	}
	for _, v := range list {
		if v.Telefone != nil {
			t.Errorf("voluntário recebeu telefone de filiação em List: %q", *v.Telefone)
		}
	}
}
