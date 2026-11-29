package migracaocontatos

import (
	"context"
	"strings"
	"testing"
	"time"

	"cloud.google.com/go/firestore"

	"github.com/jassg-to/e-vinha/backend/internal/audit"
	"github.com/jassg-to/e-vinha/backend/internal/importacao"
	"github.com/jassg-to/e-vinha/backend/internal/membros"
	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
	"github.com/jassg-to/e-vinha/backend/internal/testsupport"
)

// Integração (emulador) da migração de contatos — passo 13. Pula sem emulador
// (AD-008); `EVINHA_REQUIRE_EMULATOR=1` troca o pulo por falha.

func novoCliente(t *testing.T) *firestore.Client {
	t.Helper()
	client := testsupport.NewClient(t)
	limpar(t, client)
	return client
}

func limpar(t *testing.T, client *firestore.Client) {
	t.Helper()
	ctx := context.Background()
	for _, col := range []string{pessoas.Collection, membros.Collection, audit.Collection, importacao.CollectionImportacaoControle, "importacoes"} {
		snaps, err := client.Collection(col).Documents(ctx).GetAll()
		if err != nil {
			t.Fatalf("limpar %s: %v", col, err)
		}
		for _, s := range snaps {
			if _, err := s.Ref.Delete(ctx); err != nil {
				t.Fatalf("apagar %s/%s: %v", col, s.Ref.ID, err)
			}
		}
	}
}

var instanteAntigo = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

// semearPessoa grava uma Pessoa CRUA (como o banco de produção está hoje):
// sem phoneKeyRev e com contato como foi digitado.
func semearPessoa(t *testing.T, client *firestore.Client, id, nome, contact, phoneKey, usernameKey, mergedInto string) {
	t.Helper()
	dados := map[string]interface{}{
		"name": nome, "nameFold": pessoas.FoldName(nome), "contact": contact,
		"phoneKey": phoneKey, "usernameKey": usernameKey,
		"nicknames": []string{}, "uids": []string{}, "roles": map[string]string{},
		"createdAt": instanteAntigo, "createdBy": "x", "updatedAt": instanteAntigo,
		"mergedInto": mergedInto,
	}
	if _, err := client.Collection(pessoas.Collection).Doc(id).Set(context.Background(), dados); err != nil {
		t.Fatalf("semear pessoa %s: %v", id, err)
	}
}

func semearMembro(t *testing.T, client *firestore.Client, id, pessoaID, telefone string) {
	t.Helper()
	if _, err := client.Collection(membros.Collection).Doc(id).Set(context.Background(), map[string]interface{}{
		"pessoaId": pessoaID, "endereco": "", "telefone": telefone, "dataRegistro": "2020-01-01",
		"renovacoes": []interface{}{}, "autorizaImagem": false,
		"createdAt": instanteAntigo, "createdBy": "x", "updatedAt": instanteAntigo,
	}); err != nil {
		t.Fatalf("semear membro %s: %v", id, err)
	}
}

func semearCenario(t *testing.T, client *firestore.Client) {
	t.Helper()
	semearPessoa(t, client, "p-formatado", "Ana", "+1 (416) 555-7391", "+14165557391", "", "")
	semearPessoa(t, client, "p-sem-mais", "Bia", "416 555 7392", "+14165557392", "", "")
	semearPessoa(t, client, "p-so-chaves", "Cris", "+14165557393", "+14165557393", "", "") // falta phoneKeyRev
	semearPessoa(t, client, "p-livre", "Dani", "Recado ", "", "", "")
	semearPessoa(t, client, "p-username", "Edu", "@edu.silva", "", "edu.silva", "")
	semearPessoa(t, client, "p-nao-canon", "Fabi", " 555-1234", "", "", "")
	semearPessoa(t, client, "p-vazio", "Gil", "", "", "", "")
	semearPessoa(t, client, "p-tombstone", "Hana", "416 555 7399", "+14165557399", "", "p-formatado")
	semearMembro(t, client, "m-formatado", "p-formatado", "(514) 555-0042")
	semearMembro(t, client, "m-ok", "p-sem-mais", "+15145550043")
	semearMembro(t, client, "m-livre", "p-livre", "ligar de manhã")
}

func lerDoc(t *testing.T, client *firestore.Client, col, id string) map[string]interface{} {
	t.Helper()
	snap, err := client.Collection(col).Doc(id).Get(context.Background())
	if err != nil {
		t.Fatalf("ler %s/%s: %v", col, id, err)
	}
	return snap.Data()
}

func audits(t *testing.T, client *firestore.Client) []map[string]interface{} {
	t.Helper()
	snaps, err := client.Collection(audit.Collection).Documents(context.Background()).GetAll()
	if err != nil {
		t.Fatalf("audit: %v", err)
	}
	var out []map[string]interface{}
	for _, s := range snaps {
		out = append(out, s.Data())
	}
	return out
}

