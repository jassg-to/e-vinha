package membros

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

// Pure-logic tests: permissão e validação que retornam ANTES de qualquer I/O
// Firestore, mais as funções puras de bounds/toView. Rodam com client nil e
// NÃO dependem do emulator. Casos que exercitam I/O real (create+audit,
// unicidade, renovação persistida, join com Pessoa) vivem em
// membros_integration_test.go.
//
// Este arquivo está no package membros (não membros_test) para acessar campos
// não-exportados de Service (fs, now) e as funções internas de validação.

func voluntarioRoles() map[string]string      { return map[string]string{"membros": "voluntario"} }
func secretarioRoles() map[string]string      { return map[string]string{"membros": "secretario"} }
func atendimentoOnlyRoles() map[string]string { return map[string]string{"atendimento": "voluntario"} }

func strPtr(s string) *string { return &s }
func boolPtr(b bool) *bool    { return &b }

func fixedNow(t time.Time) func() time.Time {
	return func() time.Time { return t }
}

func expectHTTPError(t *testing.T, err error, code int) {
	t.Helper()
	if err == nil {
		t.Fatalf("esperava erro HTTP %d, veio nil", code)
	}
	he, ok := err.(*HTTPError)
	if !ok {
		t.Fatalf("esperava *HTTPError, veio %T (%v)", err, err)
	}
	if he.Code != code {
		t.Fatalf("esperava status %d, veio %d (%s)", code, he.Code, he.Message)
	}
}

// --- gates: roles.membros ausente → 403 antes de qualquer I/O (client nil seguro) ---

func TestCreateMembro_NoMembrosRoleForbidden(t *testing.T) {
	svc := &Service{}
	_, err := svc.CreateMembro(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: atendimentoOnlyRoles()}, CreateMembroPayload{PessoaID: "p1"})
	expectHTTPError(t, err, 403)
}

func TestListMembros_NoMembrosRoleForbidden(t *testing.T) {
	svc := &Service{}
	_, err := svc.ListMembros(context.Background(), map[string]string{})
	expectHTTPError(t, err, 403)
}

func TestGetMembro_NoMembrosRoleForbidden(t *testing.T) {
	svc := &Service{}
	_, err := svc.GetMembro(context.Background(), map[string]string{}, "m1")
	expectHTTPError(t, err, 403)
}

func TestRegistrarRenovacao_NoMembrosRoleForbidden(t *testing.T) {
	svc := &Service{}
	_, err := svc.RegistrarRenovacao(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: map[string]string{}}, "m1", RenovacaoPayload{Ano: 2026})
	expectHTTPError(t, err, 403)
}

// --- gates: PATCH/DELETE exigem roles.membros == "secretario" — voluntario 403 ---

func TestUpdateMembro_VoluntarioForbidden(t *testing.T) {
	svc := &Service{}
	_, err := svc.UpdateMembro(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: voluntarioRoles()}, "m1", UpdateMembroPayload{})
	expectHTTPError(t, err, 403)
}

func TestDeleteMembro_VoluntarioForbidden(t *testing.T) {
	svc := &Service{}
	err := svc.DeleteMembro(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: voluntarioRoles()}, "m1")
	expectHTTPError(t, err, 403)
}

func TestUpdateMembro_NoMembrosRoleForbidden(t *testing.T) {
	svc := &Service{}
	_, err := svc.UpdateMembro(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: map[string]string{}}, "m1", UpdateMembroPayload{})
	expectHTTPError(t, err, 403)
}

// --- parseNullableField: semântica PATCH (ausente/null/valor) + erro de decode ---

func TestParseNullableField_Ausente(t *testing.T) {
	present, value, err := parseNullableField(nil)
	if err != nil || present || value != nil {
		t.Fatalf("esperava (false, nil, nil) para ausente, veio (%v, %v, %v)", present, value, err)
	}
}

