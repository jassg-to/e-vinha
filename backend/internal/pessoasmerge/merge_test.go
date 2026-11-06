package pessoasmerge

import (
	"net/http"
	"testing"

	"github.com/jassg-to/e-vinha/backend/internal/membros"
)

func expectHTTPError(t *testing.T, err error, code int) {
	t.Helper()
	he, ok := err.(*HTTPError)
	if !ok {
		t.Fatalf("esperava *HTTPError, veio %T (%v)", err, err)
	}
	if he.Code != code {
		t.Errorf("code = %d, esperava %d (%s)", he.Code, code, he.Message)
	}
}

// --- resolveOrigem ---

func TestResolveOrigem_Target(t *testing.T) {
	got, err := resolveOrigem(OrigemTarget, "nome target", "nome duplicate")
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if got != "nome target" {
		t.Errorf("got = %q, esperava 'nome target'", got)
	}
}

func TestResolveOrigem_Duplicate(t *testing.T) {
	got, err := resolveOrigem(OrigemDuplicate, "nome target", "nome duplicate")
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if got != "nome duplicate" {
		t.Errorf("got = %q, esperava 'nome duplicate'", got)
	}
}

func TestResolveOrigem_Invalido_Returns400(t *testing.T) {
	_, err := resolveOrigem(Origem("nenhum-dos_dois"), "a", "b")
	expectHTTPError(t, err, http.StatusBadRequest)
}

func TestResolveOrigemBool_Target(t *testing.T) {
	got, err := resolveOrigemBool(OrigemTarget, true, false)
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if !got {
		t.Errorf("got = false, esperava true (target)")
	}
}

func TestResolveOrigemBool_Duplicate(t *testing.T) {
	got, err := resolveOrigemBool(OrigemDuplicate, true, false)
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if got {
		t.Errorf("got = true, esperava false (duplicate)")
	}
}

func TestResolveOrigemBool_Invalido_Returns400(t *testing.T) {
	_, err := resolveOrigemBool(Origem("x"), true, false)
	expectHTTPError(t, err, http.StatusBadRequest)
}

// --- unionDedupStrings ---

func TestUnionDedupStrings_SemSobreposicao(t *testing.T) {
	got := unionDedupStrings([]string{"a", "b"}, []string{"c"})
	want := []string{"a", "b", "c"}
	if len(got) != len(want) {
		t.Fatalf("got = %v, esperava %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("got[%d] = %q, esperava %q", i, got[i], want[i])
		}
	}
}

func TestUnionDedupStrings_ComSobreposicao(t *testing.T) {
	got := unionDedupStrings([]string{"a", "b"}, []string{"b", "c"})
	want := []string{"a", "b", "c"}
	if len(got) != len(want) {
		t.Fatalf("got = %v, esperava %v", got, want)
	}
}

func TestUnionDedupStrings_Vazios(t *testing.T) {
	got := unionDedupStrings(nil, nil)
	if len(got) != 0 {
		t.Errorf("got = %v, esperava []", got)
	}
}

// --- dataMaisAntiga ---

func TestDataMaisAntiga_TargetMaisAntigo(t *testing.T) {
	got := dataMaisAntiga("2020-01-01", "2022-06-01")
	if got != "2020-01-01" {
		t.Errorf("got = %q, esperava 2020-01-01", got)
	}
}

func TestDataMaisAntiga_DuplicateMaisAntigo(t *testing.T) {
	got := dataMaisAntiga("2022-06-01", "2020-01-01")
	if got != "2020-01-01" {
		t.Errorf("got = %q, esperava 2020-01-01", got)
	}
}

func TestDataMaisAntiga_ComparacaoLexicalStringNaoTimeParse(t *testing.T) {
	// Formato fixo YYYY-MM-DD garante que comparação lexical == comparação
	// cronológica — sem time.Parse no caminho de decisão (R1-W7).
	got := dataMaisAntiga("2026-01-01", "2019-12-31")
	if got != "2019-12-31" {
		t.Errorf("got = %q, esperava 2019-12-31", got)
	}
}

// --- dedupRenovacoes ---