// auditsDaMigracao devolve só os audits desta migração (o ator, quando criado
// pelo bootstrap, gera também um "pessoa criada" — não conta).
func auditsDaMigracao(t *testing.T, client *firestore.Client) []map[string]interface{} {
	t.Helper()
	var out []map[string]interface{}
	for _, d := range audits(t, client) {
		if a, _ := d["action"].(string); strings.Contains(a, "migração de telefones") {
			out = append(out, d)
		}
	}
	return out
}

func contarColecao(t *testing.T, client *firestore.Client, col string) int {
	t.Helper()
	snaps, err := client.Collection(col).Documents(context.Background()).GetAll()
	if err != nil {
		t.Fatalf("contar %s: %v", col, err)
	}
	return len(snaps)
}

func TestIntegration_Simulacao_NaoEscreveNada_NemOAtor(t *testing.T) {
	client := novoCliente(t)
	defer client.Close()
	semearCenario(t, client)
	pessoasAntes := contarColecao(t, client, pessoas.Collection)

	rel, err := Executar(context.Background(), client, Opcoes{Aplicar: false})
	if err != nil {
		t.Fatalf("Executar (simulação): %v", err)
	}
	if rel.Pessoas.ANormalizar != 2 || rel.Pessoas.ChavesACorrigir != 1 || rel.Membros.ANormalizar != 1 || rel.Pessoas.Tombstones != 1 {
		t.Errorf("contagens da simulação inesperadas: %+v / %+v", rel.Pessoas, rel.Membros)
	}
	if !strings.Contains(rel.Ator, "seria criada") {
		t.Errorf("banco sem ator: relatório devia dizer que seria criada, veio %q", rel.Ator)
	}
	// Nada gravado: nem documento, nem audit, nem Pessoa-ator, nem controle.
	if got := contarColecao(t, client, pessoas.Collection); got != pessoasAntes {
		t.Errorf("simulação mudou o nº de Pessoas: %d → %d (criou o ator?)", pessoasAntes, got)
	}
	if n := contarColecao(t, client, audit.Collection); n != 0 {
		t.Errorf("simulação gravou %d audit(s)", n)
	}
	if n := contarColecao(t, client, importacao.CollectionImportacaoControle); n != 0 {
		t.Errorf("simulação gravou importacaoControle (%d docs)", n)
	}
	if got := lerDoc(t, client, pessoas.Collection, "p-sem-mais")["contact"]; got != "416 555 7392" {
		t.Errorf("simulação regravou o contato: %v", got)
	}
}

func TestIntegration_Aplicar_NormalizaComAuditEIdempotencia(t *testing.T) {
	client := novoCliente(t)
	defer client.Close()
	semearCenario(t, client)
	ctx := context.Background()

	rel, err := Executar(ctx, client, Opcoes{Aplicar: true})
	if err != nil {
		t.Fatalf("Executar: %v", err)
	}
	if rel.Pessoas.ANormalizar != 2 || rel.Membros.ANormalizar != 1 || rel.Pessoas.ChavesACorrigir != 1 {
		t.Errorf("contagens aplicadas inesperadas: %+v / %+v", rel.Pessoas, rel.Membros)
	}

	// Valores de negócio e chaves.
	casos := map[string]map[string]string{
		"p-formatado": {"contact": "+14165557391", "phoneKey": "+14165557391", "phoneKeyRev": "19375556141"},
		"p-sem-mais":  {"contact": "+14165557392", "phoneKey": "+14165557392", "phoneKeyRev": "29375556141"},
		"p-so-chaves": {"contact": "+14165557393", "phoneKey": "+14165557393", "phoneKeyRev": "39375556141"},
		"p-livre":     {"contact": "Recado "}, // não-telefone: valor intocado (R1-W6)
		"p-username":  {"contact": "@edu.silva", "usernameKey": "edu.silva"},
		"p-nao-canon": {"contact": " 555-1234"},
		"p-tombstone": {"contact": "416 555 7399"}, // tombstone intocada
	}
	for id, campos := range casos {
		d := lerDoc(t, client, pessoas.Collection, id)
		for campo, want := range campos {
			if d[campo] != want {
				t.Errorf("%s.%s = %v, esperava %q", id, campo, d[campo], want)
			}
		}
	}
	if got := lerDoc(t, client, membros.Collection, "m-formatado")["telefone"]; got != "+15145550042" {
		t.Errorf("membro formatado → %v", got)
	}
	if got := lerDoc(t, client, membros.Collection, "m-livre")["telefone"]; got != "ligar de manhã" {
		t.Errorf("membro livre mudou: %v", got)
	}

	// Reparo só de chaves: sem audit e sem tocar updatedAt.
	if got := lerDoc(t, client, pessoas.Collection, "p-so-chaves")["updatedAt"].(time.Time); !got.Equal(instanteAntigo) {
		t.Errorf("reparo de chaves tocou updatedAt: %v", got)
	}
	// Normalização: updatedAt avança.
	if got := lerDoc(t, client, pessoas.Collection, "p-formatado")["updatedAt"].(time.Time); !got.After(instanteAntigo) {
		t.Errorf("normalização não atualizou updatedAt: %v", got)
	}

	// Audit: 2 pessoas + 1 membro (o renome do ator só audita se havia nome
	// antigo — aqui o ator foi CRIADO já com o nome novo).
	a := auditsDaMigracao(t, client)
	porAlvo := map[string]map[string]interface{}{}
	for _, d := range a {
		porAlvo[d["targetId"].(string)] = d
	}
	for _, id := range []string{"p-formatado", "p-sem-mais", "m-formatado"} {
		d, ok := porAlvo[id]
		if !ok {
			t.Errorf("sem audit para %s (%d audits: %v)", id, len(a), a)
			continue
		}
		if d["actorNome"] != "Migrações de sistema" || d["actorPessoaId"] == "" {
			t.Errorf("audit de %s com ator errado: %v", id, d)
		}
		// o texto é fixo: não carrega o telefone (nem os finais semeados).
		if action, _ := d["action"].(string); strings.Contains(action, "555") || strings.Contains(action, "7391") {
			t.Errorf("audit de %s vaza telefone no texto: %q", id, action)
		}
	}
	for _, id := range []string{"p-so-chaves", "p-livre", "p-username", "p-nao-canon", "p-tombstone", "m-ok", "m-livre"} {
		if _, ok := porAlvo[id]; ok {
			t.Errorf("não devia haver audit para %s", id)
		}
	}
	if len(a) != 3 {
		t.Errorf("esperava 3 audits, veio %d", len(a))
	}

	// Segunda execução: no-op total.
	antes := len(a)
	rel2, err := Executar(ctx, client, Opcoes{Aplicar: true})
	if err != nil {
		t.Fatalf("Executar (2ª): %v", err)
	}
	if rel2.Pessoas.ANormalizar != 0 || rel2.Pessoas.ChavesACorrigir != 0 || rel2.Membros.ANormalizar != 0 {
		t.Errorf("2ª execução devia ser no-op: %+v / %+v", rel2.Pessoas, rel2.Membros)
	}
	if got := len(auditsDaMigracao(t, client)); got != antes {
		t.Errorf("2ª execução criou audit: %d → %d", antes, got)
	}
}

