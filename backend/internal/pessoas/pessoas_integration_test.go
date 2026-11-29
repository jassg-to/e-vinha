package pessoas

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/jassg-to/e-vinha/backend/internal/audit"
	"github.com/jassg-to/e-vinha/backend/internal/testsupport"
)

// Integration tests que exercitam batch/query real contra o emulador Firestore
// em localhost:8080. Dão Skip quando inalcançável (AD-008). Rodar com
// FIRESTORE_EMULATOR_HOST setado (AD-011 — via `just test`). Testes de
// permissão/validação/funções puras vivem em service_test.go e rodam sempre.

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

func TestIntegration_CreatePessoa_AuditInSameBatch(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, Collection)
	clearCollection(t, client, "audit")
	svc := NewService(client)
	ctx := context.Background()

	p, err := svc.CreatePessoa(ctx, Principal{PessoaID: "uid-1", Roles: atendimentoRoles()},
		CreatePessoaPayload{Name: "José Silva", Contact: strPtr("+14165551234")})
	if err != nil {
		t.Fatalf("CreatePessoa: %v", err)
	}
	if p.NameFold != "jose silva" {
		t.Errorf("NameFold = %q, esperava 'jose silva'", p.NameFold)
	}
	if p.PhoneKey != "+14165551234" {
		t.Errorf("PhoneKey = %q, esperava '+14165551234'", p.PhoneKey)
	}

	// Doc persistido.
	snap, err := client.Collection(Collection).Doc(p.ID).Get(ctx)
	if err != nil {
		t.Fatalf("get pessoa: %v", err)
	}
	if snap.Data()["nameFold"] != "jose silva" {
		t.Errorf("persisted nameFold = %v", snap.Data()["nameFold"])
	}

	// Audit na mesma operação (mesmo batch): exatamente 1 entrada, entityType=pessoa.
	audits, err := client.Collection("audit").Documents(ctx).GetAll()
	if err != nil {
		t.Fatalf("listar audit: %v", err)
	}
	if len(audits) != 1 {
		t.Fatalf("esperava 1 audit, veio %d", len(audits))
	}
	data := audits[0].Data()
	if data["entityType"] != "pessoa" {
		t.Errorf("entityType = %v, esperava pessoa", data["entityType"])
	}
	if data["targetId"] != p.ID {
		t.Errorf("targetId = %v, esperava %s", data["targetId"], p.ID)
	}
}

// TestIntegration_Contact_RoundTrip é o portão do Passo 3 do rename D1
// (contato-whatsapp-pessoa): grava um contato → relê DIRETO do snapshot
// (não pelo struct devolvido pelo service, que mascararia um descasamento
// entre a chave escrita e a lida) → assere que sobreviveu. Cobre também o
// caminho de LIMPEZA (contact=null), que R9 do Architect aponta como o mais
// fácil de esquecer por não aparecer em nenhum teste de caminho feliz — se
// algum site do rename tivesse escapado (ex.: `data["phone"]` esquecido em
// algum snapToPessoa ou `firestore.Update{Path:"phone"}` no PATCH de
// limpeza), o valor sumiria em silêncio e só este teste, que lê o mapa cru
// do Firestore em vez de confiar no struct Go, pegaria.
func TestIntegration_Contact_RoundTrip(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, Collection)
	clearCollection(t, client, "audit")
	svc := NewService(client)
	ctx := context.Background()
	editor := Principal{PessoaID: "uid-editor", Roles: atendimentoRoles()}

	p, err := svc.CreatePessoa(ctx, editor,
		CreatePessoaPayload{Name: "Round Trip", Contact: strPtr("@maria.silva")})
	if err != nil {
		t.Fatalf("CreatePessoa: %v", err)
	}

	snap, err := client.Collection(Collection).Doc(p.ID).Get(ctx)
	if err != nil {
		t.Fatalf("reler snapshot pós-criação: %v", err)
	}
	if got := snap.Data()["contact"]; got != "@maria.silva" {
		t.Fatalf("contact persistido = %v, esperava '@maria.silva' — o rename phone→contact vazou em algum site", got)
	}

	// Caminho de limpeza (R9): PATCH contact=null precisa zerar o campo no
	// documento, não só no struct devolvido — lido direto do mapa cru.
	if _, err := svc.UpdatePessoa(ctx, editor, p.ID,
		UpdatePessoaPayload{Contact: json.RawMessage(`null`)}); err != nil {
		t.Fatalf("UpdatePessoa (limpar): %v", err)
	}
	snapLimpo, err := client.Collection(Collection).Doc(p.ID).Get(ctx)
	if err != nil {
		t.Fatalf("reler snapshot pós-limpeza: %v", err)
	}
	if got := snapLimpo.Data()["contact"]; got != "" {
		t.Fatalf("contact persistido após limpeza = %v, esperava vazio — Update{Path:\"phone\"} teria escapado do rename", got)
	}
}

func TestIntegration_BuscaPorNome_PrefixMatchesAccent(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, Collection)
	clearCollection(t, client, "audit")
	svc := NewService(client)
	ctx := context.Background()

	if _, err := svc.CreatePessoa(ctx, Principal{PessoaID: "uid-1", Roles: atendimentoRoles()},
		CreatePessoaPayload{Name: "José Antônio"}); err != nil {
		t.Fatalf("create José: %v", err)
	}
	if _, err := svc.CreatePessoa(ctx, Principal{PessoaID: "uid-1", Roles: atendimentoRoles()},
		CreatePessoaPayload{Name: "Joana"}); err != nil {
		t.Fatalf("create Joana: %v", err)
	}
	if _, err := svc.CreatePessoa(ctx, Principal{PessoaID: "uid-1", Roles: atendimentoRoles()},
		CreatePessoaPayload{Name: "Carlos"}); err != nil {
		t.Fatalf("create Carlos: %v", err)
	}

	// Digitar "jose" (sem acento) deve casar "José Antônio" via nameFold prefixo.
	res, err := svc.SearchOmnibar(ctx, atendimentoRoles(), "jose")
	if err != nil {
		t.Fatalf("SearchOmnibar(nome) jose: %v", err)
	}
	if len(res) != 1 || res[0].Name != "José Antônio" {
		t.Fatalf("esperava [José Antônio], veio %d itens (%v)", len(res), namesOf(res))
	}

	// Prefixo "jo" casa José e Joana (ordenados por Name pt-BR).
	res2, err := svc.SearchOmnibar(ctx, atendimentoRoles(), "Jo")
	if err != nil {
		t.Fatalf("SearchOmnibar(nome) Jo: %v", err)
	}
	if len(res2) != 2 {
		t.Fatalf("esperava 2 (José, Joana), veio %d (%v)", len(res2), namesOf(res2))
	}
	if res2[0].Name != "Joana" || res2[1].Name != "José Antônio" {
		t.Errorf("ordem esperava [Joana, José Antônio], veio %v", namesOf(res2))
	}
}

