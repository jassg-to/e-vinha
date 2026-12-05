package pessoasmerge_test

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"cloud.google.com/go/firestore"

	"github.com/jassg-to/e-vinha/backend/internal/almoco"
	"github.com/jassg-to/e-vinha/backend/internal/atendimento"
	"github.com/jassg-to/e-vinha/backend/internal/membros"
	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
	"github.com/jassg-to/e-vinha/backend/internal/pessoasmerge"
	"github.com/jassg-to/e-vinha/backend/internal/testsupport"
)

// Integration tests que exercitam a transaction real de mesclagem contra o
// emulador Firestore em localhost:8080. Dão Skip quando inalcançável (AD-008).
// Rodar com FIRESTORE_EMULATOR_HOST setado (AD-011 — via `just test`).
//
// "Verde aqui NÃO valida o Step 1" (R1-N2): o emulator não impõe índice — a
// query de collection group roda sem o fieldOverride. O Step 1 se confere por
// leitura do JSON, não por este teste.

const torontoTZ = "America/Toronto"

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

// clearEventosAndReservas varre a subcoleção reservas de cada evento ANTES de
// apagar o evento — clearCollection(t, client, "eventos") sozinho apaga só o
// doc de topo, e o Firestore preserva a subcoleção órfã. Uma query
// CollectionGroup("reservas") VÊ essas órfãs de runs anteriores (R2-W4) —
// esta é a primeira query de collection group do repo, então nenhum helper
// existente cobre isso.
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

func setup(t *testing.T) (*firestore.Client, *pessoasmerge.Service) {
	client := newTestClient(t)
	clearEventosAndReservas(t, client)
	clearCollection(t, client, atendimento.Collection)
	clearCollection(t, client, membros.Collection)
	clearCollection(t, client, pessoas.Collection)
	clearCollection(t, client, "audit")
	return client, pessoasmerge.NewService(client)
}

func gestaoRoles() map[string]string { return map[string]string{"gestao": "admin"} }
func gestaoSecretarioRoles() map[string]string {
	return map[string]string{"gestao": "admin", "membros": "secretario"}
}
func almocoRoles() map[string]string      { return map[string]string{"almoco": "voluntario"} }
func atendimentoRoles() map[string]string { return map[string]string{"atendimento": "voluntario"} }
func secretarioRoles() map[string]string  { return map[string]string{"membros": "secretario"} }
func strPtr(s string) *string             { return &s }
func intPtr(n int) *int                   { return &n }
func boolPtr(b bool) *bool                { return &b }

// hojeToronto devolve a data de hoje (YYYY-MM-DD) em America/Toronto — janela
// de walk-in de atendimento aceita datas de até 15 dias atrás até hoje.
func hojeToronto(t *testing.T) string {
	t.Helper()
	loc, err := time.LoadLocation(torontoTZ)
	if err != nil {
		t.Fatalf("LoadLocation: %v", err)
	}
	return time.Now().In(loc).Format("2006-01-02")
}

// dataFutura devolve hoje+days em America/Toronto — CreateEvento exige data
// hoje-ou-futura.
func dataFutura(t *testing.T, days int) string {
	t.Helper()
	loc, err := time.LoadLocation(torontoTZ)
	if err != nil {
		t.Fatalf("LoadLocation: %v", err)
	}
	return time.Now().In(loc).AddDate(0, 0, days).Format("2006-01-02")
}

func seedPessoa(t *testing.T, client *firestore.Client, name, contact string) string {
	t.Helper()
	psvc := pessoas.NewService(client)
	var phonePtr *string
	if contact != "" {
		phonePtr = &contact
	}
	p, err := psvc.CreatePessoa(context.Background(), pessoas.Principal{PessoaID: "uid-catalogo", Roles: almocoRoles()},
		pessoas.CreatePessoaPayload{Name: name, Contact: phonePtr})
	if err != nil {
		t.Fatalf("seedPessoa(%s): %v", name, err)
	}
	return p.ID
}

// seedPessoaCompleta cria uma Pessoa com nicknames e, se uids != nil, grava os
// UIDs direto no doc — UIDs nasce [] e não tem write path nesta fatia (P5,
// pessoas/types.go:43), então a única forma de semear é escrevendo no
// documento. Usada pelo teste de resolução de campos, que precisa dos dois
// lados com conjuntos DIFERENTES e SOBREPOSTOS para a união dedupada ser
// observável.
func seedPessoaCompleta(t *testing.T, client *firestore.Client, name, contact string, nicknames, uids []string) string {
	t.Helper()
	ctx := context.Background()
	psvc := pessoas.NewService(client)
	var phonePtr *string
	if contact != "" {
		phonePtr = &contact
	}
	p, err := psvc.CreatePessoa(ctx, pessoas.Principal{PessoaID: "uid-catalogo", Roles: almocoRoles()},
		pessoas.CreatePessoaPayload{Name: name, Contact: phonePtr, Nicknames: nicknames})
	if err != nil {
		t.Fatalf("seedPessoaCompleta(%s): %v", name, err)
	}
	if uids != nil {
		if _, err := client.Collection(pessoas.Collection).Doc(p.ID).Update(ctx, []firestore.Update{
			{Path: "uids", Value: uids},
		}); err != nil {
			t.Fatalf("semear uids de %s: %v", name, err)
		}
	}
	return p.ID
}

// criacao são os metadados de origem de uma Pessoa — os campos que ninguém
// olha depois de um merge e que o rewrite de doc inteiro pode zerar em
// silêncio se o reader local de pessoasmerge divergir do de pessoas.
type criacao struct {
	createdAt time.Time
	createdBy string
}

func (c criacao) igual(outra criacao) bool {
	return c.createdAt.Equal(outra.createdAt) && c.createdBy == outra.createdBy
}

func snapCriacao(t *testing.T, client *firestore.Client, pessoaID string) criacao {
	t.Helper()
	snap, err := client.Collection(pessoas.Collection).Doc(pessoaID).Get(context.Background())
	if err != nil {
		t.Fatalf("snapCriacao(%s): %v", pessoaID, err)
	}
	createdAt, ok := snap.Data()["createdAt"].(time.Time)
	if !ok {
		t.Fatalf("createdAt de %s não é time.Time: %v", pessoaID, snap.Data()["createdAt"])
	}
	createdBy, ok := snap.Data()["createdBy"].(string)
	if !ok || createdBy == "" {
		t.Fatalf("createdBy de %s ausente ou vazio: %v", pessoaID, snap.Data()["createdBy"])
	}
	return criacao{createdAt: createdAt, createdBy: createdBy}
}

