package migracaocontatos

import (
	"context"
	"strings"
	"testing"

	"github.com/jassg-to/e-vinha/backend/internal/importacao"
	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

// Passo 18: o ator do audit é a Pessoa sintética do importador, renomeada
// "Migrações de sistema" — reusada/adotada, nunca duplicada.

const nomeAntigoAtor = "Importação de dados reais (carga histórica)"

func TestIntegration_Ator_PessoaAntigaComControle_EhReusadaERenomeadaUmaVez(t *testing.T) {
	client := novoCliente(t)
	defer client.Close()
	ctx := context.Background()

	semearPessoa(t, client, "p-ator", nomeAntigoAtor, "", "", "", "")
	if _, err := client.Collection(importacao.CollectionImportacaoControle).Doc("ator").Set(ctx, map[string]interface{}{"pessoaId": "p-ator"}); err != nil {
		t.Fatalf("semear controle: %v", err)
	}
	semearPessoa(t, client, "p-fmt", "Ana", "416 555 7391", "+14165557391", "", "")

	if _, err := Executar(ctx, client, Opcoes{Aplicar: true}); err != nil {
		t.Fatalf("Executar: %v", err)
	}

	// Mesma Pessoa reusada (nenhuma segunda criada), renomeada, nameFold recalculado.
	d := lerDoc(t, client, pessoas.Collection, "p-ator")
	if d["name"] != "Migrações de sistema" || d["nameFold"] != pessoas.FoldName("Migrações de sistema") {
		t.Errorf("ator não foi renomeado: name=%v nameFold=%v", d["name"], d["nameFold"])
	}
	nSistema := 0
	snaps, _ := client.Collection(pessoas.Collection).Documents(ctx).GetAll()
	for _, s := range snaps {
		if n, _ := s.Data()["name"].(string); importacao.EhNomeAtorSinteticoLegado(n) || n == "Migrações de sistema" {
			nSistema++
		}
	}
	if nSistema != 1 {
		t.Errorf("há %d Pessoas-ator, esperava 1 (reusa, não cria outra)", nSistema)
	}
	if len(snaps) != 2 {
		t.Errorf("total de Pessoas = %d, esperava 2 (ator + Ana)", len(snaps))
	}
	ctrl := lerDoc(t, client, importacao.CollectionImportacaoControle, "ator")
	if ctrl["pessoaId"] != "p-ator" {
		t.Errorf("importacaoControle/ator mudou: %v", ctrl)
	}

	// O audit da normalização usa o id do ator e o nome novo.
	var normalizacao map[string]interface{}
	renomes := 0
	for _, a := range audits(t, client) {
		act, _ := a["action"].(string)
		switch {
		case a["targetId"] == "p-fmt":
			normalizacao = a
		case a["targetId"] == "p-ator" && strings.Contains(act, "atualizada"):
			renomes++
		}
	}
	if normalizacao == nil || normalizacao["actorPessoaId"] != "p-ator" || normalizacao["actorNome"] != "Migrações de sistema" {
		t.Errorf("audit da normalização com ator errado: %v", normalizacao)
	}
	if renomes != 1 {
		t.Errorf("audits de renome = %d, esperava 1", renomes)
	}

	// Segunda execução: não renomeia nem audita de novo.
	antes := len(audits(t, client))
	if _, err := Executar(ctx, client, Opcoes{Aplicar: true}); err != nil {
		t.Fatalf("2ª Executar: %v", err)
	}
	if depois := len(audits(t, client)); depois != antes {
		t.Errorf("2ª execução gerou audit (renome de novo?): %d → %d", antes, depois)
	}
}

func TestIntegration_Ator_SemControle_AdotaLegadoDeNomeAntigoOuNovo_NaoCria(t *testing.T) {
	for nome, nomePessoa := range map[string]string{
		"nome antigo": nomeAntigoAtor,
		"nome novo":   "Migrações de sistema",
	} {
		t.Run(nome, func(t *testing.T) {
			client := novoCliente(t)
			defer client.Close()
			ctx := context.Background()
			// ator legado de verdade: createdBy "" (semearPessoa grava "x", então grava direto).
			if _, err := client.Collection(pessoas.Collection).Doc("p-legado").Set(ctx, map[string]interface{}{
				"name": nomePessoa, "nameFold": pessoas.FoldName(nomePessoa), "contact": "", "phoneKey": "", "usernameKey": "",
				"nicknames": []string{}, "uids": []string{}, "roles": map[string]string{},
				"createdAt": instanteAntigo, "createdBy": "", "updatedAt": instanteAntigo, "mergedInto": "",
			}); err != nil {
				t.Fatalf("semear legado: %v", err)
			}
			semearPessoa(t, client, "p-fmt", "Ana", "416 555 7391", "+14165557391", "", "")

			if _, err := Executar(ctx, client, Opcoes{Aplicar: true}); err != nil {
				t.Fatalf("Executar: %v", err)
			}
			if n := contarColecao(t, client, pessoas.Collection); n != 2 {
				t.Errorf("Pessoas = %d, esperava 2 (adotou o legado, não criou outra)", n)
			}
			if got := lerDoc(t, client, pessoas.Collection, "p-legado")["name"]; got != "Migrações de sistema" {
				t.Errorf("legado não ficou com o nome novo: %v", got)
			}
			ctrl := lerDoc(t, client, importacao.CollectionImportacaoControle, "ator")
			if ctrl["pessoaId"] != "p-legado" {
				t.Errorf("importacaoControle/ator = %v, esperava apontar para p-legado", ctrl)
			}
			for _, a := range audits(t, client) {
				if a["targetId"] == "p-fmt" && a["actorPessoaId"] != "p-legado" {
					t.Errorf("audit com ator %v, esperava p-legado", a["actorPessoaId"])
				}
			}
		})
	}
}
