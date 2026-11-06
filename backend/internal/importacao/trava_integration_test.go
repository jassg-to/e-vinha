package importacao

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"cloud.google.com/go/firestore"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

// trava_integration_test.go — Passo 13 (Architect.md §D8). Reusa
// newImportacaoTestClient (importacao_integration_test.go) e
// clearImportacaoCollections1 (reset_integration_test.go) — mesmo pacote,
// mesma convenção de limpeza por coleção.

func limparParaTrava(t *testing.T, client *firestore.Client) {
	t.Helper()
	clearImportacaoCollections1(t, client, CollectionImportacaoControle)
	clearImportacaoCollections1(t, client, collectionImportacoes)
}

// semearTrava planta a trava + o registro de execução "anterior" que ela
// aponta, direto (sem passar por AdquirirTrava) — os testes de
// AssumirTrava precisam controlar execucaoId/fonte/escritaIniciada livre
// da corrida de aquisição.
func semearTrava(t *testing.T, client *firestore.Client, execucaoID string, fonte Fonte, escritaIniciada bool) {
	t.Helper()
	ctx := context.Background()
	agora := time.Now().UTC()
	if _, err := travaRef(client).Set(ctx, travaData(execucaoID, fonte, "producao", agora, escritaIniciada)); err != nil {
		t.Fatalf("semeando trava: %v", err)
	}
	if _, err := execucaoRef(client, execucaoID).Set(ctx, execucaoData(execucaoID, fonte, "producao", agora)); err != nil {
		t.Fatalf("semeando execução anterior: %v", err)
	}
}

// TestIntegration_Trava_DuasExecucoesSimultaneas prova o árbitro de
// AD-048/§D8: duas goroutines adquirindo a trava ao mesmo tempo — exatamente
// uma vence, e a outra recusa nomeando a execução vencedora. Mesma fonte e
// fontes diferentes (uma trava única protege as duas).
func TestIntegration_Trava_DuasExecucoesSimultaneas(t *testing.T) {
	casos := []struct {
		nome           string
		fonteA, fonteB Fonte
	}{
		{"MesmaFonte", FonteAlmoco, FonteAlmoco},
		{"FontesDiferentes", FonteAlmoco, FonteAtendimento},
	}
	for _, c := range casos {
		c := c
		t.Run(c.nome, func(t *testing.T) {
			client := newImportacaoTestClient(t)
			defer client.Close()
			limparParaTrava(t, client)

			type resultado struct {
				execucaoID string
				err        error
			}
			resultados := make([]resultado, 2)
			var wg sync.WaitGroup
			wg.Add(2)
			go func() {
				defer wg.Done()
				id, err := AdquirirTrava(context.Background(), client, c.fonteA, "producao")
				resultados[0] = resultado{id, err}
			}()
			go func() {
				defer wg.Done()
				id, err := AdquirirTrava(context.Background(), client, c.fonteB, "producao")
				resultados[1] = resultado{id, err}
			}()
			wg.Wait()

			vencedoras, recusas := 0, 0
			var idVencedora string
			var erroRecusa error
			for _, r := range resultados {
				if r.err == nil {
					vencedoras++
					idVencedora = r.execucaoID
				} else {
					recusas++
					erroRecusa = r.err
				}
			}
			if vencedoras != 1 || recusas != 1 {
				t.Fatalf("esperava exatamente uma vencedora e uma recusa, veio %d vencedoras e %d recusas (erros: %v / %v)",
					vencedoras, recusas, resultados[0].err, resultados[1].err)
			}

			var alvo *ErroTravaAtiva
			if !errors.As(erroRecusa, &alvo) {
				t.Fatalf("esperava *ErroTravaAtiva, veio %v (%T)", erroRecusa, erroRecusa)
			}
			if alvo.Trava.ExecucaoID != idVencedora {
				t.Errorf("recusa nomeou execucaoId %q, esperava o da vencedora %q", alvo.Trava.ExecucaoID, idVencedora)
			}
		})
	}
}