func TestIntegration_BuscaPorContato_EqualityOnPhoneKey(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, Collection)
	clearCollection(t, client, "audit")
	svc := NewService(client)
	ctx := context.Background()

	if _, err := svc.CreatePessoa(ctx, Principal{PessoaID: "uid-1", Roles: atendimentoRoles()},
		CreatePessoaPayload{Name: "Com Telefone", Contact: strPtr("+14165551234")}); err != nil {
		t.Fatalf("create com telefone: %v", err)
	}
	if _, err := svc.CreatePessoa(ctx, Principal{PessoaID: "uid-1", Roles: atendimentoRoles()},
		CreatePessoaPayload{Name: "Outro", Contact: strPtr("+15195559999")}); err != nil {
		t.Fatalf("create outro: %v", err)
	}

	// Busca com formatação diferente mas mesmo número canônico.
	res, err := svc.SearchOmnibar(ctx, atendimentoRoles(), "+1 416 555 1234")
	if err != nil {
		t.Fatalf("SearchOmnibar(contato): %v", err)
	}
	if len(res) != 1 || res[0].Name != "Com Telefone" {
		t.Fatalf("esperava [Com Telefone], veio %d (%v)", len(res), namesOf(res))
	}
}

// TestIntegration_BuscaPorContato_Username_FindsRealRecord é o ramo NOVO da
// busca (Q3 do Analyst.md, ampliação decidida no gate): uma Pessoa cujo
// contato é username de WhatsApp precisa ser achável pela busca de contato,
// hoje inencontrável antes desta feature (achado 3 do Analyst.md).
func TestIntegration_BuscaPorContato_Username_FindsRealRecord(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, Collection)
	clearCollection(t, client, "audit")
	svc := NewService(client)
	ctx := context.Background()

	if _, err := svc.CreatePessoa(ctx, Principal{PessoaID: "uid-1", Roles: atendimentoRoles()},
		CreatePessoaPayload{Name: "Maria Silva", Contact: strPtr("@maria.silva")}); err != nil {
		t.Fatalf("create com username: %v", err)
	}
	if _, err := svc.CreatePessoa(ctx, Principal{PessoaID: "uid-1", Roles: atendimentoRoles()},
		CreatePessoaPayload{Name: "Outra Pessoa", Contact: strPtr("+15195559999")}); err != nil {
		t.Fatalf("create outra: %v", err)
	}

	res, err := svc.SearchOmnibar(ctx, atendimentoRoles(), "@maria.silva")
	if err != nil {
		t.Fatalf("SearchOmnibar(contato): %v", err)
	}
	if len(res) != 1 || res[0].Name != "Maria Silva" {
		t.Fatalf("esperava [Maria Silva], veio %d (%v)", len(res), namesOf(res))
	}
}

// TestIntegration_BuscaPorContato_Username_NormalizacaoCaixaEArroba cobre a
// normalização exigida pelo Analyst.md: "@maria.silva", "maria.silva",
// "@Maria.Silva" e "Maria.Silva" digitados na BUSCA precisam achar a MESMA
// Pessoa, gravada com contato "@maria.silva" — com ou sem "@", sem depender
// de diferença de maiúsculas.
func TestIntegration_BuscaPorContato_Username_NormalizacaoCaixaEArroba(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, Collection)
	clearCollection(t, client, "audit")
	svc := NewService(client)
	ctx := context.Background()

	if _, err := svc.CreatePessoa(ctx, Principal{PessoaID: "uid-1", Roles: atendimentoRoles()},
		CreatePessoaPayload{Name: "Maria Silva", Contact: strPtr("@maria.silva")}); err != nil {
		t.Fatalf("create: %v", err)
	}

	for _, entrada := range []string{"@maria.silva", "maria.silva", "@Maria.Silva", "Maria.Silva"} {
		t.Run(entrada, func(t *testing.T) {
			res, err := svc.SearchOmnibar(ctx, atendimentoRoles(), entrada)
			if err != nil {
				t.Fatalf("SearchOmnibar(contato)(%q): %v", entrada, err)
			}
			if len(res) != 1 || res[0].Name != "Maria Silva" {
				t.Fatalf("SearchOmnibar(contato)(%q) esperava [Maria Silva], veio %d (%v)", entrada, len(res), namesOf(res))
			}
		})
	}
}

// TestIntegration_CreatePessoa_SemMais_FoundByPhone cobre o quick fix de
// 2026-09-23: contato gravado sem "+" (caso de 117 de 152 contatos da
// importação real) ganha phoneKey pela inferência de país e é achado pela
// busca nas formas que o operador digita.
func TestIntegration_CreatePessoa_SemMais_FoundByPhone(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, Collection)
	clearCollection(t, client, "audit")
	svc := NewService(client)
	ctx := context.Background()

	p, err := svc.CreatePessoa(ctx, Principal{PessoaID: "uid-1", Roles: atendimentoRoles()},
		CreatePessoaPayload{Name: "Sem Mais", Contact: strPtr("4165551234")})
	if err != nil {
		t.Fatalf("CreatePessoa: %v", err)
	}
	// telefone-padrao-busca-final: a inferência de país agora vale também para
	// o valor gravado (supersede o "cru" do quick fix de 2026-09-23).
	if p.Contact != "+14165551234" {
		t.Errorf("Contact = %q, esperava '+14165551234' (normalizado E.164)", p.Contact)
	}
	if p.PhoneKeyRev != "43215556141" {
		t.Errorf("PhoneKeyRev = %q, esperava '43215556141'", p.PhoneKeyRev)
	}
	if p.PhoneKey != "+14165551234" {
		t.Errorf("PhoneKey = %q, esperava '+14165551234'", p.PhoneKey)
	}
	for _, entrada := range []string{"+14165551234", "4165551234", "(416) 555-1234"} {
		res, err := svc.SearchOmnibar(ctx, atendimentoRoles(), entrada)
		if err != nil {
			t.Fatalf("SearchOmnibar(contato)(%q): %v", entrada, err)
		}
		if len(res) != 1 || res[0].Name != "Sem Mais" {
			t.Fatalf("SearchOmnibar(contato)(%q) esperava [Sem Mais], veio %d (%v)", entrada, len(res), namesOf(res))
		}
	}
}

func TestIntegration_CreatePessoa_NonCanonizablePhone_NotFoundByPhone(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, Collection)
	clearCollection(t, client, "audit")
	svc := NewService(client)
	ctx := context.Background()

	// Telefone não-canonizável (7 dígitos, local): armazena contact cru, phoneKey vazio.
	// Desde o quick fix de 2026-09-23, 10/11 dígitos sem "+" CANONIZAM (inferência
	// de país igual à de guessE164) — ver o teste SemMais_FoundByPhone abaixo.
	p, err := svc.CreatePessoa(ctx, Principal{PessoaID: "uid-1", Roles: atendimentoRoles()},
		CreatePessoaPayload{Name: "Sem DDI", Contact: strPtr("555-1234")})
	if err != nil {
		t.Fatalf("CreatePessoa: %v", err)
	}
	if p.Contact != "555-1234" {
		t.Errorf("Contact = %q, esperava '555-1234' (cru)", p.Contact)
	}
	if p.PhoneKey != "" {
		t.Errorf("PhoneKey = %q, esperava '' (não-canonizável)", p.PhoneKey)
	}

	// Busca por telefone não-canonizável → [] (curto-circuito), não encontra nada.
	res, err := svc.SearchOmnibar(ctx, atendimentoRoles(), "555-1234")
	if err != nil {
		t.Fatalf("SearchOmnibar(contato): %v", err)
	}
	if len(res) != 0 {
		t.Fatalf("esperava [], veio %d (%v)", len(res), namesOf(res))
	}

	// E uma segunda pessoa sem telefone também tem phoneKey="" — a busca por
	// telefone NUNCA deve casar ambos via phoneKey=="" (Riscos §6).
	if _, err := svc.CreatePessoa(ctx, Principal{PessoaID: "uid-1", Roles: atendimentoRoles()},
		CreatePessoaPayload{Name: "Sem Telefone"}); err != nil {
		t.Fatalf("create sem telefone: %v", err)
	}
	res2, err := svc.buscarContato(ctx, "")
	if err != nil {
		t.Fatalf("buscarContato vazio: %v", err)
	}
	if len(res2) != 0 {
		t.Fatalf("busca por telefone vazio deve retornar [], veio %d", len(res2))
	}
}

