package migracaocontatos

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"cloud.google.com/go/firestore"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/jassg-to/e-vinha/backend/internal/audit"
	"github.com/jassg-to/e-vinha/backend/internal/importacao"
	"github.com/jassg-to/e-vinha/backend/internal/membros"
	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

// Textos FIXOS do audit: sem nenhum dígito de telefone (o audit é legível por
// admin e o valor cru original nunca vai para lá — Architect D9, R1-N4).
const (
	auditTextoPessoa = "contato padronizado para E.164 (migração de telefones)"
	auditTextoMembro = "telefone de filiação padronizado para E.164 (migração de telefones)"
)

// ErroImportadorEmAndamento: --aplicar recusa rodar com o importador com a
// trava na mão (R1-W2).
var ErroImportadorEmAndamento = errors.New(
	"o importador está em execução (há uma trava ativa em importacaoControle/trava) — " +
		"espere terminar, ou confirme que morreu, antes de aplicar a migração; nada foi gravado")

// ErroFalhas é devolvido (junto com o Relatorio) quando algum documento falhou.
var ErroFalhas = errors.New("a migração terminou com falhas em alguns documentos — veja o relatório; é seguro rodar de novo (idempotente)")

// Opcoes da execução. Aplicar == false é a SIMULAÇÃO (padrão do binário): lê e
// planeja, nunca escreve — nem renomeia nem cria/adota o ator.
type Opcoes struct {
	Aplicar bool

	// aposDocumento, só em testes: chamado depois de cada documento tratado,
	// permite simular uma execução interrompida (cancelar o contexto no meio).
	aposDocumento func(n int)
}

// Executar roda a migração. Em simulação devolve o relatório do que MUDARIA;
// com Aplicar, regrava documento a documento (uma RunTransaction por
// documento, replanejando dentro da transação — idempotente e seguro contra
// escrita concorrente) e devolve o relatório do que foi feito.
func Executar(ctx context.Context, fs *firestore.Client, opts Opcoes) (Relatorio, error) {
	var rel Relatorio
	var ator pessoas.Principal

	if opts.Aplicar {
		// Antes de qualquer escrita (inclusive resolver/renomear o ator).
		if emAndamento, _, err := importacao.TravaEmAndamento(ctx, fs); err != nil {
			return rel, err
		} else if emAndamento {
			return rel, ErroImportadorEmAndamento
		}
		var err error
		ator, err = resolverEPadronizarAtor(ctx, fs)
		if err != nil {
			return rel, err
		}
		rel.Ator = fmt.Sprintf("Pessoa sintética %q (id %s)", ator.Nome, ator.PessoaID)
	} else {
		desc, err := descreverAtor(ctx, fs)
		if err != nil {
			return rel, err
		}
		rel.Ator = desc
	}

	n := 0
	depois := func() {
		n++
		if opts.aposDocumento != nil {
			opts.aposDocumento(n)
		}
	}

	pessoasSnaps, err := fs.Collection(pessoas.Collection).Documents(ctx).GetAll()
	if err != nil {
		return rel, fmt.Errorf("lendo pessoas: %w", err)
	}
	for _, snap := range pessoasSnaps {
		if err := ctx.Err(); err != nil {
			return rel, fmt.Errorf("migração interrompida (retome rodando de novo): %w", err)
		}
		plano := PlanejarPessoa(camposPessoa(snap.Data()))
		if opts.Aplicar && (plano.Acao == AcaoNormalizarContato || plano.Acao == AcaoSoChaves) {
			p, err := aplicarPessoa(ctx, fs, ator, snap.Ref)
			if err != nil {
				if ctx.Err() != nil {
					return rel, fmt.Errorf("migração interrompida (retome rodando de novo): %w", ctx.Err())
				}
				rel.AdicionarFalha(pessoas.Collection, snap.Ref.ID)
				depois()
				continue
			}
			plano = p
		}
		rel.AdicionarPessoa(snap.Ref.ID, plano)
		depois()
	}

	membrosSnaps, err := fs.Collection(membros.Collection).Documents(ctx).GetAll()
	if err != nil {
		return rel, fmt.Errorf("lendo membros: %w", err)
	}
	for _, snap := range membrosSnaps {
		if err := ctx.Err(); err != nil {
			return rel, fmt.Errorf("migração interrompida (retome rodando de novo): %w", err)
		}
		tel, _ := snap.Data()["telefone"].(string)
		plano := PlanejarMembro(tel)
		if opts.Aplicar && plano.Acao == AcaoNormalizarContato {
			p, err := aplicarMembro(ctx, fs, ator, snap.Ref)
			if err != nil {
				if ctx.Err() != nil {
					return rel, fmt.Errorf("migração interrompida (retome rodando de novo): %w", ctx.Err())
				}
				rel.AdicionarFalha(membros.Collection, snap.Ref.ID)
				depois()
				continue
			}
			plano = p
		}
		rel.AdicionarMembro(snap.Ref.ID, plano)
		depois()
	}

	if rel.Pessoas.Falhas+rel.Membros.Falhas > 0 {
		return rel, ErroFalhas
	}
	return rel, nil
}

func camposPessoa(d map[string]interface{}) CamposPessoa {
	str := func(k string) string { v, _ := d[k].(string); return v }
	return CamposPessoa{
		Contact: str("contact"), PhoneKey: str("phoneKey"), PhoneKeyRev: str("phoneKeyRev"),
		UsernameKey: str("usernameKey"), MergedInto: str("mergedInto"),
	}
}

