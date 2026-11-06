package admin

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

// fakeFonte é um fonteUsuarios controlado pelo teste: enviar() empurra
// eventoFonte para o canal que o hub está consumindo. Cada chamada a
// observar() conta em `calls` (prova de que o hub iniciou/reiniciou a fonte).
type fakeFonte struct {
	mu    sync.Mutex
	calls int
	ch    chan eventoFonte
}

func newFakeFonte() *fakeFonte {
	return &fakeFonte{ch: make(chan eventoFonte, 16)}
}

func (f *fakeFonte) observar(ctx context.Context) <-chan eventoFonte {
	f.mu.Lock()
	f.calls++
	f.mu.Unlock()

	out := make(chan eventoFonte)
	go func() {
		defer close(out)
		for {
			select {
			case ev, ok := <-f.ch:
				if !ok {
					return
				}
				select {
				case out <- ev:
				case <-ctx.Done():
					return
				}
			case <-ctx.Done():
				return
			}
		}
	}()
	return out
}

func (f *fakeFonte) enviar(ev eventoFonte) {
	f.ch <- ev
}

func (f *fakeFonte) chamadas() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

// fakeListador é um listador controlado pelo teste, sem Firestore.
type fakeListador struct {
	mu       sync.Mutex
	lista    []*PessoaUsuario
	err      error
	chamadas int
}

func (f *fakeListador) listarPessoasUsuario(ctx context.Context) ([]*PessoaUsuario, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.chamadas++
	return f.lista, f.err
}

func (f *fakeListador) setLista(l []*PessoaUsuario) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lista = l
}

func (f *fakeListador) setErr(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.err = err
}

func (f *fakeListador) numChamadas() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.chamadas
}

func esperarLista(t *testing.T, sub *assinatura) []*PessoaUsuario {
	t.Helper()
	select {
	case lista := <-sub.Listas:
		return lista
	case <-time.After(2 * time.Second):
		t.Fatal("timeout esperando lista do hub")
		return nil
	}
}

// TestImpressaoDeUserDoc_IgnoraLastLoginAt cobre o filtro de relevância (D2)
// como função pura: lastLoginAt sozinho não muda a impressão (login
// recorrente não é "mudança"); pessoaId diferente muda.
func TestImpressaoDeUserDoc_IgnoraLastLoginAt(t *testing.T) {
	a := &UserDoc{PessoaID: "p1", DisplayName: "Ana", Email: "ana@x.com", PhotoURL: "url", LastLoginAt: time.Now()}
	b := &UserDoc{PessoaID: "p1", DisplayName: "Ana", Email: "ana@x.com", PhotoURL: "url", LastLoginAt: time.Now().Add(time.Hour)}
	if impressaoDeUserDoc(a) != impressaoDeUserDoc(b) {
		t.Errorf("impressao deveria ser igual ignorando lastLoginAt: %v vs %v", impressaoDeUserDoc(a), impressaoDeUserDoc(b))
	}

	c := &UserDoc{PessoaID: "p2", DisplayName: "Ana", Email: "ana@x.com", PhotoURL: "url"}
	if impressaoDeUserDoc(a) == impressaoDeUserDoc(c) {
		t.Errorf("impressao deveria diferir quando pessoaId muda")
	}
}

// TestHub_PrimeiroInicioUltimoPara: o 1º assinante inicia a fonte, o último
// cancelar zera o hub (ativo() false) — sem linger.
func TestHub_PrimeiroInicioUltimoPara(t *testing.T) {
	fonte := newFakeFonte()
	list := &fakeListador{lista: []*PessoaUsuario{}}
	h := newHub(fonte, list, 10*time.Millisecond)

	if h.ativo() {
		t.Fatal("hub não deveria estar ativo sem assinantes")
	}

	_, cancel1 := h.assinar()
	if !h.ativo() {
		t.Fatal("hub deveria estar ativo com 1 assinante")
	}
	// observar() roda dentro da goroutine do worker, não em assinar() —
	// checar na hora é race (flake visto em 2026-09-27).
	deadline := time.Now().Add(1 * time.Second)
	for fonte.chamadas() != 1 {
		if time.Now().After(deadline) {
			t.Fatalf("esperava a fonte iniciada 1 vez, veio %d", fonte.chamadas())
		}
		time.Sleep(5 * time.Millisecond)
	}

	_, cancel2 := h.assinar()
	if fonte.chamadas() != 1 {
		t.Fatalf("2º assinante não deveria reiniciar a fonte, chamadas=%d", fonte.chamadas())
	}

	cancel1()
	if !h.ativo() {
		t.Fatal("hub deveria continuar ativo com 1 assinante restante")
	}

	cancel2()
	if h.ativo() {
		t.Fatal("hub deveria estar inativo após o último cancelar")
	}
}

