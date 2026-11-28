package pessoas

import (
	"context"
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"testing"
)

// Pure-logic tests: permissão e validação que retornam ANTES de qualquer I/O
// Firestore, mais as funções puras FoldName/CanonPhone. Rodam com client nil e
// NÃO dependem do emulator (AD-008). Casos que exercitam I/O real (create+audit,
// busca) vivem em pessoas_integration_test.go.
//
// Este arquivo está no package pessoas (não pessoas_test) para testar FoldName e
// CanonPhone, que são não-exportadas.

func atendimentoRoles() map[string]string { return map[string]string{"atendimento": "voluntario"} }

func membrosRoles() map[string]string { return map[string]string{"membros": "voluntario"} }

func strPtr(s string) *string { return &s }

func expectHTTPError(t *testing.T, err error, code int) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected HTTP %d error, got nil", code)
	}
	he, ok := err.(*HTTPError)
	if !ok {
		t.Fatalf("expected *HTTPError, got %T (%v)", err, err)
	}
	if he.Code != code {
		t.Fatalf("expected status %d, got %d (%s)", code, he.Code, he.Message)
	}
}

// --- permissão: requireCatalogo exige roles.atendimento OU roles.membros
// (qualquer valor) antes de qualquer I/O — gate ampliado pela membros-anuais
// (Architect decisão 12 / Round 1 B1). Sem nenhum dos dois → 403. ---

func TestCreatePessoa_NoCatalogoRoleForbidden(t *testing.T) {
	svc := NewService(nil)
	_, err := svc.CreatePessoa(context.Background(), Principal{PessoaID: "actor", Roles: map[string]string{}},
		CreatePessoaPayload{Name: "Maria"})
	expectHTTPError(t, err, 403)
}

func TestSearchOmnibar_NoCatalogoRoleForbidden(t *testing.T) {
	svc := NewService(nil)
	for _, q := range []string{"maria", "+14165551234", "7391", ""} {
		_, err := svc.SearchOmnibar(context.Background(), map[string]string{}, q)
		expectHTTPError(t, err, 403)
	}
}

// --- permissão: roles.membros (qualquer valor) também abre o gate, sem
// precisar de roles.atendimento — curto-circuita antes de tocar svc.fs (nil). ---

func TestSearchOmnibar_MembrosRoleAllowed_ShortCircuitsOnEmptyQuery(t *testing.T) {
	svc := NewService(nil)
	// Entrada vazia → 400 antes de qualquer I/O; se o gate barrasse
	// roles.membros, o erro seria 403 em vez de 400.
	_, err := svc.SearchOmnibar(context.Background(), membrosRoles(), "   ")
	expectHTTPError(t, err, 400)
}

func TestSearchOmnibar_MembrosRoleAllowed(t *testing.T) {
	svc := NewService(nil)
	// Uma letra só (fold < 2) não vira busca por nome nem classifica como
	// telefone: prova "gate liberado, zero I/O" com client nil.
	res, err := svc.SearchOmnibar(context.Background(), membrosRoles(), "a")
	if err != nil {
		t.Fatalf("esperava nil error (curto-circuito da busca, gate liberado), veio %v", err)
	}
	if len(res) != 0 {
		t.Fatalf("esperava lista vazia, veio %d itens", len(res))
	}
}

// --- P9: GetPessoaByID e UpdatePessoa barram e validam ANTES de qualquer I/O.
// Cliente nil é o sensor: qualquer um destes casos que chegasse ao Firestore
// causaria panic em vez de erro. ---

func TestGetPessoaByID_NoCatalogoRoleForbidden(t *testing.T) {
	svc := NewService(nil)
	_, err := svc.GetPessoaByID(context.Background(), map[string]string{}, "abc123")
	expectHTTPError(t, err, 403)
}

func TestUpdatePessoa_NoCatalogoRoleForbidden(t *testing.T) {
	svc := NewService(nil)
	_, err := svc.UpdatePessoa(context.Background(), Principal{PessoaID: "actor", Roles: map[string]string{}},
		"abc123", UpdatePessoaPayload{Name: json.RawMessage(`"Maria"`)})
	expectHTTPError(t, err, 403)
}