// snapStrings lê um campo de array de strings de um snapshot.
func snapStrings(t *testing.T, snap *firestore.DocumentSnapshot, field string) []string {
	t.Helper()
	raw, _ := snap.Data()[field].([]interface{})
	out := make([]string, 0, len(raw))
	for _, v := range raw {
		s, ok := v.(string)
		if !ok {
			t.Fatalf("campo %s tem elemento não-string: %T", field, v)
		}
		out = append(out, s)
	}
	return out
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func seedEvento(t *testing.T, client *firestore.Client, date string) string {
	t.Helper()
	svc := almoco.NewService(client)
	ev, err := svc.CreateEvento(context.Background(), pessoas.Principal{PessoaID: "uid-almoco", Roles: almocoRoles()}, almoco.CreateEventoPayload{
		Date:                 date,
		PrecoAdulto:          intPtr(2500),
		PrecoInfantil:        intPtr(1000),
		PrecoPote:            intPtr(1500),
		PrecoTakeoutCompleto: intPtr(2300),
		MeatCapacity:         intPtr(90),
		VeganCapacity:        intPtr(10),
	})
	if err != nil {
		t.Fatalf("seedEvento: %v", err)
	}
	return ev.ID
}

func seedReserva(t *testing.T, client *firestore.Client, eventoID, name, pessoaID string) string {
	t.Helper()
	svc := almoco.NewService(client)
	// PessoaID: json.RawMessage porque ReservaPayload usa o tipo de três estados (AD-003) —
	// este teste semeia uma reserva no pacote pessoasmerge, do lado de fora de almoco_test,
	// então não tem acesso ao helper rawID() daquele pacote.
	rsv, err := svc.CreateReserva(context.Background(), pessoas.Principal{PessoaID: "uid-almoco", Roles: almocoRoles()}, eventoID, almoco.ReservaPayload{
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		PessoaID: json.RawMessage(`"` + pessoaID + `"`),
	})
	if err != nil {
		t.Fatalf("seedReserva(%s): %v", name, err)
	}
	return rsv.ID
}

func seedAgendamento(t *testing.T, client *firestore.Client, name, pessoaID string) string {
	t.Helper()
	svc := atendimento.NewService(client)
	ag, err := svc.CreateAgendamento(context.Background(), pessoas.Principal{PessoaID: "uid-atendimento", Roles: atendimentoRoles()},
		atendimento.CreateAgendamentoPayload{
			Date:     hojeToronto(t),
			Walkin:   true,
			PessoaID: pessoaID,
		})
	if err != nil {
		t.Fatalf("seedAgendamento(%s): %v", name, err)
	}
	return ag.ID
}

func seedMembro(t *testing.T, client *firestore.Client, pessoaID, dataRegistro string) string {
	t.Helper()
	svc := membros.NewService(client)
	m, err := svc.CreateMembro(context.Background(), pessoas.Principal{PessoaID: "uid-membros", Roles: secretarioRoles()},
		membros.CreateMembroPayload{PessoaID: pessoaID, DataRegistro: strPtr(dataRegistro)})
	if err != nil {
		t.Fatalf("seedMembro: %v", err)
	}
	return m.ID
}

// seedMembroCompleto cria um Membro com endereco e autorizaImagem
// EXPLÍCITOS. O seedMembro acima deixa os dois no zero value, o que torna a
// escolha de origem invisível quando os dois lados são semeados por ele
// (eval 2026-08-01, Finding 1): comparar "" com "" não afirma nada.
func seedMembroCompleto(t *testing.T, client *firestore.Client, pessoaID, dataRegistro, endereco string, autorizaImagem bool) string {
	t.Helper()
	svc := membros.NewService(client)
	m, err := svc.CreateMembro(context.Background(), pessoas.Principal{PessoaID: "uid-membros", Roles: secretarioRoles()},
		membros.CreateMembroPayload{
			PessoaID:       pessoaID,
			DataRegistro:   strPtr(dataRegistro),
			Endereco:       strPtr(endereco),
			AutorizaImagem: boolPtr(autorizaImagem),
		})
	if err != nil {
		t.Fatalf("seedMembroCompleto: %v", err)
	}
	return m.ID
}

// TestIntegration_Merge_SemMembro_ReapontaReservasEmDoisEventosEAgendamento
// cobre o caminho básico (Step 19): duas Reservas em EVENTOS DIFERENTES
// (prova que a collection group query atravessa eventos) + um Agendamento,
// todos vinculados à duplicate; nenhum Membro em nenhum dos lados. Verifica
// re-apontamento + tombstone.
func TestIntegration_Merge_SemMembro_ReapontaReservasEmDoisEventosEAgendamento(t *testing.T) {
	client, svc := setup(t)
	defer client.Close()
	ctx := context.Background()

	targetID := seedPessoa(t, client, "Maria Alvo", "+14165550001")
	duplicateID := seedPessoa(t, client, "Maria Duplicada", "+14165550002")

	ev1 := seedEvento(t, client, dataFutura(t, 10))
	ev2 := seedEvento(t, client, dataFutura(t, 40))
	rsv1 := seedReserva(t, client, ev1, "Maria R1", duplicateID)
	rsv2 := seedReserva(t, client, ev2, "Maria R2", duplicateID)
	ag := seedAgendamento(t, client, "Maria AG", duplicateID)

	result, err := svc.Merge(ctx, pessoas.Principal{PessoaID: "uid-gestao", Roles: gestaoRoles()}, pessoasmerge.MergePessoasPayload{
		TargetID: targetID, DuplicateID: duplicateID,
		Name: pessoasmerge.OrigemTarget, Contact: pessoasmerge.OrigemTarget,
	})
	if err != nil {
		t.Fatalf("Merge: %v", err)
	}

	if result.ResolvedTargetID != targetID || result.ResolvedDuplicateID != duplicateID {
		t.Errorf("resolved IDs = (%s, %s), esperava (%s, %s)",
			result.ResolvedTargetID, result.ResolvedDuplicateID, targetID, duplicateID)
	}
	if result.Reapontadas.Reservas != 2 {
		t.Errorf("Reapontadas.Reservas = %d, esperava 2 (dois eventos)", result.Reapontadas.Reservas)
	}
	if result.Reapontadas.Agendamentos != 1 {
		t.Errorf("Reapontadas.Agendamentos = %d, esperava 1", result.Reapontadas.Agendamentos)
	}
	if result.ConsolidouMembro {
		t.Errorf("esperava ConsolidouMembro=false (nenhum lado tem Membro)")
	}
	// Passo 22 (auditoria R3, catalogo-pessoas-consistencia) + Passo 19
	// (af-passes-prescricoes, 2026-08-20): zero-value continua correto p/ 9
	// campos — cenário só semeia reservas/agendamento, nenhum voluntário,
	// mesclagem anterior, prescrição ou passe.
	if result.Residuo != (pessoasmerge.Referencias{}) {
		t.Errorf("Residuo = %+v, esperava zero-value", result.Residuo)
	}

	rsv1Snap, err := client.Collection(almoco.EventosCollection).Doc(ev1).Collection(almoco.ReservasSubcollection).Doc(rsv1).Get(ctx)
	if err != nil {
		t.Fatalf("get reserva 1: %v", err)
	}
	if rsv1Snap.Data()["pessoaId"] != targetID {
		t.Errorf("reserva 1 pessoaId = %v, esperava %s", rsv1Snap.Data()["pessoaId"], targetID)
	}
	rsv2Snap, err := client.Collection(almoco.EventosCollection).Doc(ev2).Collection(almoco.ReservasSubcollection).Doc(rsv2).Get(ctx)
	if err != nil {
		t.Fatalf("get reserva 2: %v", err)
	}
	if rsv2Snap.Data()["pessoaId"] != targetID {
		t.Errorf("reserva 2 pessoaId = %v, esperava %s", rsv2Snap.Data()["pessoaId"], targetID)
	}

	agSnap, err := client.Collection(atendimento.Collection).Doc(ag).Get(ctx)
	if err != nil {
		t.Fatalf("get agendamento: %v", err)
	}
	if agSnap.Data()["pessoaId"] != targetID {
		t.Errorf("agendamento pessoaId = %v, esperava %s", agSnap.Data()["pessoaId"], targetID)
	}

	duplicateSnap, err := client.Collection(pessoas.Collection).Doc(duplicateID).Get(ctx)
	if err != nil {
		t.Fatalf("get duplicate: %v", err)
	}
	if duplicateSnap.Data()["mergedInto"] != targetID {
		t.Errorf("duplicate.mergedInto = %v, esperava %s", duplicateSnap.Data()["mergedInto"], targetID)
	}
	if _, ok := duplicateSnap.Data()["mergedAt"].(time.Time); !ok {
		t.Errorf("duplicate.mergedAt não foi gravado como time.Time: %v", duplicateSnap.Data()["mergedAt"])
	}

	targetSnap, err := client.Collection(pessoas.Collection).Doc(targetID).Get(ctx)
	if err != nil {
		t.Fatalf("get target: %v", err)
	}
	if targetSnap.Data()["mergedInto"] != "" && targetSnap.Data()["mergedInto"] != nil {
		t.Errorf("target.mergedInto deveria ficar vazio, veio %v", targetSnap.Data()["mergedInto"])
	}
}

// TestIntegration_Merge_SeletorDuplicate_AplicaEscolhaERecalculaChavesDeBusca
// é o teste que faltava (eval 2026-08-01, Finding 1): TODOS os merges da suíte
// usavam OrigemTarget nos dois campos, então um Merge que ignorasse o seletor
// por completo passava despercebido — e nenhuma asserção olhava a Pessoa
// sobrevivente além de mergedInto.
//
// Cobre de uma vez, com seletor = duplicate nos dois campos:
//   - Name/Contact do resultado vêm do lado ESCOLHIDO (D2/Analyst §Behaviour a);
//   - NameFold/PhoneKey são RECALCULADOS a partir do valor escolhido
//     (Analyst §Rules) — o mais caro se quebrar: nameFold stale faz a Pessoa
//     sobrevivente sumir da busca por nome, justo o que a feature conserta;
//   - Nicknames/UIDs são a união DEDUPADA dos dois conjuntos (Analyst
//     §Behaviour b), com sobreposição em ambos para a dedup ser observável;
//   - createdAt/createdBy dos DOIS docs sobrevivem intactos (eval 2026-08-01,
//     Finding 3 da 2ª rodada). O Merge reescreve as duas Pessoas INTEIRAS com
//     tx.Set(PessoaData(...)) a partir do reader local de pessoasmerge, que é
//     cópia do de pessoas: campo que o reader local deixar de ler é campo que
//     a mesclagem zera em silêncio nos dois registros. Esta é a rede — vale
//     para os campos de hoje e para o próximo que entrar em pessoas.Pessoa.
//
// As asserções de busca são funcionais (busca de verdade), não só de campo: é
// o que prova que as chaves recalculadas servem para o que existem.
func TestIntegration_Merge_SeletorDuplicate_AplicaEscolhaERecalculaChavesDeBusca(t *testing.T) {
	client, svc := setup(t)
	defer client.Close()
	ctx := context.Background()

	const targetName = "Ana Alvo"
	const targetPhone = "+14165557001"
	// Acento de propósito: o fold precisa ser observavelmente diferente do
	// nome cru, senão um NameFold stale passaria por coincidência.
	const duplicateName = "Ana Duplicada Réu"
	const duplicatePhone = "+14165557002"

	targetID := seedPessoaCompleta(t, client, targetName, targetPhone,
		[]string{"Aninha", "Comum"}, []string{"uid-a"})
	duplicateID := seedPessoaCompleta(t, client, duplicateName, duplicatePhone,
		[]string{"Nica", "Comum"}, []string{"uid-b", "uid-a"})

	// Metadados de criação ANTES da mesclagem, para comparar depois: os dois
	// docs são reescritos inteiros, então nada aqui pode mudar.
	antesTarget := snapCriacao(t, client, targetID)
	antesDuplicate := snapCriacao(t, client, duplicateID)

	result, err := svc.Merge(ctx, pessoas.Principal{PessoaID: "uid-gestao", Roles: gestaoRoles()}, pessoasmerge.MergePessoasPayload{
		TargetID: targetID, DuplicateID: duplicateID,
		Name: pessoasmerge.OrigemDuplicate, Contact: pessoasmerge.OrigemDuplicate,
	})
	if err != nil {
		t.Fatalf("Merge: %v", err)
	}
	if result.Target.Name != duplicateName {
		t.Errorf("MergeResult.Target.Name = %q, esperava %q (seletor = duplicate)", result.Target.Name, duplicateName)
	}

	targetSnap, err := client.Collection(pessoas.Collection).Doc(targetID).Get(ctx)
	if err != nil {
		t.Fatalf("get target: %v", err)
	}
	data := targetSnap.Data()

	// --- valores escolhidos ---
	if data["name"] != duplicateName {
		t.Errorf("name persistido = %v, esperava %q (o do duplicate)", data["name"], duplicateName)
	}
	if data["contact"] != duplicatePhone {
		t.Errorf("contact persistido = %v, esperava %q (o do duplicate)", data["contact"], duplicatePhone)
	}

	// --- chaves de busca recalculadas a partir do valor escolhido ---
	wantFold := pessoas.FoldName(duplicateName)
	if data["nameFold"] != wantFold {
		t.Errorf("nameFold = %v, esperava %q (recalculado do nome escolhido)", data["nameFold"], wantFold)
	}
	if data["nameFold"] == pessoas.FoldName(targetName) {
		t.Errorf("nameFold continuou o do nome antigo (%q) — não foi recalculado", pessoas.FoldName(targetName))
	}
	wantKey, ok := pessoas.CanonPhone(duplicatePhone)
	if !ok {
		t.Fatalf("fixture inválida: %q deveria ser canonizável", duplicatePhone)
	}
	if data["phoneKey"] != wantKey {
		t.Errorf("phoneKey = %v, esperava %q (recalculado do telefone escolhido)", data["phoneKey"], wantKey)
	}

	// --- união dedupada ---
	gotNicknames := snapStrings(t, targetSnap, "nicknames")
	wantNicknames := []string{"Aninha", "Comum", "Nica"} // target primeiro, "Comum" uma vez só
	if !equalStrings(gotNicknames, wantNicknames) {
		t.Errorf("nicknames = %v, esperava %v (união dedupada)", gotNicknames, wantNicknames)
	}
	gotUIDs := snapStrings(t, targetSnap, "uids")
	wantUIDs := []string{"uid-a", "uid-b"} // "uid-a" sobreposto, uma vez só
	if !equalStrings(gotUIDs, wantUIDs) {
		t.Errorf("uids = %v, esperava %v (união dedupada)", gotUIDs, wantUIDs)
	}

	// --- metadados de criação sobrevivem ao rewrite dos dois docs ---
	depoisTarget := snapCriacao(t, client, targetID)
	if !depoisTarget.igual(antesTarget) {
		t.Errorf("createdAt/createdBy do target mudaram na mesclagem: antes %v, depois %v — o rewrite do doc perdeu campo",
			antesTarget, depoisTarget)
	}
	depoisDuplicate := snapCriacao(t, client, duplicateID)
	if !depoisDuplicate.igual(antesDuplicate) {
		t.Errorf("createdAt/createdBy da duplicata mudaram na mesclagem: antes %v, depois %v — o tombstone perdeu campo",
			antesDuplicate, depoisDuplicate)
	}

	// --- prova funcional: as chaves recalculadas servem para buscar ---
	psvc := pessoas.NewService(client)
	byNome, err := psvc.SearchOmnibar(ctx, almocoRoles(), "Ana Duplicada")
	if err != nil {
		t.Fatalf("BuscaPorNome: %v", err)
	}
	if len(byNome) != 1 || byNome[0].ID != targetID {
		t.Errorf("busca pelo nome escolhido devolveu %d resultado(s), esperava só o target %s — nameFold não acompanhou o nome",
			len(byNome), targetID)
	}
	byTelefone, err := psvc.SearchOmnibar(ctx, almocoRoles(), duplicatePhone)
	if err != nil {
		t.Fatalf("BuscaPorContato: %v", err)
	}
	if len(byTelefone) != 1 || byTelefone[0].ID != targetID {
		t.Errorf("busca pelo telefone escolhido devolveu %d resultado(s), esperava só o target %s — phoneKey não acompanhou o telefone",
			len(byTelefone), targetID)
	}
}

// auditsByEntityType filtra a coleção audit por entityType, em memória (a
// coleção é pequena nestes testes; evita índice composto).
func auditsByEntityType(t *testing.T, client *firestore.Client, entityType string) []map[string]interface{} {
	t.Helper()
	snaps, err := client.Collection("audit").Documents(context.Background()).GetAll()
	if err != nil {
		t.Fatalf("listar audit: %v", err)
	}
	var out []map[string]interface{}
	for _, s := range snaps {
		if s.Data()["entityType"] == entityType {
			out = append(out, s.Data())
		}
	}
	return out
}

// TestIntegration_Merge_ConsolidaMembro_DataMaisAntigaRenovacoesUnidasAudit
// cobre a consolidação (Step 20): target e duplicate têm Membro; o resultado
// preserva BR-MBR-001 (um só sobrevive — o do target), fica com o
// dataRegistro mais antigo, a união dedupada das renovações, e os campos
// escolhidos pelo operador; o Membro absorvido é removido e um segundo audit
// entityType=membro é gravado.
func TestIntegration_Merge_ConsolidaMembro_DataMaisAntigaRenovacoesUnidasAudit(t *testing.T) {
	client, svc := setup(t)
	defer client.Close()
	ctx := context.Background()

	targetID := seedPessoa(t, client, "Carlos Alvo", "")
	duplicateID := seedPessoa(t, client, "Carlos Duplicado", "")

	membroTargetID := seedMembro(t, client, targetID, "2022-01-01")
	membroDuplicateID := seedMembro(t, client, duplicateID, "2020-01-01")

	msvc := membros.NewService(client)
	if _, err := msvc.RegistrarRenovacao(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: secretarioRoles()}, membroTargetID, membros.RenovacaoPayload{Ano: 2024}); err != nil {
		t.Fatalf("renovação target: %v", err)
	}
	if _, err := msvc.RegistrarRenovacao(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: secretarioRoles()}, membroDuplicateID, membros.RenovacaoPayload{Ano: 2023}); err != nil {
		t.Fatalf("renovação duplicate: %v", err)
	}
	clearCollection(t, client, "audit") // isola: só interessa o audit produzido PELO merge

	result, err := svc.Merge(ctx, pessoas.Principal{PessoaID: "uid-gestao-sec", Roles: gestaoSecretarioRoles()}, pessoasmerge.MergePessoasPayload{
		TargetID: targetID, DuplicateID: duplicateID,
		Name: pessoasmerge.OrigemTarget, Contact: pessoasmerge.OrigemTarget,
		Endereco: pessoasmerge.OrigemDuplicate, TelefoneMembro: pessoasmerge.OrigemDuplicate, AutorizaImagem: pessoasmerge.OrigemTarget,
	})
	if err != nil {
		t.Fatalf("Merge: %v", err)
	}
	if !result.ConsolidouMembro {
		t.Fatalf("esperava ConsolidouMembro=true")
	}

	consolidadoSnap, err := client.Collection(membros.Collection).Doc(membroTargetID).Get(ctx)
	if err != nil {
		t.Fatalf("get membro consolidado: %v", err)
	}
	if consolidadoSnap.Data()["dataRegistro"] != "2020-01-01" {
		t.Errorf("dataRegistro consolidado = %v, esperava 2020-01-01 (mais antiga)", consolidadoSnap.Data()["dataRegistro"])
	}
	renovacoes, _ := consolidadoSnap.Data()["renovacoes"].([]interface{})
	if len(renovacoes) != 2 {
		t.Fatalf("esperava 2 renovações unidas, veio %d: %v", len(renovacoes), renovacoes)
	}

	// Membro absorvido (duplicate) deixou de existir.
	_, err = client.Collection(membros.Collection).Doc(membroDuplicateID).Get(ctx)
	if err == nil {
		t.Fatalf("esperava Membro duplicate removido, doc ainda existe")
	}

	membroAudits := auditsByEntityType(t, client, "membro")
	if len(membroAudits) != 1 {
		t.Fatalf("esperava 1 audit entityType=membro, veio %d", len(membroAudits))
	}
	if membroAudits[0]["targetId"] != membroTargetID {
		t.Errorf("audit membro targetId = %v, esperava %s (o consolidado)", membroAudits[0]["targetId"], membroTargetID)
	}

	pessoaAudits := auditsByEntityType(t, client, "pessoa")
	if len(pessoaAudits) != 1 {
		t.Errorf("esperava 1 audit entityType=pessoa, veio %d", len(pessoaAudits))
	}
}