// TestIntegration_BuscaPorNome_ExcludesTombstoned e
// TestIntegration_BuscaPorContato_ExcludesTombstoned cobrem o filtro de
// tombstoned (Step 24). Divergência técnica do Architect.md: o filtro precisa
// de docs reais com mergedInto preenchido — vive aqui, no arquivo de
// integration (emulator), não em service_test.go (cliente nil, testing.md
// §1) — mesma separação unit/integration já usada no resto do repo.
func TestIntegration_BuscaPorNome_ExcludesTombstoned(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, Collection)
	clearCollection(t, client, "audit")
	svc := NewService(client)
	ctx := context.Background()

	viva, err := svc.CreatePessoa(ctx, Principal{PessoaID: "uid-1", Roles: atendimentoRoles()}, CreatePessoaPayload{Name: "Zelda Viva"})
	if err != nil {
		t.Fatalf("create viva: %v", err)
	}
	mesclada, err := svc.CreatePessoa(ctx, Principal{PessoaID: "uid-1", Roles: atendimentoRoles()}, CreatePessoaPayload{Name: "Zelda Mesclada"})
	if err != nil {
		t.Fatalf("create mesclada: %v", err)
	}
	if _, err := client.Collection(Collection).Doc(mesclada.ID).Update(ctx, []firestore.Update{
		{Path: "mergedInto", Value: viva.ID},
	}); err != nil {
		t.Fatalf("tombstoning: %v", err)
	}

	res, err := svc.SearchOmnibar(ctx, atendimentoRoles(), "Zelda")
	if err != nil {
		t.Fatalf("SearchOmnibar(nome): %v", err)
	}
	if len(res) != 1 || res[0].ID != viva.ID {
		t.Fatalf("esperava só [Zelda Viva], veio %d itens (%v)", len(res), namesOf(res))
	}
}

func TestIntegration_BuscaPorContato_ExcludesTombstoned(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, Collection)
	clearCollection(t, client, "audit")
	svc := NewService(client)
	ctx := context.Background()

	mesclada, err := svc.CreatePessoa(ctx, Principal{PessoaID: "uid-1", Roles: atendimentoRoles()},
		CreatePessoaPayload{Name: "Telefone Mesclada", Contact: strPtr("+14165557777")})
	if err != nil {
		t.Fatalf("create mesclada: %v", err)
	}
	if _, err := client.Collection(Collection).Doc(mesclada.ID).Update(ctx, []firestore.Update{
		{Path: "mergedInto", Value: "id-canonico-qualquer"},
	}); err != nil {
		t.Fatalf("tombstoning: %v", err)
	}

	res, err := svc.SearchOmnibar(ctx, atendimentoRoles(), "+14165557777")
	if err != nil {
		t.Fatalf("SearchOmnibar(contato): %v", err)
	}
	if len(res) != 0 {
		t.Fatalf("esperava [] (mesclada excluída), veio %d (%v)", len(res), namesOf(res))
	}
}

// --- P9: GET /pessoas/{id} fim-a-fim, as CINCO saídas do D2. A quarta (elo
// quebrado) e a quinta (cadeia circular) são estados terminais distintos que o
// Analyst tratava junto e o ResolveChain separa: só o esgotamento de
// MaxMergeHops produz ErrCadeiaCorrompida (R2-W1). ---

// seedTombstone cria um tombstone apontando para alvoID sem passar pelo
// pessoasmerge — importá-lo daqui seria ciclo (pessoasmerge importa pessoas).
// Mesma técnica dos testes de tombstone já existentes neste arquivo.
func seedTombstone(t *testing.T, client *firestore.Client, nome, alvoID string) *Pessoa {
	t.Helper()
	ctx := context.Background()
	ref := client.Collection(Collection).NewDoc()
	now := time.Now().UTC()
	p := &Pessoa{
		ID: ref.ID, Name: nome, NameFold: FoldName(nome),
		Nicknames: []string{}, UIDs: []string{}, Roles: map[string]string{},
		CreatedAt: now, CreatedBy: ref.ID, UpdatedAt: now,
		MergedInto: alvoID, MergedAt: &now,
	}
	if _, err := ref.Set(ctx, PessoaData(p)); err != nil {
		t.Fatalf("seed tombstone %s: %v", nome, err)
	}
	return p
}

