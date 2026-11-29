package pessoas

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"cloud.google.com/go/firestore"
)

// Integração (emulador) do telefone-padrao-busca-final: gravação em E.164,
// phoneKeyRev e busca pelo final do número. Pula sem emulador (AD-008).

func novoPessoaTel(t *testing.T, svc *Service, nome string, contato *string) *Pessoa {
	t.Helper()
	p, err := svc.CreatePessoa(context.Background(),
		Principal{PessoaID: "uid-1", Nome: "Atendente", Roles: atendimentoRoles()},
		CreatePessoaPayload{Name: nome, Contact: contato})
	if err != nil {
		t.Fatalf("CreatePessoa(%s): %v", nome, err)
	}
	return p
}

func TestIntegration_Telefone_CreateGravaE164EChaves(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, Collection)
	clearCollection(t, client, "audit")
	svc := NewService(client)
	ctx := context.Background()

	p := novoPessoaTel(t, svc, "Ana Formatada", strPtr("+1 (416) 555-7391"))
	snap, err := client.Collection(Collection).Doc(p.ID).Get(ctx)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	for campo, want := range map[string]string{
		"contact": "+14165557391", "phoneKey": "+14165557391", "phoneKeyRev": "19375556141", "usernameKey": "",
	} {
		if got := snap.Data()[campo]; got != want {
			t.Errorf("%s = %v, esperava %q", campo, got, want)
		}
	}

	// contato que não é telefone fica como veio (só trim) e sem phoneKeyRev.
	livre := novoPessoaTel(t, svc, "Bia Recado", strPtr("  Recado do vizinho  "))
	snap2, err := client.Collection(Collection).Doc(livre.ID).Get(ctx)
	if err != nil {
		t.Fatalf("get livre: %v", err)
	}
	if snap2.Data()["contact"] != "Recado do vizinho" || snap2.Data()["phoneKeyRev"] != "" {
		t.Errorf("livre: contact=%v phoneKeyRev=%v", snap2.Data()["contact"], snap2.Data()["phoneKeyRev"])
	}
}

func TestIntegration_Telefone_PatchNormalizaEMesmoNumeroGeraAudit(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, Collection)
	clearCollection(t, client, "audit")
	svc := NewService(client)
	ctx := context.Background()
	editor := Principal{PessoaID: "uid-editor", Nome: "Editora", Roles: atendimentoRoles()}

	p := novoPessoaTel(t, svc, "Carla Patch", strPtr("+14165557391"))
	antes := countAudits(t, client)

	// Mesmo número, outra formatação: campo enviado = mutação + audit (D10).
	det, err := svc.UpdatePessoa(ctx, editor, p.ID, UpdatePessoaPayload{Contact: json.RawMessage(`"(416) 555-7391"`)})
	if err != nil {
		t.Fatalf("UpdatePessoa: %v", err)
	}
	if det.Contact != "+14165557391" {
		t.Errorf("contact = %q, esperava E.164", det.Contact)
	}
	if got := countAudits(t, client) - antes; got != 1 {
		t.Errorf("audits novos = %d, esperava 1 (precedente D4: nunca suprimir por igualdade)", got)
	}

	// Trocar por username zera phoneKey/phoneKeyRev; limpar zera tudo.
	if _, err := svc.UpdatePessoa(ctx, editor, p.ID, UpdatePessoaPayload{Contact: json.RawMessage(`"@carla.patch"`)}); err != nil {
		t.Fatalf("UpdatePessoa username: %v", err)
	}
	snap, _ := client.Collection(Collection).Doc(p.ID).Get(ctx)
	if snap.Data()["phoneKey"] != "" || snap.Data()["phoneKeyRev"] != "" || snap.Data()["usernameKey"] != "carla.patch" {
		t.Errorf("chaves depois de virar username: %v", snap.Data())
	}
	if _, err := svc.UpdatePessoa(ctx, editor, p.ID, UpdatePessoaPayload{Contact: json.RawMessage(`null`)}); err != nil {
		t.Fatalf("UpdatePessoa null: %v", err)
	}
	snap, _ = client.Collection(Collection).Doc(p.ID).Get(ctx)
	if snap.Data()["contact"] != "" || snap.Data()["usernameKey"] != "" || snap.Data()["phoneKeyRev"] != "" {
		t.Errorf("chaves depois de limpar: %v", snap.Data())
	}
}