// TestIntegration_Merge_ConsolidaMembro_TelefoneSegueOSeletor é o mesmo
// padrão de TestIntegration_Merge_Consolida_EnderecoEAutorizaImagemSeguemOSeletor,
// para o campo NOVO (D4): a consolidação escolhe o telefone de filiação pelo
// seletor TelefoneMembro, independente do seletor de endereco — os dois são
// campos distintos, com seletores distintos, e um bug de "copiar o valor do
// outro seletor" não pode passar despercebido. Telefones DISTINTOS nos dois
// lados (L-006): comparar valores iguais não afirma nada.
func TestIntegration_Merge_ConsolidaMembro_TelefoneSegueOSeletor(t *testing.T) {
	const telefoneTarget = "+15145552001"
	const telefoneDuplicate = "+15145552002"

	casos := []struct {
		nome          string
		origem        pessoasmerge.Origem
		wantTelefone  string
		enderecoDummy pessoasmerge.Origem // sempre OrigemTarget — prova que os dois seletores são independentes
	}{
		{"escolhe duplicate", pessoasmerge.OrigemDuplicate, telefoneDuplicate, pessoasmerge.OrigemTarget},
		{"escolhe target", pessoasmerge.OrigemTarget, telefoneTarget, pessoasmerge.OrigemTarget},
	}

	for _, caso := range casos {
		t.Run(caso.nome, func(t *testing.T) {
			client, svc := setup(t)
			defer client.Close()
			ctx := context.Background()

			targetID := seedPessoa(t, client, "Tel Sel Alvo", "")
			duplicateID := seedPessoa(t, client, "Tel Sel Duplicado", "")
			msvc := membros.NewService(client)
			secretarioPr := pessoas.Principal{PessoaID: "uid-membros", Roles: secretarioRoles()}
			membroTargetID, err := msvc.CreateMembro(ctx, secretarioPr,
				membros.CreateMembroPayload{PessoaID: targetID, DataRegistro: strPtr("2022-01-01"), Telefone: strPtr(telefoneTarget)})
			if err != nil {
				t.Fatalf("CreateMembro target: %v", err)
			}
			if _, err := msvc.CreateMembro(ctx, secretarioPr,
				membros.CreateMembroPayload{PessoaID: duplicateID, DataRegistro: strPtr("2020-01-01"), Telefone: strPtr(telefoneDuplicate)}); err != nil {
				t.Fatalf("CreateMembro duplicate: %v", err)
			}

			if _, err := svc.Merge(ctx, pessoas.Principal{PessoaID: "uid-gestao-sec", Roles: gestaoSecretarioRoles()}, pessoasmerge.MergePessoasPayload{
				TargetID: targetID, DuplicateID: duplicateID,
				Name: pessoasmerge.OrigemTarget, Contact: pessoasmerge.OrigemTarget,
				Endereco: caso.enderecoDummy, TelefoneMembro: caso.origem, AutorizaImagem: pessoasmerge.OrigemTarget,
			}); err != nil {
				t.Fatalf("Merge: %v", err)
			}

			consolidadoSnap, err := client.Collection(membros.Collection).Doc(membroTargetID.ID).Get(ctx)
			if err != nil {
				t.Fatalf("get membro consolidado: %v", err)
			}
			if consolidadoSnap.Data()["telefone"] != caso.wantTelefone {
				t.Errorf("telefone consolidado = %v, esperava %q (seletor TelefoneMembro = %s)",
					consolidadoSnap.Data()["telefone"], caso.wantTelefone, caso.origem)
			}
		})
	}
}