func TestIntegration_GetPessoaByID_CincoSaidas(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, Collection)
	clearCollection(t, client, "audit")
	svc := NewService(client)
	ctx := context.Background()

	t.Run("id vivo → 200 sem redirecionamento", func(t *testing.T) {
		p, err := svc.CreatePessoa(ctx, Principal{PessoaID: "uid-1", Roles: atendimentoRoles()},
			CreatePessoaPayload{Name: "Maria Viva", Contact: strPtr("+14165551234")})
		if err != nil {
			t.Fatalf("CreatePessoa: %v", err)
		}
		detail, err := svc.GetPessoaByID(ctx, atendimentoRoles(), p.ID)
		if err != nil {
			t.Fatalf("GetPessoaByID: %v", err)
		}
		if detail.ID != p.ID {
			t.Errorf("ID = %q, esperava %q", detail.ID, p.ID)
		}
		if detail.Name != "Maria Viva" {
			t.Errorf("Name = %q, esperava 'Maria Viva'", detail.Name)
		}
		if detail.PhoneKey != "+14165551234" {
			t.Errorf("PhoneKey = %q, esperava '+14165551234'", detail.PhoneKey)
		}
		if detail.RedirectedFrom != "" {
			t.Errorf("RedirectedFrom = %q, esperava vazio (leitura direta)", detail.RedirectedFrom)
		}
	})

	t.Run("id inexistente → 404", func(t *testing.T) {
		_, err := svc.GetPessoaByID(ctx, atendimentoRoles(), "pessoa-que-nao-existe")
		expectHTTPError(t, err, 404)
	})

	// Risco 5: o redirectedFrom só é observável se alguém pedir um id que virou
	// tombstone — sem este arranjo o ResolveChain no GET vira código morto verde.
	t.Run("tombstone → 200 da canônica com redirectedFrom = id pedido", func(t *testing.T) {
		viva, err := svc.CreatePessoa(ctx, Principal{PessoaID: "uid-1", Roles: atendimentoRoles()},
			CreatePessoaPayload{Name: "Ana Sobrevivente"})
		if err != nil {
			t.Fatalf("create viva: %v", err)
		}
		absorvida := seedTombstone(t, client, "Ana Absorvida", viva.ID)

		detail, err := svc.GetPessoaByID(ctx, atendimentoRoles(), absorvida.ID)
		if err != nil {
			t.Fatalf("GetPessoaByID(absorvida): %v", err)
		}
		if detail.ID != viva.ID {
			t.Errorf("ID = %q, esperava a canônica %q", detail.ID, viva.ID)
		}
		if detail.Name != "Ana Sobrevivente" {
			t.Errorf("Name = %q, esperava a canônica 'Ana Sobrevivente'", detail.Name)
		}
		if detail.RedirectedFrom != absorvida.ID {
			t.Errorf("RedirectedFrom = %q, esperava o id PEDIDO %q", detail.RedirectedFrom, absorvida.ID)
		}
	})

	// R2-W1: elo quebrado sai como 404, não 500 — o ResolveChain devolve
	// ErrPessoaNaoEncontrada no primeiro hop NotFound, seja ele o id pedido ou
	// um elo do meio.
	t.Run("elo quebrado (mergedInto para doc inexistente) → 404", func(t *testing.T) {
		orfa := seedTombstone(t, client, "Elo Quebrado", "alvo-que-nunca-existiu")
		_, err := svc.GetPessoaByID(ctx, atendimentoRoles(), orfa.ID)
		expectHTTPError(t, err, 404)
	})

	// Só o esgotamento de MaxMergeHops produz ErrCadeiaCorrompida → 500: dado
	// corrompido é falha de servidor, não do chamador.
	t.Run("cadeia circular → 500", func(t *testing.T) {
		ctx := context.Background()
		aRef := client.Collection(Collection).NewDoc()
		bRef := client.Collection(Collection).NewDoc()
		now := time.Now().UTC()
		for _, par := range []struct {
			ref  *firestore.DocumentRef
			nome string
			alvo string
		}{
			{aRef, "Ciclo A", bRef.ID},
			{bRef, "Ciclo B", aRef.ID},
		} {
			p := &Pessoa{
				ID: par.ref.ID, Name: par.nome, NameFold: FoldName(par.nome),
				Nicknames: []string{}, UIDs: []string{}, Roles: map[string]string{},
				CreatedAt: now, CreatedBy: par.ref.ID, UpdatedAt: now,
				MergedInto: par.alvo, MergedAt: &now,
			}
			if _, err := par.ref.Set(ctx, PessoaData(p)); err != nil {
				t.Fatalf("seed %s: %v", par.nome, err)
			}
		}
		_, err := svc.GetPessoaByID(ctx, atendimentoRoles(), aRef.ID)
		expectHTTPError(t, err, 500)
	})
}

// --- P9: PATCH /pessoas/{id} fim-a-fim. ---

func countAudits(t *testing.T, client *firestore.Client) int {
	t.Helper()
	snaps, err := client.Collection("audit").Documents(context.Background()).GetAll()
	if err != nil {
		t.Fatalf("listar audit: %v", err)
	}
	return len(snaps)
}

