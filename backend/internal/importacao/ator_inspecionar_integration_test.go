package importacao

import (
	"context"
	"testing"
	"time"

	"cloud.google.com/go/firestore"

	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

// InspecionarAtor e TravaEmAndamento (telefone-padrao-busca-final, passo 13a):
// leitores SÓ-LEITURA exportados para a migração de contatos.

func contarDocs(t *testing.T, client *firestore.Client, col string) int {
	t.Helper()
	snaps, err := client.Collection(col).Documents(context.Background()).GetAll()
	if err != nil {
		t.Fatalf("listar %s: %v", col, err)
	}
	return len(snaps)
}

func TestIntegration_InspecionarAtor_TresCasosSemEscrever(t *testing.T) {
	ctx := context.Background()
	client := newImportacaoTestClient(t)
	defer client.Close()

	t.Run("Cria: banco sem ator continua sem ator", func(t *testing.T) {
		limparParaAtor(t, client)
		est, err := InspecionarAtor(ctx, client)
		if err != nil {
			t.Fatalf("InspecionarAtor: %v", err)
		}
		if est.Caso != AtorCria || est.PessoaID != "" {
			t.Errorf("estado = %+v, esperava cria sem id", est)
		}
		if n := contarDocs(t, client, pessoas.Collection); n != 0 {
			t.Errorf("InspecionarAtor criou %d Pessoa(s)", n)
		}
		if _, err := atorDocRef(client).Get(ctx); err == nil {
			t.Error("InspecionarAtor gravou importacaoControle/ator")
		}
	})

	t.Run("Reusa: documento de controle aponta para Pessoa viva", func(t *testing.T) {
		limparParaAtor(t, client)
		semearPessoaCrua(t, client, "p-viva", map[string]interface{}{
			"name": nomeAtorSinteticoLegado, "createdBy": "", "createdAt": time.Now().UTC(), "mergedInto": "",
		})
		if _, err := atorDocRef(client).Set(ctx, map[string]interface{}{"pessoaId": "p-viva"}); err != nil {
			t.Fatalf("semear controle: %v", err)
		}
		est, err := InspecionarAtor(ctx, client)
		if err != nil {
			t.Fatalf("InspecionarAtor: %v", err)
		}
		if est.Caso != AtorReusa || est.PessoaID != "p-viva" {
			t.Errorf("estado = %+v, esperava reusa p-viva", est)
		}
	})

	t.Run("Adota: sem controle, legado de nome antigo e de nome novo (mais antigo vence)", func(t *testing.T) {
		limparParaAtor(t, client)
		agora := time.Now().UTC()
		semearPessoaCrua(t, client, "legado-novo-nome", map[string]interface{}{
			"name": nomeAtorSintetico, "createdBy": "", "createdAt": agora, "mergedInto": "",
		})
		semearPessoaCrua(t, client, "legado-nome-antigo", map[string]interface{}{
			"name": nomeAtorSinteticoLegado, "createdBy": "", "createdAt": agora.Add(-time.Hour), "mergedInto": "",
		})
		est, err := InspecionarAtor(ctx, client)
		if err != nil {
			t.Fatalf("InspecionarAtor: %v", err)
		}
		if est.Caso != AtorAdota || est.PessoaID != "legado-nome-antigo" {
			t.Errorf("estado = %+v, esperava adota legado-nome-antigo", est)
		}
		if _, err := atorDocRef(client).Get(ctx); err == nil {
			t.Error("InspecionarAtor gravou importacaoControle/ator ao adotar")
		}
	})
}

func TestIntegration_TravaEmAndamento(t *testing.T) {
	ctx := context.Background()
	client := newImportacaoTestClient(t)
	defer client.Close()
	limparParaTrava(t, client)

	em, _, err := TravaEmAndamento(ctx, client)
	if err != nil {
		t.Fatalf("sem trava não pode ser erro: %v", err)
	}
	if em {
		t.Fatal("sem documento de trava, esperava false")
	}

	semearTrava(t, client, "exec-1", FonteAlmoco, true)
	em, trava, err := TravaEmAndamento(ctx, client)
	if err != nil {
		t.Fatalf("TravaEmAndamento: %v", err)
	}
	if !em || trava.ExecucaoID != "exec-1" || trava.Fonte != string(FonteAlmoco) {
		t.Errorf("em=%v trava=%+v, esperava ativa exec-1/almoco", em, trava)
	}
}