func TestDedupRenovacoes_AnosDisjuntos_UniaoPreservaVao(t *testing.T) {
	target := []membros.Renovacao{{Ano: 2020, Data: "2020-01-01"}}
	duplicate := []membros.Renovacao{{Ano: 2024, Data: "2024-01-01"}}
	got := dedupRenovacoes(target, duplicate)
	if len(got) != 2 {
		t.Fatalf("esperava 2 renovações (vão preservado), veio %d: %v", len(got), got)
	}
	if got[0].Ano != 2020 || got[1].Ano != 2024 {
		t.Errorf("esperava ordem [2020, 2024], veio [%d, %d]", got[0].Ano, got[1].Ano)
	}
}

func TestDedupRenovacoes_MesmoAno_PrevaleceDataMaisAntiga(t *testing.T) {
	target := []membros.Renovacao{{Ano: 2022, Data: "2022-06-15", RegistradaPor: "uid-target"}}
	duplicate := []membros.Renovacao{{Ano: 2022, Data: "2022-03-01", RegistradaPor: "uid-duplicate"}}
	got := dedupRenovacoes(target, duplicate)
	if len(got) != 1 {
		t.Fatalf("esperava 1 renovação dedupada, veio %d: %v", len(got), got)
	}
	if got[0].RegistradaPor != "uid-duplicate" {
		t.Errorf("esperava prevalecer a de data mais antiga (duplicate), veio %q", got[0].RegistradaPor)
	}
}

func TestDedupRenovacoes_EmpateDuplo_PrevaleceTarget(t *testing.T) {
	// Mesmo Ano E mesma Data nos dois lados — indistinguível exceto por
	// RegistradaPor. Fixado deterministicamente: target vence (Architect Riscos §7).
	target := []membros.Renovacao{{Ano: 2022, Data: "2022-06-15", RegistradaPor: "uid-target"}}
	duplicate := []membros.Renovacao{{Ano: 2022, Data: "2022-06-15", RegistradaPor: "uid-duplicate"}}
	got := dedupRenovacoes(target, duplicate)
	if len(got) != 1 {
		t.Fatalf("esperava 1 renovação, veio %d", len(got))
	}
	if got[0].RegistradaPor != "uid-target" {
		t.Errorf("esperava prevalecer target no empate duplo, veio %q", got[0].RegistradaPor)
	}
}

func TestDedupRenovacoes_Vazias(t *testing.T) {
	got := dedupRenovacoes(nil, nil)
	if len(got) != 0 {
		t.Errorf("got = %v, esperava []", got)
	}
}

func TestDedupRenovacoes_OrdenadoPorAno(t *testing.T) {
	target := []membros.Renovacao{{Ano: 2024, Data: "2024-01-01"}, {Ano: 2020, Data: "2020-01-01"}}
	duplicate := []membros.Renovacao{{Ano: 2022, Data: "2022-01-01"}}
	got := dedupRenovacoes(target, duplicate)
	if len(got) != 3 {
		t.Fatalf("esperava 3 renovações, veio %d", len(got))
	}
	for i := 1; i < len(got); i++ {
		if got[i-1].Ano > got[i].Ano {
			t.Fatalf("resultado não ordenado por ano: %v", got)
		}
	}
}

// --- contarOperacoes / checkOperacaoTeto ---

func TestContarOperacoes_FormulaBasica(t *testing.T) {
	// 2 Pessoas + documentos distintos das classes uniformes (F2/F10, Passo
	// 16 — conta DOCUMENTOS, não campos nomeados por classe) + logins
	// re-apontados + membroWrites + audits.
	got := contarOperacoes(15, 3, 2, 2)
	want := 2 + 15 + 3 + 2 + 2
	if got != want {
		t.Errorf("got = %d, esperava %d", got, want)
	}
}

func TestCheckOperacaoTeto_DentroDoLimite(t *testing.T) {
	if err := checkOperacaoTeto(500); err != nil {
		t.Errorf("esperava nil no limite exato (500), veio %v", err)
	}
}

func TestCheckOperacaoTeto_ExcedeLimite_Returns409(t *testing.T) {
	err := checkOperacaoTeto(501)
	expectHTTPError(t, err, http.StatusConflict)
}