// aplicarPessoa regrava UMA Pessoa numa transação: lê, REPLANEJA com o que leu
// (outra escrita pode ter mudado o documento desde o snapshot do plano) e
// escreve com tx.Update de caminhos explícitos — nunca PessoaData inteiro, para
// não sobrescrever papéis/vínculos concorrentes (R1-W7). Devolve o plano
// efetivamente aplicado.
func aplicarPessoa(ctx context.Context, fs *firestore.Client, ator pessoas.Principal, ref *firestore.DocumentRef) (PlanoPessoa, error) {
	var aplicado PlanoPessoa
	err := fs.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		snap, err := tx.Get(ref)
		if err != nil {
			return err
		}
		plano := PlanejarPessoa(camposPessoa(snap.Data()))
		aplicado = plano
		switch plano.Acao {
		case AcaoNormalizarContato:
			now := time.Now().UTC()
			if err := tx.Update(ref, []firestore.Update{
				{Path: "contact", Value: plano.Novo.Contato},
				{Path: "phoneKey", Value: plano.Novo.PhoneKey},
				{Path: "phoneKeyRev", Value: plano.Novo.PhoneKeyRev},
				{Path: "usernameKey", Value: plano.Novo.UsernameKey},
				{Path: "updatedAt", Value: now},
			}); err != nil {
				return err
			}
			// Audit no MESMO commit (AD-002).
			return tx.Create(fs.Collection(audit.Collection).NewDoc(),
				audit.Data(ator.PessoaID, ator.Nome, "pessoa", ref.ID, auditTextoPessoa))
		case AcaoSoChaves:
			// Reparo de chave derivada: nada de negócio mudou — sem audit e sem
			// tocar updatedAt (R4, R1-N5).
			return tx.Update(ref, []firestore.Update{
				{Path: "phoneKey", Value: plano.Novo.PhoneKey},
				{Path: "phoneKeyRev", Value: plano.Novo.PhoneKeyRev},
				{Path: "usernameKey", Value: plano.Novo.UsernameKey},
			})
		default:
			return nil // mudou desde o plano: nada a fazer
		}
	})
	return aplicado, err
}

// aplicarMembro regrava `telefone` de UM Membro (e updatedAt), com audit no
// mesmo commit; mesma disciplina de aplicarPessoa.
func aplicarMembro(ctx context.Context, fs *firestore.Client, ator pessoas.Principal, ref *firestore.DocumentRef) (PlanoMembro, error) {
	var aplicado PlanoMembro
	err := fs.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		snap, err := tx.Get(ref)
		if err != nil {
			return err
		}
		tel, _ := snap.Data()["telefone"].(string)
		plano := PlanejarMembro(tel)
		aplicado = plano
		if plano.Acao != AcaoNormalizarContato {
			return nil
		}
		if err := tx.Update(ref, []firestore.Update{
			{Path: "telefone", Value: plano.Novo},
			{Path: "updatedAt", Value: time.Now().UTC()},
		}); err != nil {
			return err
		}
		return tx.Create(fs.Collection(audit.Collection).NewDoc(),
			audit.Data(ator.PessoaID, ator.Nome, "membro", ref.ID, auditTextoMembro))
	})
	return aplicado, err
}

// resolverEPadronizarAtor resolve a Pessoa sintética (reusa/adota/cria, como o
// importador) e, se ela ainda tem o nome antigo, a renomeia para "Migrações de
// sistema" via UpdatePessoa (recalcula nameFold; audit atômico). Idempotente:
// uma segunda execução não renomeia nem audita de novo. SÓ com --aplicar.
func resolverEPadronizarAtor(ctx context.Context, fs *firestore.Client) (pessoas.Principal, error) {
	svc := pessoas.NewService(fs)
	ator, err := importacao.ResolverAtor(ctx, fs, svc)
	if err != nil {
		return pessoas.Principal{}, fmt.Errorf("resolvendo a Pessoa-ator da migração: %w", err)
	}
	snap, err := fs.Collection(pessoas.Collection).Doc(ator.PessoaID).Get(ctx)
	if err != nil {
		return pessoas.Principal{}, fmt.Errorf("lendo a Pessoa-ator: %w", err)
	}
	nome, _ := snap.Data()["name"].(string)
	if importacao.EhNomeAtorSinteticoLegado(nome) {
		payload, _ := json.Marshal(importacao.NomeAtorSintetico)
		if _, err := svc.UpdatePessoa(ctx, ator, ator.PessoaID, pessoas.UpdatePessoaPayload{Name: payload}); err != nil {
			return pessoas.Principal{}, fmt.Errorf("renomeando a Pessoa-ator: %w", err)
		}
	}
	return ator, nil
}

// descreverAtor é o estado do ator para a SIMULAÇÃO, lido sem escrita
// (InspecionarAtor) — ResolverAtor escreveria nos casos adotar/criar.
func descreverAtor(ctx context.Context, fs *firestore.Client) (string, error) {
	est, err := importacao.InspecionarAtor(ctx, fs)
	if err != nil {
		return "", fmt.Errorf("inspecionando a Pessoa-ator: %w", err)
	}
	if est.Caso == importacao.AtorCria {
		return "nenhuma Pessoa-ator existe; uma seria criada ao aplicar", nil
	}
	renomear := ""
	snap, err := fs.Collection(pessoas.Collection).Doc(est.PessoaID).Get(ctx)
	if err != nil && status.Code(err) != codes.NotFound {
		return "", fmt.Errorf("lendo a Pessoa-ator: %w", err)
	}
	if err == nil {
		if nome, _ := snap.Data()["name"].(string); importacao.EhNomeAtorSinteticoLegado(nome) {
			renomear = "; seria renomeada para \"" + importacao.NomeAtorSintetico + "\""
		}
	}
	verbo := "seria reusada"
	if est.Caso == importacao.AtorAdota {
		verbo = "seria adotada"
	}
	return strings.TrimSpace(fmt.Sprintf("Pessoa-ator %s (id %s)%s", verbo, est.PessoaID, renomear)), nil
}
