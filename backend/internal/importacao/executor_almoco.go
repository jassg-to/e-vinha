package importacao

import (
	"context"
	"errors"
	"fmt"

	"github.com/jassg-to/e-vinha/backend/internal/almoco"
	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

// executorDeFonte é o contrato comum aos três executores (Architect.md
// §D1) — parsear, produzir as ocorrências de identidade (cada uma com o
// índice que a liga ao registro) e escrever os registros do módulo. Um
// tipo por fonte, cada um com SÓ o service do seu módulo (harden estrutural
// da Barreira 5, §D10): o executor do Almoço não tem como escrever em
// Atendimento porque não tem uma referência para o service dele.
type executorDeFonte interface {
	Fonte() Fonte
	Parsear(fonte FonteLida, rel *Relatorio) error
	Ocorrencias() []OcorrenciaIdentidade
	Escrever(ctx context.Context, pr pessoas.Principal, pessoaDe func(idxOcorrencia int) string, verificarPosse func() error, obs *observadorDeGuarda, rel *Relatorio) error
}

// executorAlmoco absorve escreverAlmoco (executar.go) — este arquivo COPIA
// a lógica em vez de apagar a antiga: executar.go só é reescrito no Passo
// 19 (tasks.md, "Camada: executores... não apagam de executar.go").
type executorAlmoco struct {
	svc     *almoco.Service
	eventos []EventoAlmoco

	ocorrencias []OcorrenciaIdentidade
	// idxReserva[e][r] é o índice em `ocorrencias` correspondente a
	// eventos[e].Reservas[r] — atribuído em Parsear, no momento em que a
	// ocorrência é montada (Architect.md §D1), nunca por um contador
	// sequencial separado em Escrever (o que desalinharia se a ordem de
	// iteração divergisse por qualquer motivo).
	idxReserva [][]int
}

// novoExecutorAlmoco constrói o executor do Almoço com SÓ o service do seu
// módulo (Architect.md §D1).
func novoExecutorAlmoco(svc *almoco.Service) *executorAlmoco {
	return &executorAlmoco{svc: svc}
}

func (e *executorAlmoco) Fonte() Fonte { return FonteAlmoco }

// Parsear roda ParseAlmoco (sem mudança de regra, Architect.md §D1) e monta
// as ocorrências de identidade — uma por reserva, Papel "reservante" —
// guardando o índice de cada uma em idxReserva, na mesma ordem que Escrever
// itera (eventos, depois reservas de cada evento).
func (e *executorAlmoco) Parsear(fonte FonteLida, rel *Relatorio) error {
	if len(fonte.Abas) == 0 {
		return fmt.Errorf("importacao: fonte \"almoco\" sem lista de abas — bug de quem montou FonteLida")
	}
	// Só a primeira aba visível chega aqui (AD-071, §D15) — BuscarFonte já
	// baixou só ela.
	eventos, err := ParseAlmoco(fonte.Planilha, "almoco", fonte.Abas[0])
	if err != nil {
		return err
	}
	for _, ev := range eventos {
		rel.Recusas = append(rel.Recusas, ev.Ocorrencias...)
		// UltimoEvento SAIU do Relatorio (Passo 18, Architect.md §D14):
		// servia só para montar o desafio antigo (GerarDesafio(total,
		// ultimoEvento)) — o desafio novo (Passo 12) não depende de data de
		// evento nenhuma.
		rel.Avisos = append(rel.Avisos, fmt.Sprintf("almoco: aba %q aceita como evento de %s", ev.Aba, ev.Data))
	}
	e.eventos = eventos

	e.idxReserva = make([][]int, len(eventos))
	for ei, ev := range eventos {
		e.idxReserva[ei] = make([]int, len(ev.Reservas))
		for ri, r := range ev.Reservas {
			idx := len(e.ocorrencias)
			e.ocorrencias = append(e.ocorrencias, OcorrenciaIdentidade{
				Coord: r.Coord, Origem: "almoco", Papel: "reservante", NomeCru: r.Nome, TelefoneCru: r.Contato,
			})
			e.idxReserva[ei][ri] = idx
		}
	}
	return nil
}

func (e *executorAlmoco) Ocorrencias() []OcorrenciaIdentidade { return e.ocorrencias }

// Escrever é a cópia de escreverAlmoco (executar.go), adaptada à
// assinatura de executorDeFonte: pessoaIDPara() sequencial vira
// pessoaDe(idxReserva[ei][ri]); ganha verificarPosse a cada 100 escritas de
// módulo (Architect.md §D1/§D8); e a colisão MsgPessoaDuplicadaNoEvento
// (Architect.md §D13) vira Ocorrencia de recusa, no MESMO padrão de
// MsgReservaSemItem — não aborta a carga.
func (e *executorAlmoco) Escrever(
	ctx context.Context, pr pessoas.Principal, pessoaDe func(int) string, verificarPosse func() error,
	obs *observadorDeGuarda, rel *Relatorio,
) error {
	escritas := 0
	contarEscrita := func() error {
		escritas++
		if verificarPosse != nil && escritas%100 == 0 {
			return verificarPosse()
		}
		return nil
	}

	for ei, ev := range e.eventos {
		obs.ObservarCoordenada(Coordenada{Arquivo: ev.Arquivo, Aba: ev.Aba, Linha: 1})
		meat, vegan := capacidadePadrao2026.MeatCapacity, capacidadePadrao2026.VeganCapacity
		criado, err := e.svc.CreateEvento(ctx, pr, almoco.CreateEventoPayload{
			Date: ev.Data, PrecoAdulto: &ev.PrecoAdulto, PrecoInfantil: &ev.PrecoInfantil,
			PrecoPote: &ev.PrecoPote, PrecoTakeoutCompleto: &ev.PrecoTakeoutCompleto,
			MeatCapacity: &meat, VeganCapacity: &vegan,
		})
		if err != nil {
			return fmt.Errorf("importacao: criando evento %s: %w", ev.Data, err)
		}
		rel.Contagens["eventos"]++

		existentes, err := e.svc.ListProdutos(ctx, pr.Roles, criado.ID)
		if err != nil {
			return fmt.Errorf("importacao: listando produtos do evento %s: %w", ev.Data, err)
		}
		produtoIDPorNome := map[string]string{}
		for _, p := range existentes {
			produtoIDPorNome[p.Name] = p.ID
		}
		nomesUsados := map[string]bool{}
		for _, r := range ev.Reservas {
			for _, prod := range r.Produtos {
				nomesUsados[prod.Nome] = true
			}
		}
		for _, nome := range nomesProdutosAlmoco {
			if !nomesUsados[nome] {
				continue
			}
			if _, ja := produtoIDPorNome[nome]; ja {
				continue
			}
			preco, ok := ev.PrecosProdutos[nome]
			if !ok {
				return fmt.Errorf("importacao: produto %s do evento %s sem preço lido da planilha", nome, ev.Data)
			}
			remaining := -1
			p, err := e.svc.CreateProduto(ctx, pr, criado.ID, almoco.CreateProdutoPayload{
				Name: nome, Category: "bebida", Price: &preco, Remaining: &remaining,
			})
			if err != nil {
				return fmt.Errorf("importacao: criando produto %s no evento %s: %w", nome, ev.Data, err)
			}
			produtoIDPorNome[nome] = p.ID
			rel.Contagens["produtos"]++
		}

		for ri, r := range ev.Reservas {
			pessoaID := pessoaDe(e.idxReserva[ei][ri])
			obs.ObservarCoordenada(r.Coord)

			var items []almoco.ReservaItemPayload
			for _, it := range r.Items {
				items = append(items, almoco.ReservaItemPayload{Type: it.Type, Categoria: it.Categoria, Quantidade: it.Quantidade})
			}
			var produtoItems []almoco.ProductItemPayload
			for _, prod := range r.Produtos {
				id, ok := produtoIDPorNome[prod.Nome]
				if !ok {
					continue
				}
				produtoItems = append(produtoItems, almoco.ProductItemPayload{ProdutoID: id, Quantity: prod.Quantidade})
			}

			reserva, err := e.svc.CreateReserva(ctx, pr, criado.ID, almoco.ReservaPayload{
				Items: items, ProductItems: produtoItems, ExtraCharge: r.ExtraCargo,
				PessoaID: rawPessoaID(pessoaID),
				// Force: true — mesmo motivo de sempre (Architect.md §D5 da
				// spec-mãe): a capacidade é estimativa, dois dos cinco
				// eventos reais importam com meatRemaining negativo por
				// construção.
				Force: true,
			})
			if err != nil {
				var httpErr *almoco.HTTPError
				if errors.As(err, &httpErr) {
					switch httpErr.Message {
					case almoco.MsgReservaSemItem:
						rel.Recusas = append(rel.Recusas, NovaOcorrencia(r.Coord, MotivoReservaSemItem, ""))
						continue
					case almoco.MsgPessoaDuplicadaNoEvento:
						// Architect.md §D13: colisão provocada pela ligação a
						// pessoa existente — recusa, não aborta a carga.
						rel.Recusas = append(rel.Recusas, NovaOcorrencia(r.Coord, MotivoPessoaDuplicadaNoEvento, ""))
						continue
					}
				}
				return fmt.Errorf("importacao: criando reserva em %s: %w", ev.Data, err)
			}
			rel.Contagens["reservas"]++
			if err := contarEscrita(); err != nil {
				return err
			}

			if len(r.Pagamentos) > 0 {
				var payments []almoco.Payment
				for _, pg := range r.Pagamentos {
					payments = append(payments, almoco.Payment{Method: pg.Metodo, Amount: pg.Centavos})
				}
				if _, err := e.svc.RegisterPayment(ctx, pr, criado.ID, reserva.ID, almoco.RegisterPaymentPayload{Payments: payments}); err != nil {
					return fmt.Errorf("importacao: registrando pagamento em %s: %w", ev.Data, err)
				}
			}

			if r.Checkin {
				quando, err := checkinAoMeioDia(ev.Data)
				if err != nil {
					return err
				}
				if _, err := e.svc.SetCheckinEm(ctx, pr, criado.ID, reserva.ID, quando); err != nil {
					return fmt.Errorf("importacao: check-in em %s: %w", ev.Data, err)
				}
			}
		}
	}
	return nil
}