// TestIntegration_Merge_EscolheContatoUsernameDoLadoDuplicate cobre o furo
// que o harden achou (R1-B1): antes de existir a função única de chaves, o merge
// recalculava só phoneKey inline com CanonPhone, então escolher o contato do
// lado `duplicate` quando ele é um USERNAME (não um telefone) deixava o
// target com usernameKey desatualizada/vazia — a pessoa mesclada ficava
// inencontrável pela busca de contato. Prova end-to-end: escolhe o contato
// do duplicate (um username), confirma a chave persistida E a busca real.
func TestIntegration_Merge_EscolheContatoUsernameDoLadoDuplicate(t *testing.T) {
	client, svc := setup(t)
	defer client.Close()
	ctx := context.Background()

	targetID := seedPessoa(t, client, "User Alvo", "+15145553001") // contato é telefone
	duplicateID := seedPessoa(t, client, "User Duplicado", "@maria.username")

	result, err := svc.Merge(ctx, pessoas.Principal{PessoaID: "uid-gestao", Roles: gestaoRoles()}, pessoasmerge.MergePessoasPayload{
		TargetID: targetID, DuplicateID: duplicateID,
		Name: pessoasmerge.OrigemTarget, Contact: pessoasmerge.OrigemDuplicate,
		Endereco: pessoasmerge.OrigemTarget, TelefoneMembro: pessoasmerge.OrigemTarget, AutorizaImagem: pessoasmerge.OrigemTarget,
	})
	if err != nil {
		t.Fatalf("Merge: %v", err)
	}
	if result.Target.Contact != "@maria.username" {
		t.Fatalf("Target.Contact = %q, esperava '@maria.username' (escolhido do duplicate)", result.Target.Contact)
	}

	snap, err := client.Collection(pessoas.Collection).Doc(targetID).Get(ctx)
	if err != nil {
		t.Fatalf("get target: %v", err)
	}
	if snap.Data()["phoneKey"] != "" {
		t.Errorf("phoneKey persistido = %v, esperava vazio (contato virou username, telefone antigo não pode sobrar)", snap.Data()["phoneKey"])
	}
	if snap.Data()["usernameKey"] != "maria.username" {
		t.Fatalf("usernameKey persistido = %v, esperava 'maria.username' — a mesclagem apagou/não gravou a chave do username escolhido", snap.Data()["usernameKey"])
	}

	// Prova funcional: a Pessoa mesclada precisa continuar achável por
	// username — é exatamente o que quebraria sem a função única de chaves aqui.
	psvc := pessoas.NewService(client)
	achados, err := psvc.SearchOmnibar(ctx, almocoRoles(), "@maria.username")
	if err != nil {
		t.Fatalf("BuscaPorContato: %v", err)
	}
	if len(achados) != 1 || achados[0].ID != targetID {
		t.Fatalf("BuscaPorContato('@maria.username') deveria achar o target %s, veio %d resultado(s)", targetID, len(achados))
	}
}