// --- contarOperacoesRodada (D8) ---

func TestContarOperacoesRodada_FormulaBasica(t *testing.T) {
	// documentos distintos das classes uniformes (F2/F10, Passo 16) + logins
	// + no máximo 1 membro + no máximo 1 escrita de uids + audit.
	got := contarOperacoesRodada(7, 2, 1, 1, 1)
	want := 7 + 2 + 1 + 1 + 1
	if got != want {
		t.Errorf("got = %d, esperava %d", got, want)
	}
}

func TestContarOperacoesRodada_RejeitaAcimaDoTeto(t *testing.T) {
	total := contarOperacoesRodada(400, 100, 1, 1, 1)
	if err := checkOperacaoTeto(total); err == nil {
		t.Errorf("esperava erro (total %d > 500), veio nil", total)
	} else {
		expectHTTPError(t, err, http.StatusConflict)
	}
}

func TestContarOperacoesRodada_AceitaNoLimiteExato(t *testing.T) {
	total := contarOperacoesRodada(497, 0, 1, 1, 1) // 500
	if err := checkOperacaoTeto(total); err != nil {
		t.Errorf("esperava nil no limite exato (500), veio %v", err)
	}
}

// --- podeConcluir ---

func TestPodeConcluir_ConsolidaComSecretario_Nil(t *testing.T) {
	err := podeConcluir(true, map[string]string{"membros": "secretario", "gestao": "admin"})
	if err != nil {
		t.Errorf("esperava nil (secretario pode concluir consolidação), veio %v", err)
	}
}

func TestPodeConcluir_ConsolidaSemSecretario_Returns403ComMensagemExata(t *testing.T) {
	err := podeConcluir(true, map[string]string{"gestao": "admin"})
	expectHTTPError(t, err, http.StatusForbidden)
	he := err.(*HTTPError)
	want := "Ambas as pessoas possuem registro de membro. Concluir esta mesclagem exige papel de secretário no módulo Membros."
	if he.Message != want {
		t.Errorf("message = %q, esperava %q", he.Message, want)
	}
}

func TestPodeConcluir_ConsolidaComVoluntario_Returns403(t *testing.T) {
	err := podeConcluir(true, map[string]string{"membros": "voluntario", "gestao": "admin"})
	expectHTTPError(t, err, http.StatusForbidden)
}

func TestPodeConcluir_NaoConsolidaSemMembros_Nil(t *testing.T) {
	err := podeConcluir(false, map[string]string{"gestao": "admin"})
	if err != nil {
		t.Errorf("esperava nil (sem consolidação, só gestao já basta), veio %v", err)
	}
}

// --- membroResumoFromMembro ---

func TestMembroResumoFromMembro_Nil(t *testing.T) {
	if got := membroResumoFromMembro(nil, true); got != nil {
		t.Errorf("esperava nil para Membro nil, veio %v", got)
	}
}

func TestMembroResumoFromMembro_ShowEnderecoTrue(t *testing.T) {
	m := &membros.Membro{ID: "m1", DataRegistro: "2020-01-01", Endereco: "Rua X, 1", AutorizaImagem: true}
	got := membroResumoFromMembro(m, true)
	if got.Endereco == nil || *got.Endereco != "Rua X, 1" {
		t.Errorf("esperava endereco 'Rua X, 1' quando mostrarCamposRestritos=true, veio %v", got.Endereco)
	}
}

func TestMembroResumoFromMembro_ShowEnderecoFalse_EnderecoNil(t *testing.T) {
	m := &membros.Membro{ID: "m1", DataRegistro: "2020-01-01", Endereco: "Rua Secreta, 42"}
	got := membroResumoFromMembro(m, false)
	if got.Endereco != nil {
		t.Errorf("esperava endereco nil quando mostrarCamposRestritos=false (BR-MBR-009), veio %q", *got.Endereco)
	}
	if got.ID != "m1" || got.DataRegistro != "2020-01-01" {
		t.Errorf("campos não-restritos deveriam sobreviver: %+v", got)
	}
}
