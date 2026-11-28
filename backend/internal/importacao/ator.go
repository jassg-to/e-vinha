package importacao

import (
	"context"
	"fmt"
	"time"

	"cloud.google.com/go/firestore"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

// atorDocID é o nome fixo do documento que aponta o ator sintético único —
// importacaoControle/ator (Architect.md §D11/§Modelo de dados).
const atorDocID = "ator"

func atorDocRef(fs *firestore.Client) *firestore.DocumentRef {
	return fs.Collection(CollectionImportacaoControle).Doc(atorDocID)
}

// atorPrincipalDe monta o Principal do ator sintético em memória, com os
// quatro papéis fixos (Architect.md §D11, R1-W3) — mesmo shape que
// bootstrapAtor (executar.go) já monta hoje, reusado aqui para as três
// origens (reusa/adota/cria) devolverem sempre o mesmo Principal.
func atorPrincipalDe(pessoaID string) pessoas.Principal {
	return pessoas.Principal{
		PessoaID: pessoaID,
		Nome:     nomeAtorSintetico,
		Roles: map[string]string{
			"gestao": "admin", "almoco": "voluntario",
			"atendimento": "voluntario", "membros": "secretario",
		},
	}
}

// ResolverAtor devolve o Principal do ator sintético único (Architect.md
// §D11) — chamada com a trava na mão (§D9 passo 9), então sem corrida
// entre importadores:
//
//  1. importacaoControle/ator aponta para uma pessoa que existe e está viva
//     (mergedInto == "") → reusa;
//  2. senão, a pessoa mais antiga (createdAt) com ehNomeAtorSintetico(name)
//     (nome atual ou legado) e createdBy == "" → adota (cobre os atores que execuções "três
//     juntas" já criaram e o órfão de uma queda entre os passos 3 e 4);
//  3. senão, cria (bootstrapAtor, executar.go, o bootstrap de hoje).
//
// Nos casos 2 e 3, importacaoControle/ator é (re)gravado apontando para a
// pessoa escolhida — o caso 1 não regrava nada (já está correto).
func ResolverAtor(ctx context.Context, fs *firestore.Client, svc *pessoas.Service) (pessoas.Principal, error) {
	if pr, ok, err := atorReusavel(ctx, fs); err != nil {
		return pessoas.Principal{}, err
	} else if ok {
		return pr, nil
	}

	legadaID, achou, err := legadaMaisAntiga(ctx, fs)
	if err != nil {
		return pessoas.Principal{}, err
	}
	if achou {
		if err := gravarAtor(ctx, fs, legadaID); err != nil {
			return pessoas.Principal{}, err
		}
		return atorPrincipalDe(legadaID), nil
	}

	pr, err := bootstrapAtor(ctx, svc)
	if err != nil {
		return pessoas.Principal{}, err
	}
	if err := gravarAtor(ctx, fs, pr.PessoaID); err != nil {
		return pessoas.Principal{}, err
	}
	return pr, nil
}

// atorReusavel lê importacaoControle/ator e confere que a pessoa apontada
// existe e está viva — "" != não encontrado" e "tombstone" contam como
// "não reusável", nunca como erro (o chamador segue para o próximo caso).
func atorReusavel(ctx context.Context, fs *firestore.Client) (pessoas.Principal, bool, error) {
	snap, err := atorDocRef(fs).Get(ctx)
	if err != nil {
		if status.Code(err) == codes.NotFound {
			return pessoas.Principal{}, false, nil
		}
		return pessoas.Principal{}, false, fmt.Errorf("importacao: lendo importacaoControle/ator: %w", err)
	}
	id, _ := snap.Data()["pessoaId"].(string)
	if id == "" {
		return pessoas.Principal{}, false, nil
	}
	pSnap, err := fs.Collection(pessoas.Collection).Doc(id).Get(ctx)
	if err != nil {
		if status.Code(err) == codes.NotFound {
			return pessoas.Principal{}, false, nil
		}
		return pessoas.Principal{}, false, fmt.Errorf("importacao: lendo a pessoa do ator: %w", err)
	}
	if pessoas.MergedIntoFromSnap(pSnap) != "" {
		return pessoas.Principal{}, false, nil // tombstone — não reusa
	}
	return atorPrincipalDe(id), true, nil
}

// legadaMaisAntiga varre pessoas inteira (GetAll, mesma leitura de
// CarregarCatalogo, Architect.md §D4/§Modelo de dados: "igualdade num campo
// só" — o segundo filtro, createdBy == "", é feito em memória para não
// arriscar índice composto) e devolve o id da pessoa mais antiga com
// ehNomeAtorSintetico(name) (nome atual OU legado) e createdBy == "".
func legadaMaisAntiga(ctx context.Context, fs *firestore.Client) (id string, achou bool, err error) {
	snaps, err := fs.Collection(pessoas.Collection).Documents(ctx).GetAll()
	if err != nil {
		return "", false, fmt.Errorf("importacao: buscando ator legado: %w", err)
	}
	var melhorCreatedAt time.Time
	for _, snap := range snaps {
		d := snap.Data()
		name, _ := d["name"].(string)
		createdBy, _ := d["createdBy"].(string)
		if !ehNomeAtorSintetico(name) || createdBy != "" {
			continue
		}
		createdAt, _ := d["createdAt"].(time.Time)
		if !achou || createdAt.Before(melhorCreatedAt) {
			id, melhorCreatedAt, achou = snap.Ref.ID, createdAt, true
		}
	}
	return id, achou, nil
}

func gravarAtor(ctx context.Context, fs *firestore.Client, pessoaID string) error {
	if _, err := atorDocRef(fs).Set(ctx, map[string]interface{}{"pessoaId": pessoaID}); err != nil {
		return fmt.Errorf("importacao: gravando importacaoControle/ator: %w", err)
	}
	return nil
}

// CasoAtor diz qual dos três caminhos de ResolverAtor se aplicaria.
type CasoAtor string

const (
	// AtorReusa: importacaoControle/ator aponta para uma Pessoa viva.
	AtorReusa CasoAtor = "reusa"
	// AtorAdota: não há documento de controle utilizável, mas há uma Pessoa
	// sintética legada (createdBy == "") para adotar.
	AtorAdota CasoAtor = "adota"
	// AtorCria: nada a reusar nem adotar — ResolverAtor criaria uma Pessoa.
	AtorCria CasoAtor = "cria"
)

// EstadoAtor é o resultado de InspecionarAtor.
type EstadoAtor struct {
	Caso     CasoAtor
	PessoaID string // vazio quando Caso == AtorCria
}

// InspecionarAtor diz o que ResolverAtor FARIA, lendo sem escrever nada — nem
// gravarAtor nem bootstrapAtor. Existe para a simulação da migração de
// contatos (telefone-padrao-busca-final, R1-B2/R2-W5): ResolverAtor ESCREVE nos
// casos 2 e 3 e criaria uma Pessoa em produção num modo que promete não gravar.
// Compõe os mesmos leitores de ResolverAtor, então as duas não divergem.
func InspecionarAtor(ctx context.Context, fs *firestore.Client) (EstadoAtor, error) {
	if pr, ok, err := atorReusavel(ctx, fs); err != nil {
		return EstadoAtor{}, err
	} else if ok {
		return EstadoAtor{Caso: AtorReusa, PessoaID: pr.PessoaID}, nil
	}
	id, achou, err := legadaMaisAntiga(ctx, fs)
	if err != nil {
		return EstadoAtor{}, err
	}
	if achou {
		return EstadoAtor{Caso: AtorAdota, PessoaID: id}, nil
	}
	return EstadoAtor{Caso: AtorCria}, nil
}