func TestIntegration_Aplicar_AbortaComImportadorEmAndamento(t *testing.T) {
	client := novoCliente(t)
	defer client.Close()
	semearCenario(t, client)
	ctx := context.Background()
	// trava ativa do importador
	if _, err := client.Collection(importacao.CollectionImportacaoControle).Doc("trava").Set(ctx, map[string]interface{}{
		"execucaoId": "exec-1", "fonte": "almoco", "destino": "producao", "iniciadaEm": time.Now().UTC(), "escritaIniciada": true,
	}); err != nil {
		t.Fatalf("semear trava: %v", err)
	}
	pessoasAntes := contarColecao(t, client, pessoas.Collection)

	_, err := Executar(ctx, client, Opcoes{Aplicar: true})
	if err != ErroImportadorEmAndamento {
		t.Fatalf("erro = %v, esperava ErroImportadorEmAndamento", err)
	}
	if got := lerDoc(t, client, pessoas.Collection, "p-sem-mais")["contact"]; got != "416 555 7392" {
		t.Errorf("abortou mas escreveu: %v", got)
	}
	if contarColecao(t, client, pessoas.Collection) != pessoasAntes || contarColecao(t, client, audit.Collection) != 0 {
		t.Error("abortou mas criou Pessoa-ator ou audit")
	}
	// A simulação continua permitida com a trava ativa (só lê).
	if _, err := Executar(ctx, client, Opcoes{Aplicar: false}); err != nil {
		t.Errorf("simulação com trava ativa: %v", err)
	}
}

func TestIntegration_Aplicar_InterrompidaRetomaSemAuditDuplicado(t *testing.T) {
	client := novoCliente(t)
	defer client.Close()
	semearCenario(t, client)

	ctx, cancel := context.WithCancel(context.Background())
	_, err := Executar(ctx, client, Opcoes{Aplicar: true, aposDocumento: func(n int) {
		if n == 3 {
			cancel() // interrompe no meio das Pessoas
		}
	}})
	cancel()
	if err == nil {
		t.Fatal("esperava erro de interrupção")
	}
	parcial := len(auditsDaMigracao(t, client))

	rel, err := Executar(context.Background(), client, Opcoes{Aplicar: true})
	if err != nil {
		t.Fatalf("retomada: %v", err)
	}
	if rel.Pessoas.ANormalizar+rel.Membros.ANormalizar > 3 {
		t.Errorf("retomada reprocessou o que já estava feito: %+v / %+v", rel.Pessoas, rel.Membros)
	}
	// Total de audits = 3 (2 pessoas + 1 membro), sem duplicar o que a 1ª fez.
	if got := len(auditsDaMigracao(t, client)); got != 3 {
		t.Errorf("audits depois da retomada = %d (parcial %d), esperava 3", got, parcial)
	}
	for _, id := range []string{"p-formatado", "p-sem-mais"} {
		if got := lerDoc(t, client, pessoas.Collection, id)["contact"]; !strings.HasPrefix(got.(string), "+1416555739") {
			t.Errorf("%s não normalizada depois da retomada: %v", id, got)
		}
	}
}
