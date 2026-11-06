package admin

import (
	"context"
	"log"
	"sync"
	"time"

	"cloud.google.com/go/firestore"
)

// hubDebounceDefault é o intervalo padrão do worker único do hub entre um
// gatilho e o recálculo (D3): SyncUser e VincularLogin tocam mais de um doc,
// então um debounce evita recalcular duas vezes para a mesma mutação.
const hubDebounceDefault = 300 * time.Millisecond

// impressao é a projeção de users/{uid} que decide se uma mudança é
// relevante para o painel (D2): pessoaId, displayName, email e photoURL. Uma
// mudança em lastLoginAt (login recorrente) não muda a impressão e por isso
// é descartada — não é "conta nova" nem alteração visível.
type impressao struct {
	pessoaID    string
	displayName string
	email       string
	photoURL    string
}

func impressaoDeUserDoc(u *UserDoc) impressao {
	return impressao{pessoaID: u.PessoaID, displayName: u.DisplayName, email: u.Email, photoURL: u.PhotoURL}
}

// listador é a única dependência de leitura do hub — satisfeita por
// (*Service).listarPessoasUsuario. Interface pequena para o teste do passo 7
// injetar um fake sem Firestore.
type listador interface {
	listarPessoasUsuario(ctx context.Context) ([]*PessoaUsuario, error)
}

// eventoFonte é o que fonteUsuarios manda pro hub a cada evento do listener.
type eventoFonte struct {
	pronto bool // primeiro snapshot consumido — só população, não mudança
	mudou  bool // Added/Removed sempre; Modified só se a impressão mudou
	err    error
}

// fonteUsuarios inicia o watch da coleção users e entrega eventos por canal.
// Implementação Firestore real abaixo; o teste do passo 7 usa um fake.
type fonteUsuarios interface {
	// observar roda até ctx ser cancelado ou ocorrer erro definitivo. Manda
	// eventoFonte pro canal devolvido; fecha o canal ao sair.
	observar(ctx context.Context) <-chan eventoFonte
}

// fonteUsuariosFirestore é a implementação real com
// fs.Collection("users").Snapshots(ctx). AD-011: usa sempre o
// *firestore.Client injetado, nunca cria cliente próprio.
type fonteUsuariosFirestore struct {
	fs *firestore.Client
}

func (f *fonteUsuariosFirestore) observar(ctx context.Context) <-chan eventoFonte {
	out := make(chan eventoFonte, 1)
	go func() {
		defer close(out)

		it := f.fs.Collection("users").Snapshots(ctx)
		defer it.Stop() // D3/R1-W3: só este goroutine (o que chama Next) chama Stop.

		impressoes := map[string]impressao{}
		primeiro := true

		for {
			snap, err := it.Next()
			if err != nil {
				if ctx.Err() != nil {
					return // cancelamento — sai em silêncio (D3)
				}
				select {
				case out <- eventoFonte{err: err}:
				case <-ctx.Done():
				}
				return
			}

			if primeiro {
				primeiro = false
				for _, dc := range snap.Changes {
					impressoes[dc.Doc.Ref.ID] = impressaoDeUserDoc(snapToUserDoc(dc.Doc))
				}
				select {
				case out <- eventoFonte{pronto: true}:
				case <-ctx.Done():
					return
				}
				continue
			}

			relevante := false
			for _, dc := range snap.Changes {
				switch dc.Kind {
				case firestore.DocumentAdded:
					impressoes[dc.Doc.Ref.ID] = impressaoDeUserDoc(snapToUserDoc(dc.Doc))
					relevante = true
				case firestore.DocumentRemoved:
					delete(impressoes, dc.Doc.Ref.ID)
					relevante = true
				case firestore.DocumentModified:
					nova := impressaoDeUserDoc(snapToUserDoc(dc.Doc))
					if impressoes[dc.Doc.Ref.ID] != nova {
						impressoes[dc.Doc.Ref.ID] = nova
						relevante = true
					}
				}
			}
			if !relevante {
				continue
			}
			select {
			case out <- eventoFonte{mudou: true}:
			case <-ctx.Done():
				return
			}
		}
	}()
	return out
}

// caixa é um canal de capacidade 1 "último vence": se o assinante não
// consumiu a lista anterior, ela é substituída pela nova (D3).
type caixa struct {
	ch chan []*PessoaUsuario
}

func novaCaixa() *caixa {
	return &caixa{ch: make(chan []*PessoaUsuario, 1)}
}

// entregar substitui o conteúdo pendente por lista, sem bloquear.
func (c *caixa) entregar(lista []*PessoaUsuario) {
	for {
		select {
		case c.ch <- lista:
			return
		default:
			select {
			case <-c.ch:
			default:
			}
		}
	}
}

// assinatura é o que assinar() devolve: o canal de listas ("último vence") e
// um canal fechado quando o hub sinaliza falha (erro do listener ou do
// listador) — a sessão trata como fail-loud e encerra com event: erro.
type assinatura struct {
	Listas <-chan []*PessoaUsuario
	Falhou <-chan struct{}
}

// hub é o listener por instância (D3): um fs.Collection("users").Snapshots
// compartilhado, contagem de referências, worker único serializando todo
// recálculo com debounce, e uma caixa "último vence" por assinante.
type hub struct {
	fonte    fonteUsuarios
	lista    listador
	debounce time.Duration

	mu          sync.Mutex
	assinantes  map[*caixa]struct{}
	cancelFonte context.CancelFunc
	falhaCh     chan struct{}
	pronto      bool
	gatilhoCh   chan struct{} // gatilho externo (assinante novo) pro worker
}