// Id vazio é inalcançável pela rota (o chi manda /pessoas/ para r.Get("/")),
// mas /pessoas/%20 chega como espaço e não pode virar Doc(" ") — guard de
// contrato do service (R1-W1).
func TestGetPessoaByID_EmptyIDBadRequest(t *testing.T) {
	svc := NewService(nil)
	for _, id := range []string{"", "   "} {
		_, err := svc.GetPessoaByID(context.Background(), membrosRoles(), id)
		expectHTTPError(t, err, 400)
	}
}

// name: null é apagar o nome, e nome é obrigatório — como já é na criação.
func TestUpdatePessoa_NameNullBadRequest(t *testing.T) {
	svc := NewService(nil)
	_, err := svc.UpdatePessoa(context.Background(), Principal{PessoaID: "actor", Roles: membrosRoles()},
		"abc123", UpdatePessoaPayload{Name: json.RawMessage(`null`)})
	expectHTTPError(t, err, 400)
}

func TestUpdatePessoa_NameBlankBadRequest(t *testing.T) {
	svc := NewService(nil)
	for _, raw := range []string{`""`, `"   "`} {
		_, err := svc.UpdatePessoa(context.Background(), Principal{PessoaID: "actor", Roles: membrosRoles()},
			"abc123", UpdatePessoaPayload{Name: json.RawMessage(raw)})
		expectHTTPError(t, err, 400)
	}
}

// TestUpdatePessoa_NuncaEmiteSet fecha o EvalReport Finding 1 (Fase 5, P9,
// 2026-08-15): TestIntegration_UpdatePessoa_NaoClobbaRolesEUIDs pega o
// clobber INGÊNUO (montar um Pessoa{} do zero), mas documentadamente não pega
// o caminho SUTIL — tx.Set(ref, PessoaData(snapToPessoa(snap))) — porque esse
// round-trip é lossless em single-writer e passaria verde ali (ver comentário
// em pessoas_integration_test.go:642-649). O risco real é sob concorrência
// (edição de nome atropelando uma atribuição de papel entre o tx.Get e o
// commit), e isso NÃO é testável de forma determinística contra o emulador —
// mesmo comentário.
//
// Este teste ataca o problema de outro ângulo: em vez de flakar tentando
// forçar a corrida, analisa a AST de service.go e garante que o corpo de
// UpdatePessoa nunca chama .Set(...) em nenhum receptor — só tx.Update com
// paths nomeados sobrevive. Sem I/O, sem emulator, sem timing: se alguém
// "simplificar" o PATCH de volta para Set (a regressão que o Risco 3 existe
// para prevenir), este teste vira vermelho na hora, não só sob concorrência
// em produção.
func TestUpdatePessoa_NuncaEmiteSet(t *testing.T) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "service.go", nil, 0)
	if err != nil {
		t.Fatalf("parse service.go: %v", err)
	}

	var fn *ast.FuncDecl
	for _, decl := range file.Decls {
		if fd, ok := decl.(*ast.FuncDecl); ok && fd.Name.Name == "UpdatePessoa" {
			fn = fd
			break
		}
	}
	if fn == nil {
		t.Fatal("func UpdatePessoa não encontrada em service.go — arquivo mudou de forma incompatível com este teste")
	}

	ast.Inspect(fn.Body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Set" {
			t.Errorf("UpdatePessoa chama .Set(...) — Risco 3: PessoaData()/Set reescreve o documento inteiro e clobba roles/uids/nicknames/createdBy sob concorrência. Usar tx.Update com paths nomeados.")
		}
		return true
	})
}

// --- permissão: roles.almoco (qualquer valor) também abre o gate — ampliação
// da catalogo-pessoas-almoco (P2 ligada). ---

func almocoRoles() map[string]string { return map[string]string{"almoco": "voluntario"} }

func TestRequireCatalogo_AlmocoRoleAllowed(t *testing.T) {
	if err := requireCatalogo(almocoRoles()); err != nil {
		t.Fatalf("esperava nil error com roles.almoco sozinho, veio %v", err)
	}
}