// TestHub_RecalculoEsperaPronto cobre D3 "Partida sem janela cega": o
// recálculo do 1º assinante NÃO roda antes do sinal `pronto` da fonte, mesmo
// esperando mais que o debounce.
func TestHub_RecalculoEsperaPronto(t *testing.T) {
	fonte := newFakeFonte()
	list := &fakeListador{lista: []*PessoaUsuario{{PessoaID: "p1"}}}
	h := newHub(fonte, list, 20*time.Millisecond)

	sub, cancel := h.assinar()
	defer cancel()

	time.Sleep(100 * time.Millisecond)
	if list.numChamadas() != 0 {
		t.Fatalf("listador chamado antes do pronto: %d chamadas", list.numChamadas())
	}

	fonte.enviar(eventoFonte{pronto: true})

	lista := esperarLista(t, sub)
	if len(lista) != 1 || lista[0].PessoaID != "p1" {
		t.Fatalf("lista pós-pronto errada: %v", lista)
	}
	if list.numChamadas() != 1 {
		t.Fatalf("esperava 1 chamada ao listador, veio %d", list.numChamadas())
	}
}

// TestHub_MudancaRelevanteDisparaRecalculo: Added/mudança de pessoaId (aqui
// simulados via eventoFonte{mudou:true}, já filtrados pela fonte) disparam
// um novo recálculo depois do pronto.
func TestHub_MudancaRelevanteDisparaRecalculo(t *testing.T) {
	fonte := newFakeFonte()
	list := &fakeListador{lista: []*PessoaUsuario{{PessoaID: "p1"}}}
	h := newHub(fonte, list, 10*time.Millisecond)

	sub, cancel := h.assinar()
	defer cancel()
	fonte.enviar(eventoFonte{pronto: true})
	esperarLista(t, sub)

	list.setLista([]*PessoaUsuario{{PessoaID: "p2"}})
	fonte.enviar(eventoFonte{mudou: true})

	lista := esperarLista(t, sub)
	if len(lista) != 1 || lista[0].PessoaID != "p2" {
		t.Fatalf("lista pós-mudança errada: %v", lista)
	}
}

// TestHub_TresGatilhosDentroDoDebounceGeramUmaChamada: rajada de 3 eventos
// relevantes dentro da janela de debounce vira 1 chamada só ao listador.
func TestHub_TresGatilhosDentroDoDebounceGeramUmaChamada(t *testing.T) {
	fonte := newFakeFonte()
	list := &fakeListador{lista: []*PessoaUsuario{{PessoaID: "p1"}}}
	h := newHub(fonte, list, 60*time.Millisecond)

	sub, cancel := h.assinar()
	defer cancel()
	fonte.enviar(eventoFonte{pronto: true})
	esperarLista(t, sub)
	antes := list.numChamadas()

	fonte.enviar(eventoFonte{mudou: true})
	time.Sleep(10 * time.Millisecond)
	fonte.enviar(eventoFonte{mudou: true})
	time.Sleep(10 * time.Millisecond)
	fonte.enviar(eventoFonte{mudou: true})

	// > debounce (60ms) a partir do último gatilho, com folga.
	time.Sleep(300 * time.Millisecond)

	depois := list.numChamadas() - antes
	if depois != 1 {
		t.Fatalf("esperava exatamente 1 chamada nova ao listador, veio %d", depois)
	}

	lista := esperarLista(t, sub)
	if len(lista) != 1 || lista[0].PessoaID != "p1" {
		t.Fatalf("lista entregue pós-rajada errada: %v", lista)
	}
}