func TestIntegration_UpdatePessoa(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	svc := NewService(client)
	ctx := context.Background()
	editor := Principal{PessoaID: "uid-editor", Nome: "Editora", Roles: membrosRoles()}

	// criarPessoa devolve uma Pessoa nova numa coleção recém-limpa, para que a
	// contagem de audits de cada subteste comece de um estado conhecido.
	criarPessoa := func(t *testing.T, nome string, contact *string) *Pessoa {
		t.Helper()
		clearCollection(t, client, Collection)
		clearCollection(t, client, "audit")
		p, err := svc.CreatePessoa(ctx, editor, CreatePessoaPayload{Name: nome, Contact: contact})
		if err != nil {
			t.Fatalf("CreatePessoa: %v", err)
		}
		return p
	}

	t.Run("só nome: telefone intocado, nameFold recalculado", func(t *testing.T) {
		p := criarPessoa(t, "Maira Souza", strPtr("+14165551234"))
		detail, err := svc.UpdatePessoa(ctx, editor, p.ID,
			UpdatePessoaPayload{Name: json.RawMessage(`"Maria Souza"`)})
		if err != nil {
			t.Fatalf("UpdatePessoa: %v", err)
		}
		if detail.Name != "Maria Souza" {
			t.Errorf("Name = %q, esperava 'Maria Souza'", detail.Name)
		}
		if detail.NameFold != "maria souza" {
			t.Errorf("NameFold = %q, esperava 'maria souza'", detail.NameFold)
		}
		if detail.Contact != "+14165551234" || detail.PhoneKey != "+14165551234" {
			t.Errorf("telefone mudou sem ser pedido: contact=%q phoneKey=%q", detail.Contact, detail.PhoneKey)
		}
		snap, err := client.Collection(Collection).Doc(p.ID).Get(ctx)
		if err != nil {
			t.Fatalf("reler: %v", err)
		}
		if snap.Data()["nameFold"] != "maria souza" {
			t.Errorf("nameFold persistido = %v, esperava 'maria souza'", snap.Data()["nameFold"])
		}
	})

	t.Run("só telefone: nome intocado, phoneKey recalculado", func(t *testing.T) {
		p := criarPessoa(t, "João Lima", strPtr("+14165551234"))
		detail, err := svc.UpdatePessoa(ctx, editor, p.ID,
			UpdatePessoaPayload{Contact: json.RawMessage(`"+15195559999"`)})
		if err != nil {
			t.Fatalf("UpdatePessoa: %v", err)
		}
		if detail.Name != "João Lima" || detail.NameFold != "joao lima" {
			t.Errorf("nome mudou sem ser pedido: name=%q nameFold=%q", detail.Name, detail.NameFold)
		}
		if detail.PhoneKey != "+15195559999" {
			t.Errorf("PhoneKey = %q, esperava '+15195559999'", detail.PhoneKey)
		}
	})

	t.Run("contact null limpa contact, phoneKey E usernameKey", func(t *testing.T) {
		p := criarPessoa(t, "Sem Telefone Agora", strPtr("+14165551234"))
		detail, err := svc.UpdatePessoa(ctx, editor, p.ID,
			UpdatePessoaPayload{Contact: json.RawMessage(`null`)})
		if err != nil {
			t.Fatalf("UpdatePessoa: %v", err)
		}
		if detail.Contact != "" {
			t.Errorf("Contact = %q, esperava vazio", detail.Contact)
		}
		if detail.PhoneKey != "" {
			t.Errorf("PhoneKey = %q, esperava vazio — a chave derivada tem de ir junto", detail.PhoneKey)
		}
		if detail.UsernameKey != "" {
			t.Errorf("UsernameKey = %q, esperava vazio — a chave derivada tem de ir junto", detail.UsernameKey)
		}
		snap, err := client.Collection(Collection).Doc(p.ID).Get(ctx)
		if err != nil {
			t.Fatalf("reler: %v", err)
		}
		if snap.Data()["contact"] != "" || snap.Data()["phoneKey"] != "" || snap.Data()["usernameKey"] != "" {
			t.Errorf("persistido contact=%v phoneKey=%v usernameKey=%v, esperava os três vazios",
				snap.Data()["contact"], snap.Data()["phoneKey"], snap.Data()["usernameKey"])
		}
	})

	t.Run("editar telefone→username troca phoneKey por usernameKey (nunca as duas)", func(t *testing.T) {
		p := criarPessoa(t, "Contato Estranho", strPtr("+14165551234"))
		detail, err := svc.UpdatePessoa(ctx, editor, p.ID,
			UpdatePessoaPayload{Contact: json.RawMessage(`"@instagram"`)})
		if err != nil {
			t.Fatalf("UpdatePessoa: %v", err)
		}
		if detail.Contact != "@instagram" {
			t.Errorf("Contact = %q, esperava o valor cru '@instagram'", detail.Contact)
		}
		// "@instagram" CASA a gramática de username (D2) — não é mais o caso
		// "não-canonizável" que este teste testava antes desta feature.
		if detail.PhoneKey != "" {
			t.Errorf("PhoneKey = %q, esperava vazio (a Pessoa deixou de ser telefone)", detail.PhoneKey)
		}
		if detail.UsernameKey != "instagram" {
			t.Errorf("UsernameKey = %q, esperava 'instagram'", detail.UsernameKey)
		}
		snap, err := client.Collection(Collection).Doc(p.ID).Get(ctx)
		if err != nil {
			t.Fatalf("reler: %v", err)
		}
		if snap.Data()["phoneKey"] != "" || snap.Data()["usernameKey"] != "instagram" {
			t.Errorf("persistido phoneKey=%v usernameKey=%v, esperava ('', 'instagram') — troca de tipo não pode deixar phoneKey ÓRFÃ da fase anterior",
				snap.Data()["phoneKey"], snap.Data()["usernameKey"])
		}
	})

	t.Run("tombstone → 409", func(t *testing.T) {
		clearCollection(t, client, Collection)
		clearCollection(t, client, "audit")
		viva, err := svc.CreatePessoa(ctx, editor, CreatePessoaPayload{Name: "Sobrevivente"})
		if err != nil {
			t.Fatalf("create viva: %v", err)
		}
		absorvida := seedTombstone(t, client, "Absorvida", viva.ID)

		_, err = svc.UpdatePessoa(ctx, editor, absorvida.ID,
			UpdatePessoaPayload{Name: json.RawMessage(`"Tentativa"`)})
		expectHTTPError(t, err, 409)

		// A transação abortou: nem mutação, nem audit.
		snap, err := client.Collection(Collection).Doc(absorvida.ID).Get(ctx)
		if err != nil {
			t.Fatalf("reler tombstone: %v", err)
		}
		if snap.Data()["name"] != "Absorvida" {
			t.Errorf("tombstone foi editado: name=%v", snap.Data()["name"])
		}
	})

	t.Run("id inexistente → 404", func(t *testing.T) {
		clearCollection(t, client, Collection)
		clearCollection(t, client, "audit")
		_, err := svc.UpdatePessoa(ctx, editor, "pessoa-que-nao-existe",
			UpdatePessoaPayload{Name: json.RawMessage(`"Fantasma"`)})
		expectHTTPError(t, err, 404)
	})

	// D4: corpo vazio devolve o estado atual e NÃO grava audit — o early-return
	// nem chega a abrir transação.
	t.Run("corpo vazio → 200 sem audit novo", func(t *testing.T) {
		p := criarPessoa(t, "Intocada", strPtr("+14165551234"))
		antes := countAudits(t, client)

		detail, err := svc.UpdatePessoa(ctx, editor, p.ID, UpdatePessoaPayload{})
		if err != nil {
			t.Fatalf("UpdatePessoa: %v", err)
		}
		if detail.Name != "Intocada" {
			t.Errorf("Name = %q, esperava o estado atual 'Intocada'", detail.Name)
		}
		if depois := countAudits(t, client); depois != antes {
			t.Errorf("audits = %d, esperava %d — corpo vazio não pode gravar auditoria", depois, antes)
		}
	})

	// AD-002: mutação + audit no MESMO commit. Uma edição real grava exatamente
	// uma entrada nova, apontando para a Pessoa editada.
	t.Run("audit gravado no mesmo commit da mutação", func(t *testing.T) {
		p := criarPessoa(t, "Auditada", nil)
		antes := countAudits(t, client)

		if _, err := svc.UpdatePessoa(ctx, editor, p.ID,
			UpdatePessoaPayload{Name: json.RawMessage(`"Auditada Corrigida"`)}); err != nil {
			t.Fatalf("UpdatePessoa: %v", err)
		}

		snaps, err := client.Collection("audit").Documents(ctx).GetAll()
		if err != nil {
			t.Fatalf("listar audit: %v", err)
		}
		if len(snaps) != antes+1 {
			t.Fatalf("audits = %d, esperava %d (exatamente uma entrada nova)", len(snaps), antes+1)
		}
		var novo map[string]interface{}
		for _, s := range snaps {
			if d := s.Data(); d["targetId"] == p.ID && d["action"] != nil {
				if a, _ := d["action"].(string); strings.Contains(a, "atualizada") {
					novo = d
				}
			}
		}
		if novo == nil {
			t.Fatalf("nenhum audit de 'pessoa atualizada' para %s", p.ID)
		}
		if novo["entityType"] != "pessoa" {
			t.Errorf("entityType = %v, esperava pessoa", novo["entityType"])
		}
		if novo["actorPessoaId"] != editor.PessoaID {
			t.Errorf("actorPessoaId = %v, esperava %q", novo["actorPessoaId"], editor.PessoaID)
		}
	})
}

// TestIntegration_UpdatePessoa_Recanonizacao é o sensor do modo de falha CENTRAL
// da P9 (D5): gravar name sem recalcular nameFold deixa a Pessoa inencontrável
// pela busca — o documento fica correto e a operadora conclui que "sumiu".
// Por isso o teste BUSCA a Pessoa pelo nome novo, em vez de só reler o doc:
// reler passaria verde mesmo com a chave derivada podre.
func TestIntegration_UpdatePessoa_Recanonizacao(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, Collection)
	clearCollection(t, client, "audit")
	svc := NewService(client)
	ctx := context.Background()
	editor := Principal{PessoaID: "uid-editor", Nome: "Editora", Roles: membrosRoles()}

	p, err := svc.CreatePessoa(ctx, editor, CreatePessoaPayload{Name: "Maira Gonçalves"})
	if err != nil {
		t.Fatalf("CreatePessoa: %v", err)
	}
	// A busca pelo nome errado a acha — é o estado de partida.
	antes, err := svc.SearchOmnibar(ctx, membrosRoles(), "Maira")
	if err != nil {
		t.Fatalf("SearchOmnibar(nome) antes: %v", err)
	}
	if len(antes) != 1 {
		t.Fatalf("antes da edição, busca por 'Maira' devia achar 1, veio %d", len(antes))
	}

	if _, err := svc.UpdatePessoa(ctx, editor, p.ID,
		UpdatePessoaPayload{Name: json.RawMessage(`"Maria Gonçalves"`)}); err != nil {
		t.Fatalf("UpdatePessoa: %v", err)
	}

	// Acha pelo nome NOVO (inclusive sem acento — o fold é o mesmo da criação).
	depois, err := svc.SearchOmnibar(ctx, membrosRoles(), "maria goncalves")
	if err != nil {
		t.Fatalf("SearchOmnibar(nome) depois: %v", err)
	}
	if len(depois) != 1 || depois[0].ID != p.ID {
		t.Fatalf("busca pelo nome novo devia achar a Pessoa editada, veio %d (%v)", len(depois), namesOf(depois))
	}

	// E NÃO acha mais pelo nome antigo — senão a chave velha ficou para trás.
	orfa, err := svc.SearchOmnibar(ctx, membrosRoles(), "Maira")
	if err != nil {
		t.Fatalf("SearchOmnibar(nome) nome antigo: %v", err)
	}
	if len(orfa) != 0 {
		t.Fatalf("busca pelo nome ANTIGO ainda acha %d — nameFold não foi recanonizado", len(orfa))
	}
}