func newHub(fonte fonteUsuarios, lista listador, debounce time.Duration) *hub {
	return &hub{
		fonte:      fonte,
		lista:      lista,
		debounce:   debounce,
		assinantes: map[*caixa]struct{}{},
	}
}

// ativo devolve true enquanto houver ao menos 1 assinante (fonte + worker
// rodando). Usado só em teste (R5).
func (h *hub) ativo() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.assinantes) > 0
}

// assinar registra um novo assinante. O primeiro inicia a fonte (ctx derivado
// de context.Background(), nunca do request — D3) e o worker; os demais só
// pedem um recálculo (pendente até pronto==true, D3 "Partida sem janela
// cega"). A função devolvida cancela a assinatura; o último cancelamento pára
// a fonte e o worker, sem linger.
func (h *hub) assinar() (*assinatura, func()) {
	h.mu.Lock()
	c := novaCaixa()
	primeiro := len(h.assinantes) == 0
	h.assinantes[c] = struct{}{}

	if primeiro {
		h.falhaCh = make(chan struct{})
		h.gatilhoCh = make(chan struct{}, 1)
		h.pronto = false
		ctx, cancel := context.WithCancel(context.Background())
		h.cancelFonte = cancel
		go h.rodarWorker(ctx, cancel, h.gatilhoCh, h.falhaCh)
		log.Printf("admin: hub de tempo real iniciado (assinantes=1)")
	} else {
		select {
		case h.gatilhoCh <- struct{}{}:
		default:
		}
	}
	falhaCh := h.falhaCh
	h.mu.Unlock()

	sub := &assinatura{Listas: c.ch, Falhou: falhaCh}
	cancelar := func() { h.cancelar(c) }
	return sub, cancelar
}

func (h *hub) cancelar(c *caixa) {
	h.mu.Lock()
	if _, ok := h.assinantes[c]; !ok {
		h.mu.Unlock()
		return
	}
	delete(h.assinantes, c)
	restantes := len(h.assinantes)
	cancel := h.cancelFonte
	h.mu.Unlock()

	if restantes == 0 && cancel != nil {
		cancel()
		log.Printf("admin: hub de tempo real parado (0 assinantes)")
	}
}

// rodarWorker é o goroutine único que serializa todo recálculo: consome
// eventos da fonte e gatilhos externos (assinante novo), mantém um único
// timer de debounce (rearmado a cada gatilho, nunca dois recálculos
// concorrentes) e, quando o timer dispara com a fonte já pronto, chama o
// listador e entrega o resultado a todos os assinantes atuais.
//
// O `defer cancel()` garante que nenhum caminho de saída (erro, ctx
// cancelado, canal da fonte fechado) deixa a fonte Firestore presa: mesmo
// numa falha do listador (fonte ainda viva), o cancelamento aqui é quem
// encerra o goroutine de Next() da fonte.
func (h *hub) rodarWorker(ctx context.Context, cancel context.CancelFunc, gatilhoExterno <-chan struct{}, falhaCh chan struct{}) {
	defer cancel()

	eventos := h.fonte.observar(ctx)

	var timer *time.Timer
	var timerC <-chan time.Time
	armar := func() {
		if timer == nil {
			timer = time.NewTimer(h.debounce)
			timerC = timer.C
			return
		}
		if !timer.Stop() {
			select {
			case <-timer.C:
			default:
			}
		}
		timer.Reset(h.debounce)
		timerC = timer.C
	}
	defer func() {
		if timer != nil {
			timer.Stop()
		}
	}()

	for {
		select {
		case <-ctx.Done():
			return

		case ev, ok := <-eventos:
			if !ok {
				return
			}
			if ev.err != nil {
				h.sinalizarFalha(falhaCh)
				return
			}
			if ev.pronto {
				h.mu.Lock()
				h.pronto = true
				h.mu.Unlock()
				armar()
			} else if ev.mudou {
				armar()
			}

		case <-gatilhoExterno:
			armar()

		case <-timerC:
			timerC = nil
			h.mu.Lock()
			pronto := h.pronto
			h.mu.Unlock()
			if !pronto {
				// D3 "Partida sem janela cega": recálculo pedido antes do 1º
				// snapshot da fonte fica sem efeito — o sinal `pronto` (quando
				// chegar) rearma o timer e o recálculo roda então.
				continue
			}
			lista, err := h.lista.listarPessoasUsuario(ctx)
			if err != nil {
				if ctx.Err() != nil {
					return
				}
				h.sinalizarFalha(falhaCh)
				return
			}
			h.mu.Lock()
			for c := range h.assinantes {
				c.entregar(lista)
			}
			h.mu.Unlock()
		}
	}
}

// sinalizarFalha fecha falhaCh (todos os assinantes leem <-Falhou fechado) e
// zera o estado do hub — inclusive pronto — para que o próximo assinante
// reinicie tudo do zero (fail-loud, D3).
func (h *hub) sinalizarFalha(falhaCh chan struct{}) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.falhaCh != falhaCh {
		return // já zerado por outro caminho (cancelamento concorrente)
	}
	log.Printf("admin: hub de tempo real falhou (assinantes=%d)", len(h.assinantes))
	close(falhaCh)
	h.assinantes = map[*caixa]struct{}{}
	h.pronto = false
	h.falhaCh = nil
	h.cancelFonte = nil
}