func TestIntegration_Telefone_PreencherGravaE164EPhoneKeyRev(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, Collection)
	clearCollection(t, client, "audit")
	svc := NewService(client)
	ctx := context.Background()
	ator := Principal{PessoaID: "ator-importacao", Nome: "Importação", Roles: atendimentoRoles()}

	p := novoPessoaTel(t, svc, "Dani Preenche", nil)
	if _, err := svc.PreencherContatoSeVazio(ctx, ator, p.ID, "416 555 7391", "almoco", "exec-1"); err != nil {
		t.Fatalf("PreencherContatoSeVazio: %v", err)
	}
	snap, _ := client.Collection(Collection).Doc(p.ID).Get(ctx)
	if snap.Data()["contact"] != "+14165557391" || snap.Data()["phoneKeyRev"] != "19375556141" {
		t.Errorf("contact=%v phoneKeyRev=%v", snap.Data()["contact"], snap.Data()["phoneKeyRev"])
	}
}

func TestIntegration_Telefone_BuscaPeloFinalDoNumero(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, Collection)
	clearCollection(t, client, "audit")
	svc := NewService(client)
	ctx := context.Background()

	alvo := novoPessoaTel(t, svc, "Eva Final", strPtr("+14165557391"))
	novoPessoaTel(t, svc, "Fabio Outro", strPtr("+14165550000"))
	novoPessoaTel(t, svc, "Gil Livre", strPtr("Recado"))

	acha := func(q string) []*Pessoa {
		t.Helper()
		res, err := svc.SearchOmnibar(ctx, atendimentoRoles(), q)
		if err != nil {
			t.Fatalf("SearchOmnibar(%q): %v", q, err)
		}
		return res
	}

	for _, q := range []string{"7391", "57391", "5557391", "555-7391", "(416) 555-7391"} {
		if res := acha(q); len(res) != 1 || res[0].ID != alvo.ID {
			t.Errorf("busca %q devia achar só %q, veio %v", q, alvo.Name, namesOf(res))
		}
	}
	// < 4 dígitos e "+" incompleto nunca viram busca por final.
	for _, q := range []string{"391", "+1 416", "91"} {
		if res := acha(q); len(res) != 0 {
			t.Errorf("busca %q devia vir vazia, veio %v", q, namesOf(res))
		}
	}
	// final que ninguém tem
	if res := acha("1111"); len(res) != 0 {
		t.Errorf("busca 1111 devia vir vazia, veio %v", namesOf(res))
	}
	// número completo continua por igualdade
	if res := acha("+1 416 555 7391"); len(res) != 1 || res[0].ID != alvo.ID {
		t.Errorf("número completo: %v", namesOf(res))
	}
}

func TestIntegration_Telefone_FinalNaoAchaTombstone(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, Collection)
	clearCollection(t, client, "audit")
	svc := NewService(client)
	ctx := context.Background()

	vivo := novoPessoaTel(t, svc, "Hana Viva", strPtr("+14165557391"))
	morto := novoPessoaTel(t, svc, "Hana Morta", strPtr("+15145557391"))
	if _, err := client.Collection(Collection).Doc(morto.ID).Update(ctx, []firestore.Update{
		{Path: "mergedInto", Value: vivo.ID}, {Path: "mergedAt", Value: time.Now().UTC()},
	}); err != nil {
		t.Fatalf("tombstone: %v", err)
	}
	res, err := svc.SearchOmnibar(ctx, atendimentoRoles(), "7391")
	if err != nil {
		t.Fatalf("SearchOmnibar: %v", err)
	}
	if len(res) != 1 || res[0].ID != vivo.ID {
		t.Fatalf("esperava só a Pessoa viva, veio %v", namesOf(res))
	}
}

func TestIntegration_Omnibar_UsernamePeladoAchaPorNomeEPorUsernameSemDuplicar(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, Collection)
	clearCollection(t, client, "audit")
	svc := NewService(client)
	ctx := context.Background()

	// "Maria Santos": achada pelo prefixo de nome. "Zeca" tem username
	// "maria" (achado pelo ramo de contato). "maria.dupla" e nome "Maria
	// Dupla" tem os dois e não pode aparecer duas vezes.
	nomeSo := novoPessoaTel(t, svc, "Maria Santos", nil)
	userSo := novoPessoaTel(t, svc, "Zeca Usuario", strPtr("@maria"))
	ambos := novoPessoaTel(t, svc, "Maria", strPtr("maria"))

	res, err := svc.SearchOmnibar(ctx, atendimentoRoles(), "Maria")
	if err != nil {
		t.Fatalf("SearchOmnibar: %v", err)
	}
	ids := map[string]int{}
	for _, p := range res {
		ids[p.ID]++
	}
	for _, p := range []*Pessoa{nomeSo, userSo, ambos} {
		if ids[p.ID] != 1 {
			t.Errorf("%q apareceu %d vezes, esperava 1 (resultado %v)", p.Name, ids[p.ID], namesOf(res))
		}
	}
	if len(res) != 3 {
		t.Errorf("esperava 3 resultados, veio %d (%v)", len(res), namesOf(res))
	}
}