// TestIntegration_Merge_Consolida_EnderecoEAutorizaImagemSeguemOSeletor cobre
// o lado do D2 que faltava (eval 2026-08-01, Finding 1): a consolidação
// escolhe endereco e autorizaImagem pelo seletor de origem, e o teste de
// consolidação existente semeava os dois Membros com os campos vazios — o
// seletor era exercitado mas não observável.
//
// Roda as DUAS direções: um mutante que travasse no target e um que travasse
// no duplicate são ambos pegos.
func TestIntegration_Merge_Consolida_EnderecoEAutorizaImagemSeguemOSeletor(t *testing.T) {
	const enderecoTarget = "Rua do Alvo, 1"
	const enderecoDuplicate = "Rua da Duplicata, 2"

	casos := []struct {
		nome               string
		origem             pessoasmerge.Origem
		wantEndereco       string
		wantAutorizaImagem bool
	}{
		// autorizaImagem é semeado false no target e true no duplicate, então
		// cada direção espera um valor diferente — um bool travado em
		// qualquer um dos lados cai numa das duas.
		{"escolhe duplicate", pessoasmerge.OrigemDuplicate, enderecoDuplicate, true},
		{"escolhe target", pessoasmerge.OrigemTarget, enderecoTarget, false},
	}

	for _, caso := range casos {
		t.Run(caso.nome, func(t *testing.T) {
			client, svc := setup(t)
			defer client.Close()
			ctx := context.Background()

			targetID := seedPessoa(t, client, "Sel Alvo", "")
			duplicateID := seedPessoa(t, client, "Sel Duplicado", "")
			membroTargetID := seedMembroCompleto(t, client, targetID, "2022-01-01", enderecoTarget, false)
			seedMembroCompleto(t, client, duplicateID, "2020-01-01", enderecoDuplicate, true)

			if _, err := svc.Merge(ctx, pessoas.Principal{PessoaID: "uid-gestao-sec", Roles: gestaoSecretarioRoles()}, pessoasmerge.MergePessoasPayload{
				TargetID: targetID, DuplicateID: duplicateID,
				Name: pessoasmerge.OrigemTarget, Contact: pessoasmerge.OrigemTarget,
				Endereco: caso.origem, TelefoneMembro: caso.origem, AutorizaImagem: caso.origem,
			}); err != nil {
				t.Fatalf("Merge: %v", err)
			}

			consolidadoSnap, err := client.Collection(membros.Collection).Doc(membroTargetID).Get(ctx)
			if err != nil {
				t.Fatalf("get membro consolidado: %v", err)
			}
			if consolidadoSnap.Data()["endereco"] != caso.wantEndereco {
				t.Errorf("endereco consolidado = %v, esperava %q (seletor = %s)",
					consolidadoSnap.Data()["endereco"], caso.wantEndereco, caso.origem)
			}
			if consolidadoSnap.Data()["autorizaImagem"] != caso.wantAutorizaImagem {
				t.Errorf("autorizaImagem consolidado = %v, esperava %v (seletor = %s)",
					consolidadoSnap.Data()["autorizaImagem"], caso.wantAutorizaImagem, caso.origem)
			}
		})
	}
}

// TestIntegration_Merge_ConsolidaSemSecretario_403SemNenhumaEscrita prova que
// um ator só-gestao é bloqueado quando a mesclagem consolidaria dois Membros
// (D15), e que o bloqueio não deixa NENHUM rastro: as duas Pessoas e os dois
// Membros continuam exatamente como estavam.
func TestIntegration_Merge_ConsolidaSemSecretario_403SemNenhumaEscrita(t *testing.T) {
	client, svc := setup(t)
	defer client.Close()
	ctx := context.Background()

	targetID := seedPessoa(t, client, "Bloq Alvo", "")
	duplicateID := seedPessoa(t, client, "Bloq Duplicado", "")
	membroTargetID := seedMembro(t, client, targetID, "2022-01-01")
	membroDuplicateID := seedMembro(t, client, duplicateID, "2020-01-01")
	clearCollection(t, client, "audit") // isola: só interessa o efeito (nenhum) do 403

	_, err := svc.Merge(ctx, pessoas.Principal{PessoaID: "uid-so-gestao", Roles: gestaoRoles()}, pessoasmerge.MergePessoasPayload{
		TargetID: targetID, DuplicateID: duplicateID,
		Name: pessoasmerge.OrigemTarget, Contact: pessoasmerge.OrigemTarget,
		Endereco: pessoasmerge.OrigemTarget, AutorizaImagem: pessoasmerge.OrigemTarget,
	})
	if err == nil {
		t.Fatalf("esperava erro 403, veio nil")
	}
	he, ok := err.(*pessoasmerge.HTTPError)
	if !ok || he.Code != 403 {
		t.Fatalf("esperava *HTTPError 403, veio %T: %v", err, err)
	}

	targetSnap, _ := client.Collection(pessoas.Collection).Doc(targetID).Get(ctx)
	if targetSnap.Data()["mergedInto"] != "" && targetSnap.Data()["mergedInto"] != nil {
		t.Errorf("target não deveria ter sido tocado")
	}
	duplicateSnap, _ := client.Collection(pessoas.Collection).Doc(duplicateID).Get(ctx)
	if duplicateSnap.Data()["mergedInto"] != "" && duplicateSnap.Data()["mergedInto"] != nil {
		t.Errorf("duplicate NÃO deveria ter virado tombstone — a mesclagem foi bloqueada")
	}
	if _, err := client.Collection(membros.Collection).Doc(membroTargetID).Get(ctx); err != nil {
		t.Errorf("Membro do target deveria continuar intacto: %v", err)
	}
	if _, err := client.Collection(membros.Collection).Doc(membroDuplicateID).Get(ctx); err != nil {
		t.Errorf("Membro do duplicate deveria continuar intacto (não absorvido): %v", err)
	}
	audits, err := client.Collection("audit").Documents(ctx).GetAll()
	if err != nil {
		t.Fatalf("listar audit: %v", err)
	}
	if len(audits) != 0 {
		t.Errorf("esperava 0 audit após o 403, veio %d", len(audits))
	}
}