func TestParseNullableField_NullLimpa(t *testing.T) {
	present, value, err := parseNullableField(json.RawMessage(`null`))
	if err != nil || !present || value != nil {
		t.Fatalf("esperava (true, nil, nil) para null explícito, veio (%v, %v, %v)", present, value, err)
	}
}

func TestParseNullableField_ValorSeta(t *testing.T) {
	present, value, err := parseNullableField(json.RawMessage(`"Rua X, 1"`))
	if err != nil || !present || value == nil || *value != "Rua X, 1" {
		t.Fatalf("esperava (true, &\"Rua X, 1\", nil), veio (%v, %v, %v)", present, value, err)
	}
}

func TestParseNullableField_TipoInvalido_Erro(t *testing.T) {
	// Número não é string nem null → erro de decode (alimenta o 400 do UpdateMembro).
	if _, _, err := parseNullableField(json.RawMessage(`123`)); err == nil {
		t.Fatalf("esperava erro de decode para valor não-string")
	}
}

// UpdateMembro traduz o erro de parseNullableField em 400 "valor inválido para
// endereco" ANTES de qualquer I/O (client nil seguro) — requireSecretario passa,
// o decode falha em seguida.
func TestUpdateMembro_EnderecoInvalido_Returns400(t *testing.T) {
	svc := &Service{}
	_, err := svc.UpdateMembro(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: secretarioRoles()}, "m1",
		UpdateMembroPayload{Endereco: json.RawMessage(`123`)})
	expectHTTPError(t, err, 400)
}

// Mesmo decode-erro-vira-400, para o campo telefone — mesma porta, mesmo
// papel (requireSecretario), decode falha antes de qualquer I/O (client nil).
func TestUpdateMembro_TelefoneInvalido_Returns400(t *testing.T) {
	svc := &Service{}
	_, err := svc.UpdateMembro(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: secretarioRoles()}, "m1",
		UpdateMembroPayload{Telefone: json.RawMessage(`123`)})
	expectHTTPError(t, err, 400)
}

// voluntario não pode escrever telefone — mesmo gate de endereco
// (requireSecretario roda ANTES de qualquer parse, então nem chega a
// decodificar o payload).
func TestUpdateMembro_Telefone_VoluntarioForbidden(t *testing.T) {
	svc := &Service{}
	_, err := svc.UpdateMembro(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: voluntarioRoles()}, "m1",
		UpdateMembroPayload{Telefone: json.RawMessage(`"+15145550000"`)})
	expectHTTPError(t, err, 403)
}

// --- CreateMembro: validação pré-I/O ---

func TestCreateMembro_EmptyPessoaID(t *testing.T) {
	svc := &Service{now: fixedNow(time.Date(2026, 7, 19, 12, 0, 0, 0, time.UTC))}
	_, err := svc.CreateMembro(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: voluntarioRoles()}, CreateMembroPayload{PessoaID: "   "})
	expectHTTPError(t, err, 400)
}

func TestCreateMembro_DataRegistroMalformada(t *testing.T) {
	svc := &Service{now: fixedNow(time.Date(2026, 7, 19, 12, 0, 0, 0, time.UTC))}
	_, err := svc.CreateMembro(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: voluntarioRoles()},
		CreateMembroPayload{PessoaID: "p1", DataRegistro: strPtr("19-07-2026")})
	expectHTTPError(t, err, 400)
}

func TestCreateMembro_DataRegistroFutura(t *testing.T) {
	svc := &Service{now: fixedNow(time.Date(2026, 7, 19, 12, 0, 0, 0, time.UTC))}
	_, err := svc.CreateMembro(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: voluntarioRoles()},
		CreateMembroPayload{PessoaID: "p1", DataRegistro: strPtr("2099-01-01")})
	expectHTTPError(t, err, 400)
}

// --- RegistrarRenovacao: validação de data pré-I/O (resolveData roda antes da tx) ---