// TestIntegration_UpdatePessoa_NaoClobbaRolesEUIDs blinda o Risco 3: o caminho
// óbvio (reusar PessoaData no PATCH) reescreveria o doc INTEIRO e apagaria
// roles/uids/createdBy que esta mordida nem sabe editar. O dano só apareceria
// no próximo login da pessoa.
//
// ALCANCE REAL DESTE SENSOR (medido, não suposto): ele pega o clobber que monta
// uma Pessoa do zero e a serializa. NÃO pega tx.Set(PessoaData(snapToPessoa(snap)))
// — snapToPessoa lê exatamente os 12 campos que PessoaData escreve, então esse
// round-trip é lossless e passaria verde aqui. Contra ESSE caminho o que protege
// é a escrita por caminhos nomeados sob concorrência (uma atribuição de papel
// entre o tx.Get e o commit), que não é testável de forma determinística contra
// o emulador. Registrado para a Fase 5 não ler este teste como prova mais forte
// do que ele é.
func TestIntegration_UpdatePessoa_NaoClobbaRolesEUIDs(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, Collection)
	clearCollection(t, client, "audit")
	svc := NewService(client)
	ctx := context.Background()
	editor := Principal{PessoaID: "uid-editor", Nome: "Editora", Roles: membrosRoles()}

	// Semeada direto para nascer com roles e uids preenchidos — CreatePessoa os
	// inicializa vazios de propósito (sem write path nesta fatia).
	ref := client.Collection(Collection).NewDoc()
	now := time.Now().UTC()
	original := &Pessoa{
		ID: ref.ID, Name: "Admin Typo", NameFold: FoldName("Admin Typo"),
		Contact: "+14165551234", PhoneKey: "+14165551234",
		Nicknames: []string{"Adm"}, UIDs: []string{"uid-firebase-1"},
		Roles:     map[string]string{"gestao": "admin", "almoco": "voluntario"},
		CreatedAt: now, CreatedBy: "uid-criador", UpdatedAt: now,
	}
	if _, err := ref.Set(ctx, PessoaData(original)); err != nil {
		t.Fatalf("seed: %v", err)
	}

	if _, err := svc.UpdatePessoa(ctx, editor, ref.ID,
		UpdatePessoaPayload{Name: json.RawMessage(`"Admin Correto"`)}); err != nil {
		t.Fatalf("UpdatePessoa: %v", err)
	}

	snap, err := ref.Get(ctx)
	if err != nil {
		t.Fatalf("reler: %v", err)
	}
	depois := snapToPessoa(snap)

	if depois.Name != "Admin Correto" {
		t.Errorf("Name = %q, esperava 'Admin Correto'", depois.Name)
	}
	if depois.Roles["gestao"] != "admin" || depois.Roles["almoco"] != "voluntario" {
		t.Errorf("roles clobbados: %v — o PATCH não pode usar PessoaData()", depois.Roles)
	}
	if len(depois.UIDs) != 1 || depois.UIDs[0] != "uid-firebase-1" {
		t.Errorf("uids clobbados: %v", depois.UIDs)
	}
	if len(depois.Nicknames) != 1 || depois.Nicknames[0] != "Adm" {
		t.Errorf("nicknames clobbados: %v", depois.Nicknames)
	}
	if depois.CreatedBy != "uid-criador" {
		t.Errorf("CreatedBy = %q, esperava 'uid-criador' intacto", depois.CreatedBy)
	}
}

func namesOf(ps []*Pessoa) []string {
	out := make([]string, len(ps))
	for i, p := range ps {
		out[i] = p.Name
	}
	return out
}