// TestIntegration_Trava_AssumirSoPorNomeEMesmaFonte prova o harden R1-B3
// (Architect.md §D8): a regra de "mesma fonte" só vale quando a escrita da
// anterior já tinha começado; sem isso, qualquer fonte assume, e a anterior
// vira "falhou-antes-de-escrever" em vez de "interrompida".
func TestIntegration_Trava_AssumirSoPorNomeEMesmaFonte(t *testing.T) {
	ctx := context.Background()
	client := newImportacaoTestClient(t)
	defer client.Close()

	t.Run("EscritaIniciada_SemFlag_Recusa", func(t *testing.T) {
		limparParaTrava(t, client)
		semearTrava(t, client, "exec-anterior", FonteAlmoco, true)
		_, err := AdquirirTrava(ctx, client, FonteAlmoco, "producao")
		if err == nil {
			t.Fatal("esperava recusa: trava ativa e nenhum --assumir-trava")
		}
		var alvo *ErroTravaAtiva
		if !errors.As(err, &alvo) {
			t.Fatalf("esperava *ErroTravaAtiva, veio %v (%T)", err, err)
		}
		if alvo.Trava.ExecucaoID != "exec-anterior" {
			t.Errorf("recusa nomeou execucaoId %q, esperava %q", alvo.Trava.ExecucaoID, "exec-anterior")
		}
	})

	t.Run("EscritaIniciada_IdErrado_Recusa", func(t *testing.T) {
		limparParaTrava(t, client)
		semearTrava(t, client, "exec-anterior", FonteAlmoco, true)
		if _, err := AssumirTrava(ctx, client, "id-errado", FonteAlmoco, "producao"); err == nil {
			t.Fatal("esperava recusa: id passado não bate com o da trava")
		}
	})

	t.Run("EscritaIniciada_FonteDiferente_Recusa", func(t *testing.T) {
		limparParaTrava(t, client)
		semearTrava(t, client, "exec-anterior", FonteAlmoco, true)
		if _, err := AssumirTrava(ctx, client, "exec-anterior", FonteAtendimento, "producao"); err == nil {
			t.Fatal("esperava recusa: escrita já tinha começado, fonte diferente da anterior")
		}
	})

	t.Run("EscritaIniciada_IdCertoMesmaFonte_Assume", func(t *testing.T) {
		limparParaTrava(t, client)
		semearTrava(t, client, "exec-anterior", FonteAlmoco, true)

		novoID, err := AssumirTrava(ctx, client, "exec-anterior", FonteAlmoco, "producao")
		if err != nil {
			t.Fatalf("AssumirTrava: %v", err)
		}
		if novoID == "" || novoID == "exec-anterior" {
			t.Fatalf("esperava um novo execucaoId distinto do anterior, veio %q", novoID)
		}

		trava, err := lerTravaAtual(ctx, client)
		if err != nil {
			t.Fatalf("lendo trava: %v", err)
		}
		if trava.ExecucaoID != novoID {
			t.Errorf("trava deveria pertencer ao novo dono %q, veio %q", novoID, trava.ExecucaoID)
		}
		if trava.EscritaIniciada {
			t.Error("trava assumida deveria nascer com escritaIniciada: false")
		}

		snap, err := execucaoRef(client, "exec-anterior").Get(ctx)
		if err != nil {
			t.Fatalf("lendo execução anterior: %v", err)
		}
		if s, _ := snap.Data()["status"].(string); s != "interrompida" {
			t.Errorf("status da execução anterior = %q, esperava \"interrompida\"", s)
		}
	})

	t.Run("EscritaNaoIniciada_OutraFonteAssume_FalhouAntesDeEscrever", func(t *testing.T) {
		limparParaTrava(t, client)
		semearTrava(t, client, "exec-anterior-2", FonteAlmoco, false)

		novoID, err := AssumirTrava(ctx, client, "exec-anterior-2", FonteMembros, "producao")
		if err != nil {
			t.Fatalf("AssumirTrava (fonte diferente, escrita não iniciada): %v", err)
		}
		if novoID == "" {
			t.Fatal("esperava um novo execucaoId")
		}

		trava, err := lerTravaAtual(ctx, client)
		if err != nil {
			t.Fatalf("lendo trava: %v", err)
		}
		if trava.Fonte != string(FonteMembros) {
			t.Errorf("trava deveria pertencer à nova fonte %q, veio %q", FonteMembros, trava.Fonte)
		}

		snap, err := execucaoRef(client, "exec-anterior-2").Get(ctx)
		if err != nil {
			t.Fatalf("lendo execução anterior: %v", err)
		}
		if s, _ := snap.Data()["status"].(string); s != "falhou-antes-de-escrever" {
			t.Errorf("status da execução anterior = %q, esperava \"falhou-antes-de-escrever\"", s)
		}
	})
}