func TestRegistrarRenovacao_DataMalformada(t *testing.T) {
	svc := &Service{now: fixedNow(time.Date(2026, 7, 19, 12, 0, 0, 0, time.UTC))}
	_, err := svc.RegistrarRenovacao(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: voluntarioRoles()}, "m1",
		RenovacaoPayload{Ano: 2026, Data: strPtr("2026/07/19")})
	expectHTTPError(t, err, 400)
}

func TestRegistrarRenovacao_DataFutura(t *testing.T) {
	svc := &Service{now: fixedNow(time.Date(2026, 7, 19, 12, 0, 0, 0, time.UTC))}
	_, err := svc.RegistrarRenovacao(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: voluntarioRoles()}, "m1",
		RenovacaoPayload{Ano: 2026, Data: strPtr("2099-01-01")})
	expectHTTPError(t, err, 400)
}

// --- validarAnoRenovacao: bounds BR-MBR-004 (retroativa livre, antecipada +1) ---

func TestValidarAnoRenovacao_Retroativa_OK(t *testing.T) {
	if err := validarAnoRenovacao(2022, 2020, 2026); err != nil {
		t.Fatalf("esperava nil (retroativa dentro do registro), veio %v", err)
	}
}

func TestValidarAnoRenovacao_AnoRegistro_OK(t *testing.T) {
	// O próprio ano de registro passa o bound-check; a duplicata é checada
	// separadamente por renovacaoDuplicada.
	if err := validarAnoRenovacao(2020, 2020, 2026); err != nil {
		t.Fatalf("esperava nil, veio %v", err)
	}
}

func TestValidarAnoRenovacao_AnteciapadaCorrentePlus1_OK(t *testing.T) {
	if err := validarAnoRenovacao(2027, 2020, 2026); err != nil {
		t.Fatalf("esperava nil (antecipada limitada a +1), veio %v", err)
	}
}

func TestValidarAnoRenovacao_CorrentePlus2_Rejeitado(t *testing.T) {
	expectHTTPError(t, validarAnoRenovacao(2028, 2020, 2026), 400)
}

func TestValidarAnoRenovacao_AnteriorAoRegistro_Rejeitado(t *testing.T) {
	expectHTTPError(t, validarAnoRenovacao(2019, 2020, 2026), 400)
}

// --- renovacaoDuplicada: máx. 1 por ano coberto (BR-MBR-004) ---

func TestRenovacaoDuplicada_AnoDeRegistro(t *testing.T) {
	if !renovacaoDuplicada(nil, 2020, 2020) {
		t.Fatalf("esperava true (ano de registro conta como coberto)")
	}
}

func TestRenovacaoDuplicada_JaExistente(t *testing.T) {
	rs := []Renovacao{{Ano: 2024, Data: "2024-01-01"}}
	if !renovacaoDuplicada(rs, 2024, 2020) {
		t.Fatalf("esperava true (ano já coberto por renovação existente)")
	}
}

func TestRenovacaoDuplicada_AnoNovoOk(t *testing.T) {
	rs := []Renovacao{{Ano: 2024, Data: "2024-01-01"}}
	if renovacaoDuplicada(rs, 2025, 2020) {
		t.Fatalf("esperava false (ano ainda não coberto)")
	}
}

// --- anoCorrente/hoje: virada de ano em America/Toronto, não UTC (Architect Riscos §1) ---

func TestAnoCorrente_ViradaDeAno_TorontoNaoUTC(t *testing.T) {
	// 2027-01-01T03:00:00Z é ainda 2026-12-31 em America/Toronto (UTC-5 no
	// inverno) — se o cálculo usasse UTC direto, devolveria 2027 incorretamente.
	svc := &Service{now: fixedNow(time.Date(2027, 1, 1, 3, 0, 0, 0, time.UTC))}
	ano, err := svc.anoCorrente()
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if ano != 2026 {
		t.Fatalf("esperava 2026 (ainda 31/12 em Toronto), veio %d", ano)
	}
}

