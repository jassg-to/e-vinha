package importacao

import (
	"context"
	"fmt"

	"cloud.google.com/go/firestore"

	"github.com/jassg-to/e-vinha/backend/internal/audit"
	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

// VerificarPosseNaTransacao confere, DENTRO de uma transação já aberta, que
// quem está rodando o reset ainda é o dono da trava (Architect.md §D3,
// harden R1-W4) — chamada como a PRIMEIRA operação de cada lote. Recebe a
// própria *firestore.Transaction para poder fazer o tx.Get() da trava sem
// abrir uma segunda transação (o que reintroduziria a janela que o harden
// fechou). A implementação real mora em trava.go (Passo 13, que fecha
// sobre a referência da trava e o execucaoId); os testes sem trava
// (reset_integration_test.go) injetam uma versão fake.
type VerificarPosseNaTransacao func(tx *firestore.Transaction) error

// ContagemReset é a contagem de documentos apagados por coleção — vai para
// `apagados` no registro de execução (Architect.md §D3).
type ContagemReset map[string]int

const tamanhoLoteReset = 200

// resetarModulo apaga TODO o dado do módulo de `fonte` (Architect.md §D3):
// lista via collection group as subcoleções (reservas/produtos do Almoço) e
// via coleção de topo o resto, filhos ANTES de pais, e apaga em lotes de
// até 200 documentos — cada lote é UMA TRANSAÇÃO que primeiro confere a
// posse (verificarPosse) e depois faz até 200 pares (delete + audit) no
// mesmo commit (AD-002). Se um lote falhar (posse perdida, contenção
// esgotada), os lotes JÁ commitados ficam apagados — não há rollback do
// reset como um todo, e isso é aceito (Architect.md §D3, "atomicidade do
// reset como um todo: não existe").
func resetarModulo(ctx context.Context, fs *firestore.Client, pr pessoas.Principal, execucaoID string, fonte Fonte, verificarPosse VerificarPosseNaTransacao) (ContagemReset, error) {
	descritores := DescritoresPorFonte[fonte]

	type refParaApagar struct {
		ref        *firestore.DocumentRef
		entityType string
		colecao    string
	}

	listar := func(d DescritorColecao) ([]refParaApagar, error) {
		var docs []*firestore.DocumentSnapshot
		var err error
		if d.CollectionGroup {
			docs, err = fs.CollectionGroup(d.Colecao).Documents(ctx).GetAll()
		} else {
			docs, err = fs.Collection(d.Colecao).Documents(ctx).GetAll()
		}
		if err != nil {
			return nil, fmt.Errorf("importacao: listando %q para reset: %w", d.Colecao, err)
		}
		out := make([]refParaApagar, len(docs))
		for i, snap := range docs {
			out[i] = refParaApagar{ref: snap.Ref, entityType: d.EntityType, colecao: d.Colecao}
		}
		return out, nil
	}

	// Filhos (subcoleções, via collection group) ANTES de pais (coleções de
	// topo) — Architect.md §D3.
	var paraApagar []refParaApagar
	for _, d := range descritores {
		if !d.CollectionGroup {
			continue
		}
		refs, err := listar(d)
		if err != nil {
			return nil, err
		}
		paraApagar = append(paraApagar, refs...)
	}
	for _, d := range descritores {
		if d.CollectionGroup {
			continue
		}
		refs, err := listar(d)
		if err != nil {
			return nil, err
		}
		paraApagar = append(paraApagar, refs...)
	}

	contagem := ContagemReset{}
	mensagem := fmt.Sprintf("apagado pelo reset do módulo %s (importação %s)", fonte, execucaoID)

	for inicio := 0; inicio < len(paraApagar); inicio += tamanhoLoteReset {
		fim := inicio + tamanhoLoteReset
		if fim > len(paraApagar) {
			fim = len(paraApagar)
		}
		lote := paraApagar[inicio:fim]

		err := fs.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
			if err := verificarPosse(tx); err != nil {
				return err
			}
			for _, item := range lote {
				if err := tx.Delete(item.ref); err != nil {
					return err
				}
				if err := tx.Create(fs.Collection(audit.Collection).NewDoc(),
					audit.Data(pr.PessoaID, pr.Nome, item.entityType, item.ref.ID, mensagem)); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return contagem, fmt.Errorf("importacao: reset do módulo %s, lote [%d,%d): %w", fonte, inicio, fim, err)
		}
		for _, item := range lote {
			contagem[item.colecao]++
		}
	}

	return contagem, nil
}