// TestIntegration_Trava_MarcarEscritaIniciadaEEListaeVerificarPosse cobre o
// resto do ciclo de vida da trava (Architect.md §D8/§D9): marcar escrita
// iniciada confere o dono; NovaVerificacaoDePosse aceita o dono certo e
// recusa qualquer outro; LiberarTrava apaga a trava do dono certo e é
// idempotente sobre trava já ausente.
func TestIntegration_Trava_MarcarEscritaIniciadaEVerificarPosseELiberar(t *testing.T) {
	ctx := context.Background()
	client := newImportacaoTestClient(t)
	defer client.Close()
	limparParaTrava(t, client)

	execucaoID, err := AdquirirTrava(ctx, client, FonteAlmoco, "producao")
	if err != nil {
		t.Fatalf("AdquirirTrava: %v", err)
	}

	if err := MarcarEscritaIniciada(ctx, client, "outro-id"); err == nil {
		t.Fatal("esperava recusa: MarcarEscritaIniciada com id que não é o dono")
	}
	if err := MarcarEscritaIniciada(ctx, client, execucaoID); err != nil {
		t.Fatalf("MarcarEscritaIniciada: %v", err)
	}
	trava, err := lerTravaAtual(ctx, client)
	if err != nil {
		t.Fatalf("lendo trava: %v", err)
	}
	if !trava.EscritaIniciada {
		t.Error("escritaIniciada deveria ser true depois de MarcarEscritaIniciada")
	}

	verificarPosseCerta := NovaVerificacaoDePosse(client, execucaoID)
	verificarPosseErrada := NovaVerificacaoDePosse(client, "outro-id")
	txErr := client.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		if err := verificarPosseErrada(tx); err == nil {
			t.Error("esperava recusa: verificarPosse com id que não é o dono")
		}
		return verificarPosseCerta(tx)
	})
	if txErr != nil {
		t.Fatalf("verificarPosse (dono certo): %v", txErr)
	}

	if err := LiberarTrava(ctx, client, "outro-id"); err == nil {
		t.Fatal("esperava recusa: LiberarTrava com id que não é o dono")
	}
	if err := LiberarTrava(ctx, client, execucaoID); err != nil {
		t.Fatalf("LiberarTrava: %v", err)
	}
	if err := LiberarTrava(ctx, client, execucaoID); err != nil {
		t.Fatalf("LiberarTrava deveria ser idempotente sobre trava já ausente: %v", err)
	}
	if _, err := travaRef(client).Get(ctx); status.Code(err) != codes.NotFound {
		t.Errorf("trava deveria ter sido apagada, Get devolveu err=%v", err)
	}
}