func TestAnoCorrente_AposViradaEmToronto(t *testing.T) {
	// 2026-01-01T12:00:00Z já é 2026-01-01 em Toronto (07:00 local).
	svc := &Service{now: fixedNow(time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC))}
	ano, err := svc.anoCorrente()
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if ano != 2026 {
		t.Fatalf("esperava 2026, veio %d", ano)
	}
}

func TestHoje_FormatoISO_Toronto(t *testing.T) {
	svc := &Service{now: fixedNow(time.Date(2026, 12, 31, 23, 0, 0, 0, time.UTC))}
	hoje, err := svc.hoje()
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if hoje != "2026-12-31" {
		t.Fatalf("esperava 2026-12-31 (18h local, ainda 31/12), veio %s", hoje)
	}
}

// --- toView: visibilidade por papel (BR-MBR-007/009) ---

func membroFixture() *Membro {
	return &Membro{
		ID:           "m1",
		PessoaID:     "p1",
		Endereco:     "Rua das Flores, 123",
		Telefone:     "+15145550000",
		DataRegistro: "2020-06-01",
		Renovacoes:   []Renovacao{{Ano: 2025, Data: "2025-01-10", RegistradaPor: "u1"}},
	}
}

func pessoaInfoFixture() pessoaInfo {
	return pessoaInfo{Name: "Maria Silva", Nicknames: []string{"Mari"}, Contact: "+14165551234"}
}

// P8: `endereco` é o único campo restrito por papel (BR-MBR-009 reescrita).
func TestToView_Voluntario_OmiteEndereco(t *testing.T) {
	view := toView(membroFixture(), pessoaInfoFixture(), "voluntario", 2026)
	if view.Endereco != nil {
		t.Fatalf("esperava endereco nil para voluntario, veio %v", *view.Endereco)
	}
	if view.Name != "Maria Silva" {
		t.Fatalf("esperava name visível para voluntario, veio %q", view.Name)
	}
}

func TestToView_Secretario_IncluiEndereco(t *testing.T) {
	view := toView(membroFixture(), pessoaInfoFixture(), "secretario", 2026)
	if view.Endereco == nil || *view.Endereco != "Rua das Flores, 123" {
		t.Fatalf("esperava endereco visível para secretario, veio %v", view.Endereco)
	}
}

// Telefone de Membros (feature contato-whatsapp-pessoa, D4) — MESMA regra de
// endereco: nasce restrito, não é regressão (BR-MBR-009 estendida).
func TestToView_Voluntario_OmiteTelefone(t *testing.T) {
	view := toView(membroFixture(), pessoaInfoFixture(), "voluntario", 2026)
	if view.Telefone != nil {
		t.Fatalf("esperava telefone nil para voluntario, veio %v", *view.Telefone)
	}
}

func TestToView_Secretario_IncluiTelefone(t *testing.T) {
	view := toView(membroFixture(), pessoaInfoFixture(), "secretario", 2026)
	if view.Telefone == nil || *view.Telefone != "+15145550000" {
		t.Fatalf("esperava telefone visível para secretario, veio %v", view.Telefone)
	}
}

// Contact (da Pessoa) e Telefone (de Membros) precisam sair DISTINGUÍVEIS no
// mesmo MembroView (D1 aplicado à privacidade): confundir os dois é
// precisamente o vazamento que o rename phone→contact existe para evitar.
func TestToView_Secretario_ContactETelefoneSaoDistintos(t *testing.T) {
	view := toView(membroFixture(), pessoaInfoFixture(), "secretario", 2026)
	if view.Contact == nil || view.Telefone == nil {
		t.Fatalf("esperava os dois campos preenchidos para secretario")
	}
	if *view.Contact == *view.Telefone {
		t.Fatalf("Contact e Telefone saíram com o MESMO valor (%q) — fixture não está provando a distinção", *view.Contact)
	}
}