func TestRequireCatalogo_EmptyRolesForbidden(t *testing.T) {
	err := requireCatalogo(map[string]string{})
	expectHTTPError(t, err, 403)
}

// TestRequireCatalogo_GestaoRoleAllowed — D12: gestao (qualquer valor) também
// abre o gate. Sem isto, o PessoaPicker do vínculo de login responde 403 a um
// admin de gestao puro (sem nenhum dos três papéis de módulo).
func TestRequireCatalogo_GestaoRoleAllowed(t *testing.T) {
	if err := requireCatalogo(map[string]string{"gestao": "admin"}); err != nil {
		t.Fatalf("esperava nil error com roles.gestao=admin, veio %v", err)
	}
	if err := requireCatalogo(map[string]string{"gestao": "delegador"}); err != nil {
		t.Fatalf("esperava nil error com roles.gestao=delegador, veio %v", err)
	}
}

// --- UnionRoles: rank por módulo, mapa vazio, módulo só de um lado, valor
// desconhecido nunca vence um valor conhecido (R2-N17). ---

func TestUnionRoles_GestaoRank(t *testing.T) {
	got := UnionRoles(map[string]string{"gestao": "delegador"}, map[string]string{"gestao": "admin"})
	if got["gestao"] != "admin" {
		t.Errorf("gestao = %q, esperava admin (rank maior)", got["gestao"])
	}
	// Ordem invertida — resultado não pode depender de qual lado é 'a'.
	got = UnionRoles(map[string]string{"gestao": "admin"}, map[string]string{"gestao": "delegador"})
	if got["gestao"] != "admin" {
		t.Errorf("gestao (invertido) = %q, esperava admin", got["gestao"])
	}
}

func TestUnionRoles_AtendimentoRank(t *testing.T) {
	got := UnionRoles(map[string]string{"atendimento": "voluntario"}, map[string]string{"atendimento": "atendente"})
	if got["atendimento"] != "atendente" {
		t.Errorf("atendimento = %q, esperava atendente", got["atendimento"])
	}
}

func TestUnionRoles_MembrosRank(t *testing.T) {
	got := UnionRoles(map[string]string{"membros": "voluntario"}, map[string]string{"membros": "secretario"})
	if got["membros"] != "secretario" {
		t.Errorf("membros = %q, esperava secretario", got["membros"])
	}
}

func TestUnionRoles_AlmocoValorUnico(t *testing.T) {
	got := UnionRoles(map[string]string{"almoco": "voluntario"}, map[string]string{"almoco": "voluntario"})
	if got["almoco"] != "voluntario" {
		t.Errorf("almoco = %q, esperava voluntario", got["almoco"])
	}
}

func TestUnionRoles_MapasVazios(t *testing.T) {
	got := UnionRoles(map[string]string{}, map[string]string{})
	if len(got) != 0 {
		t.Errorf("esperava mapa vazio, veio %v", got)
	}
}

func TestUnionRoles_ModuloSoDeUmLado(t *testing.T) {
	a := map[string]string{"gestao": "admin"}
	b := map[string]string{"almoco": "voluntario"}
	got := UnionRoles(a, b)
	if got["gestao"] != "admin" {
		t.Errorf("gestao = %q, esperava admin (só existia em a)", got["gestao"])
	}
	if got["almoco"] != "voluntario" {
		t.Errorf("almoco = %q, esperava voluntario (só existia em b)", got["almoco"])
	}
	if len(got) != 2 {
		t.Errorf("esperava 2 módulos no resultado, veio %d: %v", len(got), got)
	}
}

// TestUnionRoles_ValorDesconhecidoNuncaVence — R2-N17: o rank não pode
// presumir dado limpo. Um valor fora do vocabulário de BR-ACL-001 (ex.: seed
// antigo/sujo) tem rank 0 e nunca vence um valor conhecido, em nenhum dos
// dois lados.
func TestUnionRoles_ValorDesconhecidoNuncaVence(t *testing.T) {
	got := UnionRoles(map[string]string{"almoco": "trabalhador"}, map[string]string{"almoco": "voluntario"})
	if got["almoco"] != "voluntario" {
		t.Errorf("almoco = %q, esperava voluntario (valor conhecido vence o desconhecido)", got["almoco"])
	}
	// Invertido: o valor conhecido está em 'a' desta vez.
	got = UnionRoles(map[string]string{"almoco": "voluntario"}, map[string]string{"almoco": "trabalhador"})
	if got["almoco"] != "voluntario" {
		t.Errorf("almoco (invertido) = %q, esperava voluntario", got["almoco"])
	}
}