// TestIntegration_Trava_GravarProcedencia prova o Passo 11b (Architect.md
// §D9/§D5, harden R1-W1): a procedência é gravada no registro de execução
// E importacaoControle/ultimaCarga_<fonte> passa a apontar para ele — só
// sob o dono certo da trava.
func TestIntegration_Trava_GravarProcedencia(t *testing.T) {
	ctx := context.Background()
	client := newImportacaoTestClient(t)
	defer client.Close()
	limparParaTrava(t, client)

	execucaoID, err := AdquirirTrava(ctx, client, FonteAlmoco, "producao")
	if err != nil {
		t.Fatalf("AdquirirTrava: %v", err)
	}

	proc := ProcedenciaCarga{ComTelefone: []string{"p1", "p2"}, SemTelefone: []string{"p3"}}

	if err := GravarProcedencia(ctx, client, "outro-id", FonteAlmoco, proc); err == nil {
		t.Fatal("esperava recusa: GravarProcedencia com id que não é o dono")
	}
	if err := GravarProcedencia(ctx, client, execucaoID, FonteAlmoco, proc); err != nil {
		t.Fatalf("GravarProcedencia: %v", err)
	}

	snap, err := execucaoRef(client, execucaoID).Get(ctx)
	if err != nil {
		t.Fatalf("lendo execução: %v", err)
	}
	gravada, _ := snap.Data()["procedencia"].(map[string]interface{})
	if gravada == nil {
		t.Fatal("procedência não foi gravada no registro de execução")
	}

	ultimaCarga, err := client.Collection(CollectionImportacaoControle).Doc(ultimaCargaDocID(FonteAlmoco)).Get(ctx)
	if err != nil {
		t.Fatalf("lendo ultimaCarga_almoco: %v", err)
	}
	if id, _ := ultimaCarga.Data()["execucaoId"].(string); id != execucaoID {
		t.Errorf("ultimaCarga_almoco.execucaoId = %q, esperava %q", id, execucaoID)
	}
}

// --- Passo 14: ResolverAtor (ator.go, Architect.md §D11) ---

func limparParaAtor(t *testing.T, client *firestore.Client) {
	t.Helper()
	clearImportacaoCollections1(t, client, CollectionImportacaoControle)
	clearImportacaoCollections1(t, client, pessoas.Collection)
	clearImportacaoCollections1(t, client, "audit")
}

// semearPessoaCrua planta um doc de pessoas/{id} direto (sem passar pelo
// Service) — os testes de ResolverAtor precisam controlar createdAt/
// createdBy/mergedInto livremente, inclusive combinações que o Service
// nunca produziria (tombstone com createdBy=="").
func semearPessoaCrua(t *testing.T, client *firestore.Client, id string, dados map[string]interface{}) {
	t.Helper()
	if _, err := client.Collection(pessoas.Collection).Doc(id).Set(context.Background(), dados); err != nil {
		t.Fatalf("semeando pessoa %s: %v", id, err)
	}
}