// TestIntegration_ResolvePrincipal cobre os quatro casos de uid → pessoaId →
// pessoas/{id} (Architect Riscos §3): vinculado (resolve normalmente),
// pessoaId ausente, pessoaId órfão (Pessoa não existe) e uid nunca logado
// (users/{uid} não existe). Nos três últimos, o caminho de autorização NEGA
// (Principal vazio), nunca cura — curar é responsabilidade exclusiva do login
// (admin.SyncUser).
func TestIntegration_ResolvePrincipal(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "users")
	clearCollection(t, client, Collection)
	ctx := context.Background()
	svc := NewService(client)

	t.Run("vinculado", func(t *testing.T) {
		pessoaRef := client.Collection(Collection).NewDoc()
		now := time.Now().UTC()
		pessoa := &Pessoa{
			ID:        pessoaRef.ID,
			Name:      "Ana Vinculada",
			NameFold:  FoldName("Ana Vinculada"),
			Nicknames: []string{},
			UIDs:      []string{"uid-vinculado"},
			Roles:     map[string]string{"almoco": "voluntario"},
			CreatedAt: now,
			CreatedBy: pessoaRef.ID,
			UpdatedAt: now,
		}
		if _, err := pessoaRef.Set(ctx, PessoaData(pessoa)); err != nil {
			t.Fatalf("seed pessoa: %v", err)
		}
		if _, err := client.Collection("users").Doc("uid-vinculado").Set(ctx, map[string]interface{}{
			"uid": "uid-vinculado", "pessoaId": pessoaRef.ID, "createdAt": now, "lastLoginAt": now,
		}); err != nil {
			t.Fatalf("seed user: %v", err)
		}

		pr, err := svc.ResolvePrincipal(ctx, "uid-vinculado")
		if err != nil {
			t.Fatalf("ResolvePrincipal: %v", err)
		}
		if pr.Empty() {
			t.Fatalf("esperava Principal preenchido, veio vazio")
		}
		if pr.PessoaID != pessoaRef.ID {
			t.Errorf("PessoaID = %q, esperava %q", pr.PessoaID, pessoaRef.ID)
		}
		if pr.Nome != "Ana Vinculada" {
			t.Errorf("Nome = %q, esperava Ana Vinculada", pr.Nome)
		}
		if pr.Roles["almoco"] != "voluntario" {
			t.Errorf("Roles[almoco] = %q, esperava voluntario", pr.Roles["almoco"])
		}
	})

	t.Run("pessoaId ausente", func(t *testing.T) {
		now := time.Now().UTC()
		if _, err := client.Collection("users").Doc("uid-sem-pessoa").Set(ctx, map[string]interface{}{
			"uid": "uid-sem-pessoa", "createdAt": now, "lastLoginAt": now,
		}); err != nil {
			t.Fatalf("seed user: %v", err)
		}
		pr, err := svc.ResolvePrincipal(ctx, "uid-sem-pessoa")
		if err != nil {
			t.Fatalf("ResolvePrincipal: %v", err)
		}
		if !pr.Empty() {
			t.Errorf("esperava Principal vazio (nega, não cura), veio %+v", pr)
		}
	})

	t.Run("pessoaId órfão", func(t *testing.T) {
		now := time.Now().UTC()
		if _, err := client.Collection("users").Doc("uid-orfao").Set(ctx, map[string]interface{}{
			"uid": "uid-orfao", "pessoaId": "pessoa-que-nao-existe", "createdAt": now, "lastLoginAt": now,
		}); err != nil {
			t.Fatalf("seed user: %v", err)
		}
		pr, err := svc.ResolvePrincipal(ctx, "uid-orfao")
		if err != nil {
			t.Fatalf("ResolvePrincipal: %v", err)
		}
		if !pr.Empty() {
			t.Errorf("esperava Principal vazio (pessoaId órfão nega, não cura), veio %+v", pr)
		}
	})

	t.Run("uid não vinculado (users/{uid} não existe)", func(t *testing.T) {
		pr, err := svc.ResolvePrincipal(ctx, "uid-nunca-logou")
		if err != nil {
			t.Fatalf("ResolvePrincipal: %v", err)
		}
		if !pr.Empty() {
			t.Errorf("esperava Principal vazio, veio %+v", pr)
		}
	})

	// D2/R2-N2: ponteiro para tombstone segue a cadeia e concede o acesso da
	// pessoa VIVA — não é "nenhuma regra de autorização muda" no sentido de
	// "resultado idêntico", é "como o sujeito é encontrado" que muda.
	t.Run("ponteiro para tombstone segue a cadeia até o registro vivo", func(t *testing.T) {
		vivaRef := client.Collection(Collection).NewDoc()
		now := time.Now().UTC()
		viva := &Pessoa{
			ID: vivaRef.ID, Name: "Bia Viva", NameFold: FoldName("Bia Viva"),
			Nicknames: []string{}, UIDs: []string{}, Roles: map[string]string{"membros": "secretario"},
			CreatedAt: now, CreatedBy: vivaRef.ID, UpdatedAt: now,
		}
		if _, err := vivaRef.Set(ctx, PessoaData(viva)); err != nil {
			t.Fatalf("seed viva: %v", err)
		}
		tombstoneRef := client.Collection(Collection).NewDoc()
		tombstone := &Pessoa{
			ID: tombstoneRef.ID, Name: "Bia Absorvida", NameFold: FoldName("Bia Absorvida"),
			Nicknames: []string{}, UIDs: []string{}, Roles: map[string]string{},
			CreatedAt: now, CreatedBy: tombstoneRef.ID, UpdatedAt: now,
			MergedInto: vivaRef.ID, MergedAt: &now,
		}
		if _, err := tombstoneRef.Set(ctx, PessoaData(tombstone)); err != nil {
			t.Fatalf("seed tombstone: %v", err)
		}
		if _, err := client.Collection("users").Doc("uid-tombstone").Set(ctx, map[string]interface{}{
			"uid": "uid-tombstone", "pessoaId": tombstoneRef.ID, "createdAt": now, "lastLoginAt": now,
		}); err != nil {
			t.Fatalf("seed user: %v", err)
		}

		pr, err := svc.ResolvePrincipal(ctx, "uid-tombstone")
		if err != nil {
			t.Fatalf("ResolvePrincipal: %v", err)
		}
		if pr.Empty() {
			t.Fatalf("esperava Principal preenchido (segue a cadeia), veio vazio")
		}
		if pr.PessoaID != vivaRef.ID {
			t.Errorf("PessoaID = %q, esperava %q (canônico, não o ponteiro)", pr.PessoaID, vivaRef.ID)
		}
		if pr.Roles["membros"] != "secretario" {
			t.Errorf("Roles[membros] = %q, esperava secretario (papéis da pessoa viva)", pr.Roles["membros"])
		}

		// D2: autorizar segue, nunca grava — nem o ponteiro nem o tombstone
		// podem ter mudado.
		userSnap, err := client.Collection("users").Doc("uid-tombstone").Get(ctx)
		if err != nil {
			t.Fatalf("reler user: %v", err)
		}
		if userSnap.Data()["pessoaId"] != tombstoneRef.ID {
			t.Errorf("users/uid-tombstone.pessoaId mudou para %v — ResolvePrincipal não pode escrever", userSnap.Data()["pessoaId"])
		}
		tombstoneSnap, err := tombstoneRef.Get(ctx)
		if err != nil {
			t.Fatalf("reler tombstone: %v", err)
		}
		if tombstoneSnap.Data()["mergedInto"] != vivaRef.ID {
			t.Errorf("tombstone.mergedInto mudou — ResolvePrincipal não pode escrever")
		}
	})

	t.Run("cadeia dupla resolve até o final", func(t *testing.T) {
		now := time.Now().UTC()
		finalRef := client.Collection(Collection).NewDoc()
		final := &Pessoa{
			ID: finalRef.ID, Name: "Carla Final", NameFold: FoldName("Carla Final"),
			Nicknames: []string{}, UIDs: []string{}, Roles: map[string]string{"atendimento": "atendente"},
			CreatedAt: now, CreatedBy: finalRef.ID, UpdatedAt: now,
		}
		if _, err := finalRef.Set(ctx, PessoaData(final)); err != nil {
			t.Fatalf("seed final: %v", err)
		}
		meioRef := client.Collection(Collection).NewDoc()
		meio := &Pessoa{
			ID: meioRef.ID, Name: "Carla Meio", NameFold: FoldName("Carla Meio"),
			Nicknames: []string{}, UIDs: []string{}, Roles: map[string]string{},
			CreatedAt: now, CreatedBy: meioRef.ID, UpdatedAt: now,
			MergedInto: finalRef.ID, MergedAt: &now,
		}
		if _, err := meioRef.Set(ctx, PessoaData(meio)); err != nil {
			t.Fatalf("seed meio: %v", err)
		}
		primeiraRef := client.Collection(Collection).NewDoc()
		primeira := &Pessoa{
			ID: primeiraRef.ID, Name: "Carla Primeira", NameFold: FoldName("Carla Primeira"),
			Nicknames: []string{}, UIDs: []string{}, Roles: map[string]string{},
			CreatedAt: now, CreatedBy: primeiraRef.ID, UpdatedAt: now,
			MergedInto: meioRef.ID, MergedAt: &now,
		}
		if _, err := primeiraRef.Set(ctx, PessoaData(primeira)); err != nil {
			t.Fatalf("seed primeira: %v", err)
		}
		if _, err := client.Collection("users").Doc("uid-cadeia-dupla").Set(ctx, map[string]interface{}{
			"uid": "uid-cadeia-dupla", "pessoaId": primeiraRef.ID, "createdAt": now, "lastLoginAt": now,
		}); err != nil {
			t.Fatalf("seed user: %v", err)
		}

		pr, err := svc.ResolvePrincipal(ctx, "uid-cadeia-dupla")
		if err != nil {
			t.Fatalf("ResolvePrincipal: %v", err)
		}
		if pr.PessoaID != finalRef.ID {
			t.Errorf("PessoaID = %q, esperava %q (dois saltos até o final)", pr.PessoaID, finalRef.ID)
		}
		if pr.Roles["atendimento"] != "atendente" {
			t.Errorf("Roles[atendimento] = %q, esperava atendente", pr.Roles["atendimento"])
		}
	})

	// Cadeia corrompida (laço) também nega — o unit do Step 15 cobre
	// ResolveChain isoladamente; este cobre o mapeamento sentinela → negação
	// dentro de ResolvePrincipal, contra o emulador real (R1-W4).
	t.Run("cadeia corrompida (laço) devolve Principal vazio", func(t *testing.T) {
		now := time.Now().UTC()
		aRef := client.Collection(Collection).NewDoc()
		bRef := client.Collection(Collection).NewDoc()
		a := &Pessoa{
			ID: aRef.ID, Name: "Loop A", NameFold: FoldName("Loop A"),
			Nicknames: []string{}, UIDs: []string{}, Roles: map[string]string{},
			CreatedAt: now, CreatedBy: aRef.ID, UpdatedAt: now,
			MergedInto: bRef.ID, MergedAt: &now,
		}
		b := &Pessoa{
			ID: bRef.ID, Name: "Loop B", NameFold: FoldName("Loop B"),
			Nicknames: []string{}, UIDs: []string{}, Roles: map[string]string{},
			CreatedAt: now, CreatedBy: bRef.ID, UpdatedAt: now,
			MergedInto: aRef.ID, MergedAt: &now,
		}
		if _, err := aRef.Set(ctx, PessoaData(a)); err != nil {
			t.Fatalf("seed a: %v", err)
		}
		if _, err := bRef.Set(ctx, PessoaData(b)); err != nil {
			t.Fatalf("seed b: %v", err)
		}
		if _, err := client.Collection("users").Doc("uid-laco").Set(ctx, map[string]interface{}{
			"uid": "uid-laco", "pessoaId": aRef.ID, "createdAt": now, "lastLoginAt": now,
		}); err != nil {
			t.Fatalf("seed user: %v", err)
		}

		pr, err := svc.ResolvePrincipal(ctx, "uid-laco")
		if err != nil {
			t.Fatalf("ResolvePrincipal: %v", err)
		}
		if !pr.Empty() {
			t.Errorf("esperava Principal vazio (cadeia corrompida nega), veio %+v", pr)
		}
	})
}