// TestUnionRoles_DoisValoresDesconhecidosDesempateDeterministico — quando os
// dois lados são desconhecidos (rank 0 empatado), o resultado precisa ser
// determinístico — não pode variar entre chamadas com os mesmos argumentos.
func TestUnionRoles_DoisValoresDesconhecidosDesempateDeterministico(t *testing.T) {
	a := map[string]string{"almoco": "lixo-a"}
	b := map[string]string{"almoco": "lixo-b"}
	first := UnionRoles(a, b)
	for i := 0; i < 5; i++ {
		got := UnionRoles(a, b)
		if got["almoco"] != first["almoco"] {
			t.Fatalf("UnionRoles não é determinístico: %q depois %q", first["almoco"], got["almoco"])
		}
	}
}

// --- create: validação pré-I/O ---

func TestCreatePessoa_EmptyName(t *testing.T) {
	svc := NewService(nil)
	_, err := svc.CreatePessoa(context.Background(), Principal{PessoaID: "actor", Roles: atendimentoRoles()},
		CreatePessoaPayload{Name: "   "})
	expectHTTPError(t, err, 400)
}

// --- buscarPorNome / SearchOmnibar: entrada vazia → 400 antes de I/O ---

func TestBuscarPorNome_EmptyAfterFold(t *testing.T) {
	svc := NewService(nil)
	// só espaços → FoldName devolve "" → 400 sem varrer coleção (nil client seguro).
	_, err := svc.buscarPorNome(context.Background(), "   ")
	expectHTTPError(t, err, 400)
}

func TestSearchOmnibar_Vazio_BadRequest(t *testing.T) {
	svc := NewService(nil)
	for _, q := range []string{"", "   "} {
		_, err := svc.SearchOmnibar(context.Background(), atendimentoRoles(), q)
		expectHTTPError(t, err, 400)
	}
}

// Entradas que o omnibar resolve SEM emitir query (client nil é o sensor).
func TestSearchOmnibar_CurtoCircuitos(t *testing.T) {
	svc := NewService(nil)
	for _, q := range []string{
		"123",        // telefone com < 4 dígitos
		"+1 416",     // "+" incompleto: nunca vira busca por final
		"+1 416 555", // idem, mais longo mas ainda não canoniza
		"ig:maria",   // Instagram não tem chave de busca
		"a",          // nome com fold < 2 caracteres
		"@",          // "@" sozinho é texto livre curto
	} {
		res, err := svc.SearchOmnibar(context.Background(), atendimentoRoles(), q)
		if err != nil {
			t.Errorf("SearchOmnibar(%q): esperava nil error (curto-circuito), veio %v", q, err)
			continue
		}
		if res == nil || len(res) != 0 {
			t.Errorf("SearchOmnibar(%q) = %v, esperava lista vazia não-nil", q, res)
		}
	}
}

// Entradas que PRECISAM tocar o Firestore: client nil + panic prova que a
// query foi emitida (e não outro curto-circuito escondido).
func TestSearchOmnibar_EmiteQuery(t *testing.T) {
	for _, q := range []string{
		"7391",           // final de 4 dígitos → phoneKeyRev
		"555-1234",       // 7 dígitos, não canoniza → final
		"+14165551234",   // canoniza → phoneKey
		"@maria.silva",   // username com @
		"maria",          // username pelado → contato + nome
		"Maria da Silva", // texto livre → nome
	} {
		func() {
			defer func() {
				if r := recover(); r == nil {
					t.Errorf("SearchOmnibar(%q): esperava panic (query emitida com client nil)", q)
				}
			}()
			_, _ = NewService(nil).SearchOmnibar(context.Background(), atendimentoRoles(), q)
		}()
	}
}