// TestIntegration_Merge_SoDuplicateTemMembro_ReapontaSemExigirSecretario
// cobre o caso de re-apontamento simples (Step 20/R1-W2): só a duplicate tem
// Membro — o vínculo é re-apontado para o target sem consolidar e SEM exigir
// secretario, e mesmo assim gera audit entityType=membro (a mutação aconteceu).
func TestIntegration_Merge_SoDuplicateTemMembro_ReapontaSemExigirSecretario(t *testing.T) {
	client, svc := setup(t)
	defer client.Close()
	ctx := context.Background()

	targetID := seedPessoa(t, client, "Sem Membro Alvo", "")
	duplicateID := seedPessoa(t, client, "Com Membro Duplicado", "")
	membroDuplicateID := seedMembro(t, client, duplicateID, "2021-01-01")
	clearCollection(t, client, "audit") // isola: só interessa o audit produzido PELO merge

	result, err := svc.Merge(ctx, pessoas.Principal{PessoaID: "uid-so-gestao", Roles: gestaoRoles()}, pessoasmerge.MergePessoasPayload{
		TargetID: targetID, DuplicateID: duplicateID,
		Name: pessoasmerge.OrigemTarget, Contact: pessoasmerge.OrigemTarget,
	})
	if err != nil {
		t.Fatalf("Merge (só-gestao, sem consolidar): %v", err)
	}
	if result.ConsolidouMembro {
		t.Errorf("esperava ConsolidouMembro=false (só um lado tem Membro)")
	}

	membroSnap, err := client.Collection(membros.Collection).Doc(membroDuplicateID).Get(ctx)
	if err != nil {
		t.Fatalf("get membro re-apontado: %v", err)
	}
	if membroSnap.Data()["pessoaId"] != targetID {
		t.Errorf("membro.pessoaId = %v, esperava %s (re-apontado)", membroSnap.Data()["pessoaId"], targetID)
	}

	membroAudits := auditsByEntityType(t, client, "membro")
	if len(membroAudits) != 1 {
		t.Fatalf("esperava 1 audit entityType=membro mesmo sem consolidar, veio %d", len(membroAudits))
	}
}

// TestIntegration_Merge_IDTombstonedResolveAoCanonico cobre a resolução de
// tombstone (Step 21/D11): X e Y já foram mesclados (Y virou tombstone
// apontando para X). Uma terceira Pessoa Z é mesclada informando Y — não X —
// como target. O merge segue o ponteiro sozinho: resolve Y→X e funde Z em X,
// devolvendo qual registro foi de fato usado.
func TestIntegration_Merge_IDTombstonedResolveAoCanonico(t *testing.T) {
	client, svc := setup(t)
	defer client.Close()
	ctx := context.Background()

	x := seedPessoa(t, client, "X Canonico", "")
	y := seedPessoa(t, client, "Y Absorvida", "")
	z := seedPessoa(t, client, "Z Nova Duplicata", "")

	// Primeiro merge: Y absorvida em X — Y vira tombstone apontando para X.
	if _, err := svc.Merge(ctx, pessoas.Principal{PessoaID: "uid-gestao", Roles: gestaoRoles()}, pessoasmerge.MergePessoasPayload{
		TargetID: x, DuplicateID: y, Name: pessoasmerge.OrigemTarget, Contact: pessoasmerge.OrigemTarget,
	}); err != nil {
		t.Fatalf("primeiro merge (Y em X): %v", err)
	}

	// Segundo merge: alguém mira Y (agora tombstone) como target de Z.
	result, err := svc.Merge(ctx, pessoas.Principal{PessoaID: "uid-gestao", Roles: gestaoRoles()}, pessoasmerge.MergePessoasPayload{
		TargetID: y, DuplicateID: z, Name: pessoasmerge.OrigemTarget, Contact: pessoasmerge.OrigemTarget,
	})
	if err != nil {
		t.Fatalf("segundo merge (Z em Y-tombstone): %v", err)
	}
	if result.ResolvedTargetID != x {
		t.Errorf("ResolvedTargetID = %s, esperava %s (resolução de Y ao canônico X)", result.ResolvedTargetID, x)
	}
	if result.ResolvedDuplicateID != z {
		t.Errorf("ResolvedDuplicateID = %s, esperava %s", result.ResolvedDuplicateID, z)
	}

	zSnap, err := client.Collection(pessoas.Collection).Doc(z).Get(ctx)
	if err != nil {
		t.Fatalf("get Z: %v", err)
	}
	if zSnap.Data()["mergedInto"] != x {
		t.Errorf("Z.mergedInto = %v, esperava %s (o canônico, não Y)", zSnap.Data()["mergedInto"], x)
	}
}

// TestIntegration_Merge_OsDoisResolvemAoMesmoCanonico_400 cobre o edge case
// "target e duplicate resolvem para o mesmo registro" (Analyst §Edge Cases):
// informar X e o tombstone Y (que aponta para X) é, na prática, mesclar X com
// ele mesmo.
func TestIntegration_Merge_OsDoisResolvemAoMesmoCanonico_400(t *testing.T) {
	client, svc := setup(t)
	defer client.Close()
	ctx := context.Background()

	x := seedPessoa(t, client, "X Canonico Solo", "")
	y := seedPessoa(t, client, "Y Absorvida Solo", "")
	if _, err := svc.Merge(ctx, pessoas.Principal{PessoaID: "uid-gestao", Roles: gestaoRoles()}, pessoasmerge.MergePessoasPayload{
		TargetID: x, DuplicateID: y, Name: pessoasmerge.OrigemTarget, Contact: pessoasmerge.OrigemTarget,
	}); err != nil {
		t.Fatalf("merge preparatório: %v", err)
	}

	_, err := svc.Merge(ctx, pessoas.Principal{PessoaID: "uid-gestao", Roles: gestaoRoles()}, pessoasmerge.MergePessoasPayload{
		TargetID: x, DuplicateID: y, Name: pessoasmerge.OrigemTarget, Contact: pessoasmerge.OrigemTarget,
	})
	if err == nil {
		t.Fatalf("esperava 400 (os dois resolvem ao mesmo canônico), veio nil")
	}
	he, ok := err.(*pessoasmerge.HTTPError)
	if !ok || he.Code != 400 {
		t.Fatalf("esperava *HTTPError 400, veio %T: %v", err, err)
	}
}