// TestHub_AssinanteLentoRecebeSoAUltimaLista: a caixa "último vence" não
// acumula — quem não consumiu a lista anterior recebe só a mais nova.
func TestHub_AssinanteLentoRecebeSoAUltimaLista(t *testing.T) {
	fonte := newFakeFonte()
	list := &fakeListador{}
	h := newHub(fonte, list, 15*time.Millisecond)

	sub, cancel := h.assinar()
	defer cancel()

	list.setLista([]*PessoaUsuario{{PessoaID: "primeira"}})
	fonte.enviar(eventoFonte{pronto: true})
	time.Sleep(150 * time.Millisecond) // a 1ª lista fica parada na caixa, sem ler

	list.setLista([]*PessoaUsuario{{PessoaID: "segunda"}})
	fonte.enviar(eventoFonte{mudou: true})
	time.Sleep(150 * time.Millisecond)

	lista := esperarLista(t, sub)
	if len(lista) != 1 || lista[0].PessoaID != "segunda" {
		t.Fatalf("esperava só a última lista (segunda), veio %v", lista)
	}
	select {
	case extra := <-sub.Listas:
		t.Fatalf("esperava só 1 lista pendente na caixa, veio extra: %v", extra)
	default:
	}
}

// TestHub_ErroDaFonteFechaAssinaturas: erro do listener (Next() sem ser
// cancelamento) é fail-loud — fecha Falhou de TODOS os assinantes e zera o
// hub.
func TestHub_ErroDaFonteFechaAssinaturas(t *testing.T) {
	fonte := newFakeFonte()
	list := &fakeListador{}
	h := newHub(fonte, list, 10*time.Millisecond)

	sub1, cancel1 := h.assinar()
	defer cancel1()
	sub2, cancel2 := h.assinar()
	defer cancel2()

	fonte.enviar(eventoFonte{err: errors.New("boom")})

	for i, sub := range []*assinatura{sub1, sub2} {
		select {
		case _, ok := <-sub.Falhou:
			if ok {
				t.Fatalf("assinante %d: esperava canal Falhou fechado, veio valor", i)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("assinante %d: timeout esperando Falhou fechar", i)
		}
	}
	if h.ativo() {
		t.Fatal("hub deveria zerar assinantes após falha do listener")
	}
}

// TestHub_ErroDoListadorFechaAssinaturas: erro do listador (não só da
// fonte) também é fail-loud.
func TestHub_ErroDoListadorFechaAssinaturas(t *testing.T) {
	fonte := newFakeFonte()
	list := &fakeListador{err: errors.New("firestore indisponível")}
	h := newHub(fonte, list, 10*time.Millisecond)

	sub, cancel := h.assinar()
	defer cancel()
	fonte.enviar(eventoFonte{pronto: true})

	select {
	case _, ok := <-sub.Falhou:
		if ok {
			t.Fatal("esperava canal Falhou fechado, veio valor")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timeout esperando Falhou fechar após erro do listador")
	}
}

// TestHub_SegundoAssinanteComFontepronto_RecebeListaSemEvento: com a fonte já
// pronto, um assinante novo recebe uma lista sem precisar de um evento novo.
func TestHub_SegundoAssinanteComFontepronto_RecebeListaSemEvento(t *testing.T) {
	fonte := newFakeFonte()
	list := &fakeListador{lista: []*PessoaUsuario{{PessoaID: "p1"}}}
	h := newHub(fonte, list, 10*time.Millisecond)

	sub1, cancel1 := h.assinar()
	defer cancel1()
	fonte.enviar(eventoFonte{pronto: true})
	esperarLista(t, sub1)

	sub2, cancel2 := h.assinar()
	defer cancel2()

	lista := esperarLista(t, sub2)
	if len(lista) != 1 {
		t.Fatalf("2º assinante recebeu lista errada: %v", lista)
	}
}