// --- BuscaPorContato: entrada que não classifica curto-circuita antes de I/O ---
// Riscos §6/R1: sem query Where(phoneKey,"==","") NEM Where(usernameKey,"==",""),
// retorna [] sem tocar o client nil — proteção estendida ao ramo novo (D3).

func TestBuscarContato_TextoLivre_ShortCircuits(t *testing.T) {
	svc := NewService(nil)
	res, err := svc.buscarContato(context.Background(), "texto livre, sem padrão")
	if err != nil {
		t.Fatalf("esperava nil error (curto-circuito), veio %v", err)
	}
	if len(res) != 0 {
		t.Fatalf("esperava lista vazia, veio %d itens", len(res))
	}
}

// TestBuscaPorContato_TelefoneNaoCanonizavel_ShortCircuits cobre o ramo
// telefone que classifica por FORMA mas não canoniza (ex.: sem "+") — o
// curto-circuito precisa disparar aqui também, não só no ramo "livre".
func TestBuscarContato_TelefoneNaoCanonizavel_ShortCircuits(t *testing.T) {
	svc := NewService(nil)
	res, err := svc.buscarContato(context.Background(), "123")
	if err != nil {
		t.Fatalf("esperava nil error (curto-circuito), veio %v", err)
	}
	if len(res) != 0 {
		t.Fatalf("esperava lista vazia, veio %d itens", len(res))
	}
}

// TestBuscaPorContato_Username_EmiteQuery é o único caso do arquivo em que
// BuscaPorContato PRECISA tocar o Firestore (username classifica e
// normaliza para uma chave não-vazia) — por isso é o único que roda com
// client nil e ESPERA panic/erro de I/O, provando que a query foi de fato
// emitida (e não outro curto-circuito escondido). A cobertura de resultado
// real vive em pessoas_integration_test.go, contra o emulador.
func TestBuscarContato_Username_EmiteQuery(t *testing.T) {
	svc := NewService(nil)
	defer func() {
		if r := recover(); r == nil {
			t.Fatalf("esperava panic (client nil tocado — a query foi emitida, como devia)")
		}
	}()
	_, _ = svc.buscarContato(context.Background(), "@maria.silva")
}

func TestBuscarContato_EmptyShortCircuits(t *testing.T) {
	svc := NewService(nil)
	res, err := svc.buscarContato(context.Background(), "")
	if err != nil {
		t.Fatalf("esperava nil error, veio %v", err)
	}
	if len(res) != 0 {
		t.Fatalf("esperava lista vazia, veio %d itens", len(res))
	}
}

// --- FoldName: diacríticos pt-BR (Riscos §3) ---

func TestFoldName_Diacritics(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"José", "jose"},
		{"João", "joao"},
		{"São Paulo", "sao paulo"},
		{"Antônio", "antonio"},
		{"Conceição", "conceicao"}, // ç → c
		{"Muller", "muller"},
		{"Müller", "muller"}, // ü → u
		{"CAMILA", "camila"},
		{"  Ana  ", "ana"}, // trim
		{"André", "andre"},
		{"Óscar", "oscar"},
		{"Íris", "iris"},
	}
	for _, c := range cases {
		if got := FoldName(c.in); got != c.want {
			t.Errorf("FoldName(%q) = %q, esperava %q", c.in, got, c.want)
		}
	}
}

// --- CanonPhone: canonizável vs não-canonizável ---