// TestIntegration_Merge_BuscaExcluiPessoaMesclada cobre a exclusão de
// tombstones da busca do catálogo (Step 21 + Step 4): depois do merge, nem
// BuscaPorNome nem BuscaPorContato devolvem a Pessoa absorvida.
func TestIntegration_Merge_BuscaExcluiPessoaMesclada(t *testing.T) {
	client, svc := setup(t)
	defer client.Close()
	ctx := context.Background()

	targetID := seedPessoa(t, client, "Busca Alvo", "+14165559001")
	duplicateID := seedPessoa(t, client, "Busca Zzresidual Duplicada", "+14165559002")

	if _, err := svc.Merge(ctx, pessoas.Principal{PessoaID: "uid-gestao", Roles: gestaoRoles()}, pessoasmerge.MergePessoasPayload{
		TargetID: targetID, DuplicateID: duplicateID, Name: pessoasmerge.OrigemTarget, Contact: pessoasmerge.OrigemTarget,
	}); err != nil {
		t.Fatalf("Merge: %v", err)
	}

	psvc := pessoas.NewService(client)
	byNome, err := psvc.SearchOmnibar(ctx, almocoRoles(), "Busca")
	if err != nil {
		t.Fatalf("BuscaPorNome: %v", err)
	}
	for _, p := range byNome {
		if p.ID == duplicateID {
			t.Errorf("BuscaPorNome devolveu a Pessoa mesclada %s", duplicateID)
		}
	}

	byTelefone, err := psvc.SearchOmnibar(ctx, almocoRoles(), "+14165559002")
	if err != nil {
		t.Fatalf("BuscaPorContato: %v", err)
	}
	if len(byTelefone) != 0 {
		t.Errorf("BuscaPorContato(telefone da duplicate) devolveu %d resultados, esperava 0 (mesclada)", len(byTelefone))
	}
}

// seedManyReferencias escreve nReservas + nAgendamentos docs DIRETO no
// Firestore (bypass dos services de almoco/atendimento) com pessoaId =
// duplicateID — só para alimentar a contagem de operações do Step 22; as
// validações de negócio de CreateReserva/CreateAgendamento (proximidade,
// capacidade, slot) tornariam centenas de chamadas via service proibitivamente
// lentas e são irrelevantes para o que este teste verifica.
func seedManyReferencias(t *testing.T, client *firestore.Client, eventoID, duplicateID string, nReservas, nAgendamentos int) {
	t.Helper()
	ctx := context.Background()
	now := time.Now().UTC()
	eventoRef := client.Collection(almoco.EventosCollection).Doc(eventoID)

	batch := client.Batch()
	pending := 0
	flush := func() {
		if pending == 0 {
			return
		}
		if _, err := batch.Commit(ctx); err != nil {
			t.Fatalf("seedManyReferencias commit: %v", err)
		}
		batch = client.Batch()
		pending = 0
	}
	create := func(ref *firestore.DocumentRef, data map[string]interface{}) {
		batch.Create(ref, data)
		pending++
		if pending >= 400 {
			flush()
		}
	}

	for i := 0; i < nReservas; i++ {
		ref := eventoRef.Collection(almoco.ReservasSubcollection).NewDoc()
		create(ref, map[string]interface{}{
			"name": fmt.Sprintf("Bulk Reserva %d", i), "pessoaId": duplicateID,
			"createdAt": now, "updatedAt": now, "createdBy": "seed",
		})
	}
	for i := 0; i < nAgendamentos; i++ {
		ref := client.Collection(atendimento.Collection).NewDoc()
		create(ref, map[string]interface{}{
			"name": fmt.Sprintf("Bulk Agendamento %d", i), "pessoaId": duplicateID,
			"date": hojeToronto(t), "status": "walk-in",
			"createdAt": now, "updatedAt": now, "createdBy": "seed",
		})
	}
	flush()
}

// TestIntegration_Merge_ExcedeTetoDeOperacoes_409SemEscritaParcial cobre o
// teto de 500 escritas de uma transaction (Step 22/D7): 400 reservas + 100
// agendamentos apontando para a duplicate somam 2+400+100+0+1=503 operações
// — acima do teto. O merge deve rejeitar ANTES de qualquer escrita: nem a
// duplicate vira tombstone, nem nenhuma referência é re-apontada.
func TestIntegration_Merge_ExcedeTetoDeOperacoes_409SemEscritaParcial(t *testing.T) {
	client, svc := setup(t)
	defer client.Close()
	ctx := context.Background()

	targetID := seedPessoa(t, client, "Teto Alvo", "")
	duplicateID := seedPessoa(t, client, "Teto Duplicado", "")
	eventoID := seedEvento(t, client, dataFutura(t, 10))
	seedManyReferencias(t, client, eventoID, duplicateID, 400, 100)

	_, err := svc.Merge(ctx, pessoas.Principal{PessoaID: "uid-gestao", Roles: gestaoRoles()}, pessoasmerge.MergePessoasPayload{
		TargetID: targetID, DuplicateID: duplicateID,
		Name: pessoasmerge.OrigemTarget, Contact: pessoasmerge.OrigemTarget,
	})
	if err == nil {
		t.Fatalf("esperava 409 (teto de operações excedido), veio nil")
	}
	he, ok := err.(*pessoasmerge.HTTPError)
	if !ok || he.Code != 409 {
		t.Fatalf("esperava *HTTPError 409, veio %T: %v", err, err)
	}

	duplicateSnap, err := client.Collection(pessoas.Collection).Doc(duplicateID).Get(ctx)
	if err != nil {
		t.Fatalf("get duplicate: %v", err)
	}
	if duplicateSnap.Data()["mergedInto"] != "" && duplicateSnap.Data()["mergedInto"] != nil {
		t.Errorf("duplicate NÃO deveria ter virado tombstone após o 409")
	}

	reservaSnaps, err := client.Collection(almoco.EventosCollection).Doc(eventoID).
		Collection(almoco.ReservasSubcollection).Documents(ctx).GetAll()
	if err != nil {
		t.Fatalf("listar reservas: %v", err)
	}
	for _, s := range reservaSnaps {
		if s.Data()["pessoaId"] == targetID {
			t.Fatalf("reserva %s foi re-apontada para o target — escrita parcial após 409", s.Ref.ID)
		}
	}
}

// TestIntegration_Merge_DriftDeLoginSemUID_UneNaTxPrincipal cobre D9: achado
// ao ler o código com a lente do D3.2 — a tx principal une target.UIDs com
// duplicate.UIDs e re-aponta os userSnaps (5º write path, P5), mas se
// users/{uid} apontava para a duplicata SEM que o uid estivesse em
// duplicate.uids (drift já possível hoje, ex.: vínculo manual no Firestore
// ou bug já corrigido), depois do merge o uid não estava em Pessoa nenhuma.
// Como target já está sendo escrito, unir os uids dos userSnaps não custa
// escrita adicional.
func TestIntegration_Merge_DriftDeLoginSemUID_UneNaTxPrincipal(t *testing.T) {
	client, svc := setup(t)
	defer client.Close()
	clearCollection(t, client, "users")
	ctx := context.Background()

	targetID := seedPessoa(t, client, "Drift Alvo", "")
	duplicateID := seedPessoa(t, client, "Drift Duplicada", "")

	// users/{uid} aponta pra duplicate, mas duplicate.uids NÃO contém o uid —
	// o drift que o D9 fecha.
	now := time.Now().UTC()
	if _, err := client.Collection("users").Doc("uid-drift").Set(ctx, map[string]interface{}{
		"uid": "uid-drift", "pessoaId": duplicateID, "createdAt": now, "lastLoginAt": now,
	}); err != nil {
		t.Fatalf("plantar login drift: %v", err)
	}

	result, err := svc.Merge(ctx, pessoas.Principal{PessoaID: "uid-gestao", Roles: gestaoRoles()}, pessoasmerge.MergePessoasPayload{
		TargetID: targetID, DuplicateID: duplicateID,
		Name: pessoasmerge.OrigemTarget, Contact: pessoasmerge.OrigemTarget,
	})
	if err != nil {
		t.Fatalf("Merge: %v", err)
	}
	if result.Reapontadas.Logins != 1 {
		t.Errorf("Reapontadas.Logins = %d, esperava 1", result.Reapontadas.Logins)
	}

	targetSnap, err := client.Collection(pessoas.Collection).Doc(targetID).Get(ctx)
	if err != nil {
		t.Fatalf("get target: %v", err)
	}
	gotUIDs := snapStrings(t, targetSnap, "uids")
	found := false
	for _, u := range gotUIDs {
		if u == "uid-drift" {
			found = true
		}
	}
	if !found {
		t.Errorf("uids do target = %v, esperava conter uid-drift (drift do D9 fechado na tx principal)", gotUIDs)
	}

	userSnap, err := client.Collection("users").Doc("uid-drift").Get(ctx)
	if err != nil {
		t.Fatalf("get user: %v", err)
	}
	if userSnap.Data()["pessoaId"] != targetID {
		t.Errorf("users/uid-drift.pessoaId = %v, esperava %s", userSnap.Data()["pessoaId"], targetID)
	}
}