// TestIntegration_PreencherContatoSeVazio prova os três desfechos do
// Architect.md §D11 (tasks.md Passo 4): vazio → preenche com 1 audit no
// mesmo commit; já preenchido → JaTinhaContato, sem escrita nem audit;
// tombstone → Tombstone.
func TestIntegration_PreencherContatoSeVazio(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, Collection)
	clearCollection(t, client, "audit")
	svc := NewService(client)
	ctx := context.Background()
	ator := Principal{PessoaID: "ator-importacao", Nome: "Importação de dados reais", Roles: atendimentoRoles()}

	t.Run("vazio → preenche, com 1 audit no mesmo commit", func(t *testing.T) {
		p, err := svc.CreatePessoa(ctx, ator, CreatePessoaPayload{Name: "Contato Vazio"})
		if err != nil {
			t.Fatalf("create: %v", err)
		}
		auditAntes, err := client.Collection(audit.Collection).Documents(ctx).GetAll()
		if err != nil {
			t.Fatalf("audit antes: %v", err)
		}

		resultado, err := svc.PreencherContatoSeVazio(ctx, ator, p.ID, "+14165559999", "almoco", "exec-1")
		if err != nil {
			t.Fatalf("PreencherContatoSeVazio: %v", err)
		}
		if resultado != Preenchido {
			t.Fatalf("resultado = %q, esperava %q", resultado, Preenchido)
		}

		snap, err := client.Collection(Collection).Doc(p.ID).Get(ctx)
		if err != nil {
			t.Fatalf("get: %v", err)
		}
		if snap.Data()["contact"] != "+14165559999" {
			t.Errorf("contact = %v, esperava +14165559999", snap.Data()["contact"])
		}
		if snap.Data()["phoneKey"] != "+14165559999" {
			t.Errorf("phoneKey = %v, esperava +14165559999", snap.Data()["phoneKey"])
		}

		auditDepois, err := client.Collection(audit.Collection).Documents(ctx).GetAll()
		if err != nil {
			t.Fatalf("audit depois: %v", err)
		}
		if len(auditDepois)-len(auditAntes) != 1 {
			t.Errorf("audits novos = %d, esperava 1", len(auditDepois)-len(auditAntes))
		}
		const esperado = "contato preenchido pela importação almoco (exec-1)"
		achou := false
		for _, d := range auditDepois {
			if d.Data()["targetId"] == p.ID && d.Data()["action"] == esperado {
				achou = true
			}
		}
		if !achou {
			t.Errorf("audit com action %q não encontrado para %s", esperado, p.ID)
		}
	})

	t.Run("já preenchido → JaTinhaContato, sem nada escrito e sem audit", func(t *testing.T) {
		p, err := svc.CreatePessoa(ctx, ator, CreatePessoaPayload{Name: "Contato Cheio", Contact: strPtr("+14165550001")})
		if err != nil {
			t.Fatalf("create: %v", err)
		}
		auditAntes, err := client.Collection(audit.Collection).Documents(ctx).GetAll()
		if err != nil {
			t.Fatalf("audit antes: %v", err)
		}

		resultado, err := svc.PreencherContatoSeVazio(ctx, ator, p.ID, "+14165559999", "almoco", "exec-1")
		if err != nil {
			t.Fatalf("PreencherContatoSeVazio: %v", err)
		}
		if resultado != JaTinhaContato {
			t.Fatalf("resultado = %q, esperava %q", resultado, JaTinhaContato)
		}

		snap, err := client.Collection(Collection).Doc(p.ID).Get(ctx)
		if err != nil {
			t.Fatalf("get: %v", err)
		}
		if snap.Data()["contact"] != "+14165550001" {
			t.Errorf("contact mudou para %v, esperava permanecer +14165550001", snap.Data()["contact"])
		}

		auditDepois, err := client.Collection(audit.Collection).Documents(ctx).GetAll()
		if err != nil {
			t.Fatalf("audit depois: %v", err)
		}
		if len(auditDepois) != len(auditAntes) {
			t.Errorf("audits novos = %d, esperava 0", len(auditDepois)-len(auditAntes))
		}
	})

	t.Run("tombstone → Tombstone", func(t *testing.T) {
		viva, err := svc.CreatePessoa(ctx, ator, CreatePessoaPayload{Name: "Canônica"})
		if err != nil {
			t.Fatalf("create viva: %v", err)
		}
		mesclada, err := svc.CreatePessoa(ctx, ator, CreatePessoaPayload{Name: "Absorvida"})
		if err != nil {
			t.Fatalf("create mesclada: %v", err)
		}
		if _, err := client.Collection(Collection).Doc(mesclada.ID).Update(ctx, []firestore.Update{
			{Path: "mergedInto", Value: viva.ID},
		}); err != nil {
			t.Fatalf("tombstoning: %v", err)
		}

		resultado, err := svc.PreencherContatoSeVazio(ctx, ator, mesclada.ID, "+14165559999", "almoco", "exec-1")
		if err != nil {
			t.Fatalf("PreencherContatoSeVazio: %v", err)
		}
		if resultado != Tombstone {
			t.Fatalf("resultado = %q, esperava %q", resultado, Tombstone)
		}
	})
}