func TestIntegration_Ator_ReusaEAdotaLegado(t *testing.T) {
	ctx := context.Background()
	client := newImportacaoTestClient(t)
	defer client.Close()
	svc := pessoas.NewService(client)

	t.Run("Reusa", func(t *testing.T) {
		limparParaAtor(t, client)
		semearPessoaCrua(t, client, "p-viva", map[string]interface{}{
			"name": nomeAtorSintetico, "createdBy": "", "createdAt": time.Now().UTC(), "mergedInto": "",
		})
		if _, err := atorDocRef(client).Set(ctx, map[string]interface{}{"pessoaId": "p-viva"}); err != nil {
			t.Fatalf("semeando importacaoControle/ator: %v", err)
		}

		pr, err := ResolverAtor(ctx, client, svc)
		if err != nil {
			t.Fatalf("ResolverAtor: %v", err)
		}
		if pr.PessoaID != "p-viva" {
			t.Errorf("PessoaID = %q, esperava reusar %q", pr.PessoaID, "p-viva")
		}

		snap, err := atorDocRef(client).Get(ctx)
		if err != nil {
			t.Fatalf("relendo importacaoControle/ator: %v", err)
		}
		if id, _ := snap.Data()["pessoaId"].(string); id != "p-viva" {
			t.Errorf("importacaoControle/ator.pessoaId = %q depois do reuso, esperava inalterado %q", id, "p-viva")
		}
	})

	t.Run("AtorApontaParaTombstone_AdotaLegadoMaisAntigo", func(t *testing.T) {
		limparParaAtor(t, client)
		agora := time.Now().UTC()
		// A pessoa apontada por importacaoControle/ator virou tombstone —
		// não reusável (Architect.md §D11, "existe e está viva").
		semearPessoaCrua(t, client, "p-tombstone", map[string]interface{}{
			"name": nomeAtorSintetico, "createdBy": "", "createdAt": agora, "mergedInto": "outra-pessoa",
		})
		if _, err := atorDocRef(client).Set(ctx, map[string]interface{}{"pessoaId": "p-tombstone"}); err != nil {
			t.Fatalf("semeando importacaoControle/ator: %v", err)
		}
		// Duas legadas: a mais antiga deve ser adotada, não a mais nova.
		semearPessoaCrua(t, client, "legado-novo", map[string]interface{}{
			"name": nomeAtorSintetico, "createdBy": "", "createdAt": agora.Add(1 * time.Hour), "mergedInto": "",
		})
		semearPessoaCrua(t, client, "legado-antigo", map[string]interface{}{
			"name": nomeAtorSintetico, "createdBy": "", "createdAt": agora.Add(-1 * time.Hour), "mergedInto": "",
		})
		// Decoys que NÃO devem ser adotados: mesmo nome mas createdBy
		// preenchido (pessoa real, não órfã) e nome diferente com
		// createdBy=="".
		semearPessoaCrua(t, client, "pessoa-real-mesmo-nome", map[string]interface{}{
			"name": nomeAtorSintetico, "createdBy": "alguem", "createdAt": agora.Add(-2 * time.Hour), "mergedInto": "",
		})
		semearPessoaCrua(t, client, "outra-pessoa-sem-createdBy", map[string]interface{}{
			"name": "Fulano", "createdBy": "", "createdAt": agora.Add(-3 * time.Hour), "mergedInto": "",
		})

		pr, err := ResolverAtor(ctx, client, svc)
		if err != nil {
			t.Fatalf("ResolverAtor: %v", err)
		}
		if pr.PessoaID != "legado-antigo" {
			t.Errorf("PessoaID = %q, esperava adotar a mais antiga %q", pr.PessoaID, "legado-antigo")
		}

		snap, err := atorDocRef(client).Get(ctx)
		if err != nil {
			t.Fatalf("relendo importacaoControle/ator: %v", err)
		}
		if id, _ := snap.Data()["pessoaId"].(string); id != "legado-antigo" {
			t.Errorf("importacaoControle/ator.pessoaId = %q depois da adoção, esperava %q", id, "legado-antigo")
		}
	})

	t.Run("CriaQuandoNadaExisteParaReusarNemAdotar", func(t *testing.T) {
		limparParaAtor(t, client)

		pr, err := ResolverAtor(ctx, client, svc)
		if err != nil {
			t.Fatalf("ResolverAtor: %v", err)
		}
		if pr.PessoaID == "" {
			t.Fatal("esperava um PessoaID novo (bootstrap), veio vazio")
		}
		pSnap, err := client.Collection(pessoas.Collection).Doc(pr.PessoaID).Get(ctx)
		if err != nil {
			t.Fatalf("lendo a pessoa criada: %v", err)
		}
		if name, _ := pSnap.Data()["name"].(string); name != nomeAtorSintetico {
			t.Errorf("name da pessoa criada = %q, esperava %q", name, nomeAtorSintetico)
		}

		snap, err := atorDocRef(client).Get(ctx)
		if err != nil {
			t.Fatalf("lendo importacaoControle/ator: %v", err)
		}
		if id, _ := snap.Data()["pessoaId"].(string); id != pr.PessoaID {
			t.Errorf("importacaoControle/ator.pessoaId = %q, esperava apontar para a pessoa criada %q", id, pr.PessoaID)
		}
	})
}