// TestIntegration_Merge_PreservaPhoneKeyRevNoAlvoENaDuplicata cobre o risco
// R1-W1 do telefone-padrao-busca-final: o tombstone da duplicata é gravado com
// PessoaData inteiro, então o snapToPessoa LOCAL precisa ler phoneKeyRev; e o
// alvo, depois de escolher o contato, precisa sair com valor normalizado e as
// três chaves coerentes (sem apagar phoneKeyRev nem usernameKey).
func TestIntegration_Merge_PreservaPhoneKeyRevNoAlvoENaDuplicata(t *testing.T) {
	client, svc := setup(t)
	defer client.Close()
	ctx := context.Background()

	targetID := seedPessoa(t, client, "Rev Alvo", "@rev.alvo")
	duplicateID := seedPessoa(t, client, "Rev Duplicado", "(416) 555-7391")

	if _, err := svc.Merge(ctx, pessoas.Principal{PessoaID: "uid-gestao", Roles: gestaoRoles()}, pessoasmerge.MergePessoasPayload{
		TargetID: targetID, DuplicateID: duplicateID,
		Name: pessoasmerge.OrigemTarget, Contact: pessoasmerge.OrigemDuplicate,
		Endereco: pessoasmerge.OrigemTarget, TelefoneMembro: pessoasmerge.OrigemTarget, AutorizaImagem: pessoasmerge.OrigemTarget,
	}); err != nil {
		t.Fatalf("Merge: %v", err)
	}

	alvo, err := client.Collection(pessoas.Collection).Doc(targetID).Get(ctx)
	if err != nil {
		t.Fatalf("get target: %v", err)
	}
	for campo, want := range map[string]string{
		"contact":     "+14165557391",
		"phoneKey":    "+14165557391",
		"phoneKeyRev": "19375556141",
		"usernameKey": "",
	} {
		if got := alvo.Data()[campo]; got != want {
			t.Errorf("alvo.%s = %v, esperava %q", campo, got, want)
		}
	}

	dup, err := client.Collection(pessoas.Collection).Doc(duplicateID).Get(ctx)
	if err != nil {
		t.Fatalf("get duplicate: %v", err)
	}
	if got := dup.Data()["phoneKeyRev"]; got != "19375556141" {
		t.Errorf("tombstone.phoneKeyRev = %v, esperava preservado (19375556141) — o snapToPessoa local deixou de ler o campo", got)
	}
}

// TestIntegration_Merge_Consolida_TelefoneLegadoSaiNormalizado: a
// consolidação grava `telefone` com pessoas.NormalizarContato, então um Membro
// ainda não migrado (telefone cru no documento) sai E.164 depois da mesclagem.
func TestIntegration_Merge_Consolida_TelefoneLegadoSaiNormalizado(t *testing.T) {
	client, svc := setup(t)
	defer client.Close()
	ctx := context.Background()

	targetID := seedPessoa(t, client, "Legado Alvo", "")
	duplicateID := seedPessoa(t, client, "Legado Duplicado", "")
	msvc := membros.NewService(client)
	secretarioPr := pessoas.Principal{PessoaID: "uid-membros", Roles: secretarioRoles()}
	membroTarget, err := msvc.CreateMembro(ctx, secretarioPr,
		membros.CreateMembroPayload{PessoaID: targetID, DataRegistro: strPtr("2022-01-01")})
	if err != nil {
		t.Fatalf("CreateMembro target: %v", err)
	}
	membroDup, err := msvc.CreateMembro(ctx, secretarioPr,
		membros.CreateMembroPayload{PessoaID: duplicateID, DataRegistro: strPtr("2020-01-01")})
	if err != nil {
		t.Fatalf("CreateMembro duplicate: %v", err)
	}
	// Dado legado: telefone cru direto no documento (como antes da migração).
	if _, err := client.Collection(membros.Collection).Doc(membroDup.ID).Update(ctx, []firestore.Update{
		{Path: "telefone", Value: "(514) 555-2002"},
	}); err != nil {
		t.Fatalf("semear telefone legado: %v", err)
	}

	if _, err := svc.Merge(ctx, pessoas.Principal{PessoaID: "uid-gestao-sec", Roles: gestaoSecretarioRoles()}, pessoasmerge.MergePessoasPayload{
		TargetID: targetID, DuplicateID: duplicateID,
		Name: pessoasmerge.OrigemTarget, Contact: pessoasmerge.OrigemTarget,
		Endereco: pessoasmerge.OrigemTarget, TelefoneMembro: pessoasmerge.OrigemDuplicate, AutorizaImagem: pessoasmerge.OrigemTarget,
	}); err != nil {
		t.Fatalf("Merge: %v", err)
	}
	snap, err := client.Collection(membros.Collection).Doc(membroTarget.ID).Get(ctx)
	if err != nil {
		t.Fatalf("get consolidado: %v", err)
	}
	if snap.Data()["telefone"] != "+15145552002" {
		t.Errorf("telefone consolidado = %v, esperava '+15145552002' (normalizado)", snap.Data()["telefone"])
	}
}

// TestIntegration_Merge_NaoTocaReservaAnonima (lancamento-almoco D1): a consulta de
// reapontamento é pessoaId == <duplicado> e nunca casa "", então a reserva anônima do
// mesmo evento fica byte a byte igual depois da mesclagem, e só a do duplicado é reapontada.
func TestIntegration_Merge_NaoTocaReservaAnonima(t *testing.T) {
	client, svc := setup(t)
	defer client.Close()
	ctx := context.Background()

	targetID := seedPessoa(t, client, "Anon Alvo", "+14165550011")
	duplicateID := seedPessoa(t, client, "Anon Duplicada", "+14165550012")
	ev := seedEvento(t, client, dataFutura(t, 10))
	rsvDup := seedReserva(t, client, ev, "Anon R-dup", duplicateID)

	almocoSvc := almoco.NewService(client)
	anon, err := almocoSvc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-almoco", Roles: almocoRoles()}, ev, almoco.ReservaPayload{
		Items:  []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		WalkIn: true,
	})
	if err != nil {
		t.Fatalf("reserva anônima: %v", err)
	}
	anonRef := client.Collection(almoco.EventosCollection).Doc(ev).Collection(almoco.ReservasSubcollection).Doc(anon.ID)
	antes, err := anonRef.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := svc.Merge(ctx, pessoas.Principal{PessoaID: "uid-gestao", Roles: gestaoRoles()}, pessoasmerge.MergePessoasPayload{
		TargetID: targetID, DuplicateID: duplicateID,
		Name: pessoasmerge.OrigemTarget, Contact: pessoasmerge.OrigemTarget,
	}); err != nil {
		t.Fatalf("Merge: %v", err)
	}

	depois, err := anonRef.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(antes.Data()) != fmt.Sprint(depois.Data()) || !antes.UpdateTime.Equal(depois.UpdateTime) {
		t.Errorf("a reserva anônima mudou:\nantes  %v\ndepois %v", antes.Data(), depois.Data())
	}
	dup, err := client.Collection(almoco.EventosCollection).Doc(ev).Collection(almoco.ReservasSubcollection).Doc(rsvDup).Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if dup.Data()["pessoaId"] != targetID {
		t.Errorf("a reserva do duplicado deveria apontar para o alvo, veio %v", dup.Data()["pessoaId"])
	}
}