// O contact é incondicional desde a P8: ele vem da Pessoa e `GET /pessoas?q=`
// já o entrega a qualquer chamador autenticado, então filtrá-lo aqui só criava
// inconsistência entre os dois catálogos. Ambos os papéis são exercitados para
// que uma reintrodução do gate quebre o teste em vez de passar despercebida.
func TestToView_Phone_IncondicionalNosDoisPapeis(t *testing.T) {
	for _, papel := range []string{"voluntario", "secretario"} {
		view := toView(membroFixture(), pessoaInfoFixture(), papel, 2026)
		if view.Contact == nil || *view.Contact != "+14165551234" {
			t.Errorf("papel %q: esperava contact visível, veio %v", papel, view.Contact)
		}
	}
}

func TestToView_EmDia_PorAnoDeRegistro(t *testing.T) {
	m := &Membro{DataRegistro: "2026-03-01", Renovacoes: []Renovacao{}}
	view := toView(m, pessoaInfoFixture(), "secretario", 2026)
	if !view.EmDia {
		t.Fatalf("esperava emDia=true (ano de registro == ano corrente)")
	}
}

func TestToView_EmDia_PorRenovacaoDoAnoCorrente(t *testing.T) {
	m := &Membro{DataRegistro: "2020-03-01", Renovacoes: []Renovacao{{Ano: 2026, Data: "2026-01-05"}}}
	view := toView(m, pessoaInfoFixture(), "secretario", 2026)
	if !view.EmDia {
		t.Fatalf("esperava emDia=true (renovação cobre o ano corrente)")
	}
}

func TestToView_Pendente_SemCoberturaDoAnoCorrente(t *testing.T) {
	m := &Membro{DataRegistro: "2020-03-01", Renovacoes: []Renovacao{{Ano: 2025, Data: "2025-01-05"}}}
	view := toView(m, pessoaInfoFixture(), "secretario", 2026)
	if view.EmDia {
		t.Fatalf("esperava emDia=false (última renovação é de 2025, ano corrente é 2026)")
	}
}

func TestToView_RenovacoesOrdenadasPorAno(t *testing.T) {
	m := &Membro{
		DataRegistro: "2020-03-01",
		Renovacoes: []Renovacao{
			{Ano: 2024, Data: "2024-01-01"},
			{Ano: 2022, Data: "2022-01-01"},
			{Ano: 2023, Data: "2023-01-01"},
		},
	}
	view := toView(m, pessoaInfoFixture(), "secretario", 2026)
	want := []int{2022, 2023, 2024}
	for i, r := range view.Renovacoes {
		if r.Ano != want[i] {
			t.Fatalf("esperava ordem %v, veio %v", want, view.Renovacoes)
		}
	}
}

// --- pessoaInfoFromSnap: Pessoa órfã tolera com placeholder (Architect Riscos §4) ---

func TestPessoaInfoFromSnap_Nil_UsaPlaceholder(t *testing.T) {
	info := pessoaInfoFromSnap(nil)
	if info.Name != orfaoPlaceholder {
		t.Fatalf("esperava placeholder %q, veio %q", orfaoPlaceholder, info.Name)
	}
}

// telefone-padrao-busca-final passo 6: normalização do payload de telefone,
// sem emulador (a mesma função alimenta CreateMembro e UpdateMembro).
func TestTelefoneParaGravar(t *testing.T) {
	casos := []struct {
		nome string
		in   *string
		want string
	}{
		{"nil vira vazio", nil, ""},
		{"vazio", strPtr(""), ""},
		{"só espaços vira vazio", strPtr("   "), ""},
		{"canonizável NANP", strPtr("(416) 555-7392"), "+14165557392"},
		{"canonizável com +", strPtr("+1 416 555 7392"), "+14165557392"},
		{"não canonizável só trim", strPtr("  Recado  "), "Recado"},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			if got := telefoneParaGravar(c.in); got != c.want {
				t.Errorf("telefoneParaGravar = %q, esperava %q", got, c.want)
			}
		})
	}
}