func TestCanonPhone_Canonizable(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"+14165551234", "+14165551234"},
		{"+1 416 555 1234", "+14165551234"}, // strip de espaços
		{"+55 (11) 98765-4321", "+5511987654321"},
		{"  +14165551234  ", "+14165551234"}, // trim
		// Inferência de país sem "+" — mesmos casos de guessE164 (contato.test.ts).
		{"4165551234", "+14165551234"},     // 10 dígitos, 3º dígito comum → +1
		{"(416) 555-1234", "+14165551234"}, // separadores
		{"1198765432", "+551198765432"},    // 10 dígitos, 3º dígito 9 → +55
		{"4388765432", "+14388765432"},     // 438 é exceção canadense → +1
		{"11987654321", "+5511987654321"},  // 11 dígitos → +55
		{"14165551234", "+14165551234"},    // 11 dígitos, 1 + 3º ≠ 9 → +1 (telefone-padrao-busca-final)
		{"1 (416) 555-1234", "+14165551234"},
		{"11987654321", "+5511987654321"}, // 11 dígitos começando com 1, 3º = 9 → +55
		{"21987654321", "+5521987654321"}, // 11 dígitos, não começa com 1 → +55
		{"+1 (416) 555-1234", "+14165551234"},
	}
	for _, c := range cases {
		got, ok := CanonPhone(c.in)
		if !ok {
			t.Errorf("CanonPhone(%q) ok=false, esperava canonizável", c.in)
			continue
		}
		if got != c.want {
			t.Errorf("CanonPhone(%q) = %q, esperava %q", c.in, got, c.want)
		}
	}
}

// --- PreencherContatoSeVazio: permissão + validação antes de qualquer I/O
// (Architect.md §D11, tasks.md Passo 3). client nil prova que os dois erros
// abaixo voltam ANTES de qualquer tx.Get. ---

func TestPreencherContatoSeVazio_NoCatalogoRoleForbidden(t *testing.T) {
	svc := NewService(nil)
	_, err := svc.PreencherContatoSeVazio(context.Background(), Principal{PessoaID: "ator", Roles: map[string]string{}}, "pessoa-1", "+14165551234", "almoco", "exec-1")
	expectHTTPError(t, err, 403)
}

func TestPreencherContatoSeVazio_ContatoVazioBadRequest(t *testing.T) {
	svc := NewService(nil)
	_, err := svc.PreencherContatoSeVazio(context.Background(), Principal{PessoaID: "ator", Roles: atendimentoRoles()}, "pessoa-1", "   ", "almoco", "exec-1")
	expectHTTPError(t, err, 400)
}

func TestPreencherContatoSeVazio_IDVazioBadRequest(t *testing.T) {
	svc := NewService(nil)
	_, err := svc.PreencherContatoSeVazio(context.Background(), Principal{PessoaID: "ator", Roles: atendimentoRoles()}, "  ", "+14165551234", "almoco", "exec-1")
	expectHTTPError(t, err, 400)
}

func TestCanonPhone_NonCanonizable(t *testing.T) {
	cases := []string{
		"",                       // vazio
		"   ",                    // só espaço
		"+0123456789",            // primeiro dígito 0
		"+123",                   // curto demais (<8 dígitos após +)
		"abc",                    // sem dígito
		"555-1234",               // local, sem +
		"+" + "9999999999999999", // longo demais (>15 dígitos)
	}
	for _, in := range cases {
		if got, ok := CanonPhone(in); ok {
			t.Errorf("CanonPhone(%q) = (%q, true), esperava não-canonizável", in, got)
		}
	}
}

// --- telefone-padrao-busca-final: phoneKeyRev persistido (passo 3) ---

// PessoaData é o único mapa de escrita de documento inteiro (create/merge/
// tombstone); sem phoneKeyRev ali, o campo sumiria em silêncio. snapToPessoa
// exige DocumentSnapshot (emulador), então a leitura é coberta na integração.
func TestPessoaData_IncluiPhoneKeyRev(t *testing.T) {
	d := DerivarContato("+1 (416) 555-1234")
	p := &Pessoa{Name: "Ana", Contact: d.Contato, PhoneKey: d.PhoneKey, PhoneKeyRev: d.PhoneKeyRev}
	data := PessoaData(p)
	got, ok := data["phoneKeyRev"]
	if !ok {
		t.Fatal("PessoaData não grava phoneKeyRev")
	}
	if got != "43215556141" {
		t.Errorf("phoneKeyRev = %v, esperava 43215556141", got)
	}
	if data["phoneKey"] != "+14165551234" || data["contact"] != "+14165551234" {
		t.Errorf("phoneKey/contact = %v/%v", data["phoneKey"], data["contact"])
	}
}
