package admin

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

// registroEvento é um evento (ou ping, representado com nome "ping")
// capturado pelo fakeSink, na ordem em que a sessão os emitiu.
type registroEvento struct {
	nome string
	data any
}

// fakeSink é um EventoSink controlado pelo teste: grava tudo em ch (para
// esperarEvento/esperarSemEvento) e pode ser configurado para falhar num
// nome específico ("ping" para o heartbeat).
type fakeSink struct {
	mu       sync.Mutex
	eventos  []registroEvento
	ch       chan registroEvento
	falharEm string
	falha    error
}

func newFakeSink() *fakeSink {
	return &fakeSink{ch: make(chan registroEvento, 64)}
}

func (s *fakeSink) Evento(nome string, data any) error {
	s.mu.Lock()
	falhar := s.falharEm == nome
	err := s.falha
	s.mu.Unlock()
	if falhar {
		return err
	}
	reg := registroEvento{nome: nome, data: data}
	s.mu.Lock()
	s.eventos = append(s.eventos, reg)
	s.mu.Unlock()
	s.ch <- reg
	return nil
}

func (s *fakeSink) Ping() error {
	s.mu.Lock()
	falhar := s.falharEm == "ping"
	err := s.falha
	s.mu.Unlock()
	if falhar {
		return err
	}
	reg := registroEvento{nome: "ping"}
	s.mu.Lock()
	s.eventos = append(s.eventos, reg)
	s.mu.Unlock()
	s.ch <- reg
	return nil
}

// falharNoEvento faz a próxima (e todas as seguintes) escrita desse nome
// devolver err — usado para provar que o erro do sink propaga e a sessão
// retorna (D5/passo 9).
func (s *fakeSink) falharNoEvento(nome string, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.falharEm = nome
	s.falha = err
}

// fakeVigia é um vigiaAcesso controlado pelo teste: enviar() empurra
// sinalVigia no canal que a sessão consome.
type fakeVigia struct {
	ch chan sinalVigia
}

func newFakeVigia() *fakeVigia {
	return &fakeVigia{ch: make(chan sinalVigia, 16)}
}

func (v *fakeVigia) observar(ctx context.Context) <-chan sinalVigia {
	return v.ch
}

func (v *fakeVigia) enviar(s sinalVigia) {
	v.ch <- s
}

// fakeVigiaFactory devolve uma vigiaFactory que cria um fakeVigia por
// chamada e o publica em vigiaCh, pra o teste pegar a instância criada
// dentro da goroutine da sessão (Sessao chama s.novoVigia synchronously no
// início do próprio goroutine que o teste dispara).
func fakeVigiaFactory(vigiaCh chan<- *fakeVigia) vigiaFactory {
	return func(uid, pessoaID string) vigiaAcesso {
		v := newFakeVigia()
		vigiaCh <- v
		return v
	}
}

// fakeResolver é um PrincipalResolver controlado pelo teste.
type fakeResolver struct {
	mu        sync.Mutex
	principal pessoas.Principal
	err       error
	chamadas  int
}

func (r *fakeResolver) ResolvePrincipal(ctx context.Context, uid string) (pessoas.Principal, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.chamadas++
	return r.principal, r.err
}

func (r *fakeResolver) setPrincipal(p pessoas.Principal) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.principal = p
}

func (r *fakeResolver) setErr(err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.err = err
}

func (r *fakeResolver) numChamadas() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.chamadas
}

func esperarEvento(t *testing.T, ch <-chan registroEvento, nome string, timeout time.Duration) registroEvento {
	t.Helper()
	deadline := time.After(timeout)
	for {
		select {
		case ev := <-ch:
			if ev.nome == nome {
				return ev
			}
		case <-deadline:
			t.Fatalf("timeout esperando evento %q", nome)
			return registroEvento{}
		}
	}
}

func esperarSemEvento(t *testing.T, ch <-chan registroEvento, nome string, janela time.Duration) {
	t.Helper()
	deadline := time.After(janela)
	for {
		select {
		case ev := <-ch:
			if ev.nome == nome {
				t.Fatalf("não esperava evento %q dentro da janela de %v", nome, janela)
			}
		case <-deadline:
			return
		}
	}
}

// cfgLongo mantém rotação/heartbeat/rede-de-segurança fora do caminho do
// teste (bem maiores que o timeout de espera de cada asserção), pra isolar
// só o comportamento sob teste.
func cfgLongo() streamConfig {
	return streamConfig{
		rotacao:       10 * time.Second,
		heartbeat:     10 * time.Second,
		redeSeguranca: 10 * time.Second,
		debounce:      hubDebounceDefault,
	}
}

// principalTeste é o viewer vigiado nos testes: gestao presente, PessoaID
// "p-viewer".
func principalTeste() pessoas.Principal {
	return pessoas.Principal{UID: "u-viewer", PessoaID: "p-viewer", Nome: "Viewer", Roles: map[string]string{"gestao": "admin"}}
}

// montarSessaoTeste monta hub (fakeFonte/fakeListador reaproveitados de
// usuarios_hub_test.go) + StreamService via newStreamServiceCom, dispara
// Sessao numa goroutine e devolve os controles pro teste manipular. A
// primeira lista já é entregue (fonte pronto) e consumida como "lista"
// antes de devolver, pra isolar os testes seguintes de interação com o
// evento inicial.
func montarSessaoTeste(t *testing.T, cfg streamConfig) (sink *fakeSink, resolver *fakeResolver, vigia *fakeVigia, h *hub, cancelarCtx context.CancelFunc, errCh <-chan error) {
	t.Helper()

	fonte := newFakeFonte()
	list := &fakeListador{lista: []*PessoaUsuario{{PessoaID: "p1"}}}
	h = newHub(fonte, list, 5*time.Millisecond)

	vigiaCh := make(chan *fakeVigia, 1)
	resolver = &fakeResolver{principal: principalTeste()}
	sink = newFakeSink()

	svc := newStreamServiceCom(h, fakeVigiaFactory(vigiaCh), resolver, cfg)

	ctx, cancel := context.WithCancel(context.Background())
	ech := make(chan error, 1)
	go func() {
		ech <- svc.Sessao(ctx, principalTeste(), time.Time{}, sink)
	}()

	fonte.enviar(eventoFonte{pronto: true})
	esperarEvento(t, sink.ch, "lista", 2*time.Second)

	select {
	case vigia = <-vigiaCh:
	case <-time.After(2 * time.Second):
		t.Fatal("timeout esperando o vigia ser criado")
	}

	return sink, resolver, vigia, h, cancel, ech
}

func TestStream_Abrir_SemGestao_Retorna403SemPanic(t *testing.T) {
	svc := NewStreamService(nil, nil, nil)
	pr := pessoas.Principal{UID: "u1", PessoaID: "p1", Roles: map[string]string{}}

	err := svc.Abrir(context.Background(), pr)
	if err == nil {
		t.Fatal("esperava erro 403, veio nil")
	}
	he, ok := err.(*HTTPError)
	if !ok {
		t.Fatalf("esperava *HTTPError, veio %T: %v", err, err)
	}
	if he.Code != 403 {
		t.Fatalf("esperava 403, veio %d", he.Code)
	}
}

func TestStream_Abrir_ComGestaoDelegador_Passa(t *testing.T) {
	svc := NewStreamService(nil, nil, nil)
	pr := pessoas.Principal{UID: "u1", PessoaID: "p1", Roles: map[string]string{"gestao": "delegador"}}

	if err := svc.Abrir(context.Background(), pr); err != nil {
		t.Fatalf("esperava nil, veio %v", err)
	}
}

func TestStream_PrimeiroEventoEhLista(t *testing.T) {
	fonte := newFakeFonte()
	list := &fakeListador{lista: []*PessoaUsuario{{PessoaID: "p1"}}}
	h := newHub(fonte, list, 5*time.Millisecond)

	vigiaCh := make(chan *fakeVigia, 1)
	resolver := &fakeResolver{principal: principalTeste()}
	sink := newFakeSink()
	svc := newStreamServiceCom(h, fakeVigiaFactory(vigiaCh), resolver, cfgLongo())

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = svc.Sessao(ctx, principalTeste(), time.Time{}, sink) }()

	fonte.enviar(eventoFonte{pronto: true})

	select {
	case ev := <-sink.ch:
		if ev.nome != "lista" {
			t.Fatalf("esperava 1º evento \"lista\", veio %q", ev.nome)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timeout esperando o 1º evento")
	}
}

func TestStream_ProntoDoVigiaChamaResolverUmaVez(t *testing.T) {
	sink, resolver, vigia, _, cancel, _ := montarSessaoTeste(t, cfgLongo())
	defer cancel()

	vigia.enviar(sinalVigia{pronto: true})

	// A revalidação passa (gestao + mesma pessoa) e a sessão continua sem
	// emitir evento — só o contador do resolver prova que ela aconteceu.
	time.Sleep(150 * time.Millisecond)
	if n := resolver.numChamadas(); n != 1 {
		t.Fatalf("esperava 1 chamada ao resolver, veio %d", n)
	}
	esperarSemEvento(t, sink.ch, "encerrado", 50*time.Millisecond)
}

func TestStream_SinalVigiaResolverNegando_EmiteEncerrado(t *testing.T) {
	sink, resolver, vigia, _, cancel, errCh := montarSessaoTeste(t, cfgLongo())
	defer cancel()

	resolver.setPrincipal(pessoas.Principal{}) // Empty() == true, sem gestao
	vigia.enviar(sinalVigia{})

	ev := esperarEvento(t, sink.ch, "encerrado", 2*time.Second)
	dados, ok := ev.data.(map[string]string)
	if !ok || dados["motivo"] != "acesso" {
		t.Fatalf("esperava {motivo: acesso}, veio %v", ev.data)
	}

	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("esperava Sessao retornar nil, veio %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timeout esperando Sessao retornar")
	}
}

func TestStream_ResolverComPessoaIDDiferente_EmiteRotacao(t *testing.T) {
	sink, resolver, vigia, _, cancel, errCh := montarSessaoTeste(t, cfgLongo())
	defer cancel()

	resolver.setPrincipal(pessoas.Principal{UID: "u-viewer", PessoaID: "outra-pessoa", Roles: map[string]string{"gestao": "admin"}})
	vigia.enviar(sinalVigia{})

	esperarEvento(t, sink.ch, "rotacao", 2*time.Second)

	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("esperava Sessao retornar nil, veio %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timeout esperando Sessao retornar")
	}
}

func TestStream_ErroDoResolver_EmiteErro(t *testing.T) {
	sink, resolver, vigia, _, cancel, errCh := montarSessaoTeste(t, cfgLongo())
	defer cancel()

	resolver.setErr(errors.New("firestore indisponível"))
	vigia.enviar(sinalVigia{})

	ev := esperarEvento(t, sink.ch, "erro", 2*time.Second)
	dados, ok := ev.data.(map[string]string)
	if !ok || dados["motivo"] != "interno" {
		t.Fatalf("esperava {motivo: interno}, veio %v", ev.data)
	}

	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("esperava Sessao retornar nil, veio %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timeout esperando Sessao retornar")
	}
}

func TestStream_ErroDoVigia_EmiteErro(t *testing.T) {
	sink, _, vigia, _, cancel, errCh := montarSessaoTeste(t, cfgLongo())
	defer cancel()

	vigia.enviar(sinalVigia{err: errors.New("listener caiu")})

	ev := esperarEvento(t, sink.ch, "erro", 2*time.Second)
	dados, ok := ev.data.(map[string]string)
	if !ok || dados["motivo"] != "interno" {
		t.Fatalf("esperava {motivo: interno}, veio %v", ev.data)
	}

	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("esperava Sessao retornar nil, veio %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timeout esperando Sessao retornar")
	}
}

// TestStream_TokenExpAntesDaRotacao_EmiteRotacaoNoExp: com tokenExp antes do
// intervalo de rotação configurado, a sessão rotaciona no exp, não nos
// 10s de cfgLongo.
func TestStream_TokenExpAntesDaRotacao_EmiteRotacaoNoExp(t *testing.T) {
	fonte := newFakeFonte()
	list := &fakeListador{lista: []*PessoaUsuario{{PessoaID: "p1"}}}
	h := newHub(fonte, list, 5*time.Millisecond)

	vigiaCh := make(chan *fakeVigia, 1)
	resolver := &fakeResolver{principal: principalTeste()}
	sink := newFakeSink()
	svc := newStreamServiceCom(h, fakeVigiaFactory(vigiaCh), resolver, cfgLongo())

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	tokenExp := time.Now().Add(80 * time.Millisecond)
	go func() { _ = svc.Sessao(ctx, principalTeste(), tokenExp, sink) }()

	fonte.enviar(eventoFonte{pronto: true})
	esperarEvento(t, sink.ch, "lista", 2*time.Second)

	esperarEvento(t, sink.ch, "rotacao", 2*time.Second)
}

// TestStream_TokenExpZero_NaoRotacionaAntesDoIntervalo: tokenExp zero é
// ignorado (D4.5) — a sessão usa só cfg.rotacao, não rotaciona na hora.
func TestStream_TokenExpZero_NaoRotacionaAntesDoIntervalo(t *testing.T) {
	fonte := newFakeFonte()
	list := &fakeListador{lista: []*PessoaUsuario{{PessoaID: "p1"}}}
	h := newHub(fonte, list, 5*time.Millisecond)

	vigiaCh := make(chan *fakeVigia, 1)
	resolver := &fakeResolver{principal: principalTeste()}
	sink := newFakeSink()
	cfg := streamConfig{
		rotacao:       150 * time.Millisecond,
		heartbeat:     10 * time.Second,
		redeSeguranca: 10 * time.Second,
		debounce:      hubDebounceDefault,
	}
	svc := newStreamServiceCom(h, fakeVigiaFactory(vigiaCh), resolver, cfg)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = svc.Sessao(ctx, principalTeste(), time.Time{}, sink) }()

	fonte.enviar(eventoFonte{pronto: true})
	esperarEvento(t, sink.ch, "lista", 2*time.Second)

	// Bem antes dos 150ms de cfg.rotacao: nenhuma rotação deveria ter saído
	// (tokenExp zero não deveria fazer min(...) cair no passado).
	esperarSemEvento(t, sink.ch, "rotacao", 80*time.Millisecond)

	// Depois do intervalo cheio, a rotação normal (por cfg.rotacao) chega.
	esperarEvento(t, sink.ch, "rotacao", 2*time.Second)
}

func TestStream_RedeSegurancaChamaResolverSemSinal(t *testing.T) {
	fonte := newFakeFonte()
	list := &fakeListador{lista: []*PessoaUsuario{{PessoaID: "p1"}}}
	h := newHub(fonte, list, 5*time.Millisecond)

	vigiaCh := make(chan *fakeVigia, 1)
	resolver := &fakeResolver{principal: principalTeste()}
	sink := newFakeSink()
	cfg := streamConfig{
		rotacao:       10 * time.Second,
		heartbeat:     10 * time.Second,
		redeSeguranca: 30 * time.Millisecond,
		debounce:      hubDebounceDefault,
	}
	svc := newStreamServiceCom(h, fakeVigiaFactory(vigiaCh), resolver, cfg)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = svc.Sessao(ctx, principalTeste(), time.Time{}, sink) }()

	fonte.enviar(eventoFonte{pronto: true})
	esperarEvento(t, sink.ch, "lista", 2*time.Second)

	time.Sleep(150 * time.Millisecond)
	if n := resolver.numChamadas(); n < 1 {
		t.Fatalf("esperava ao menos 1 chamada ao resolver pela rede de segurança, veio %d", n)
	}
}

func TestStream_PingEmitido(t *testing.T) {
	fonte := newFakeFonte()
	list := &fakeListador{lista: []*PessoaUsuario{{PessoaID: "p1"}}}
	h := newHub(fonte, list, 5*time.Millisecond)

	vigiaCh := make(chan *fakeVigia, 1)
	resolver := &fakeResolver{principal: principalTeste()}
	sink := newFakeSink()
	cfg := streamConfig{
		rotacao:       10 * time.Second,
		heartbeat:     20 * time.Millisecond,
		redeSeguranca: 10 * time.Second,
		debounce:      hubDebounceDefault,
	}
	svc := newStreamServiceCom(h, fakeVigiaFactory(vigiaCh), resolver, cfg)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = svc.Sessao(ctx, principalTeste(), time.Time{}, sink) }()

	fonte.enviar(eventoFonte{pronto: true})
	esperarEvento(t, sink.ch, "lista", 2*time.Second)

	esperarEvento(t, sink.ch, "ping", 2*time.Second)
}

func TestStream_CancelarCtx_RetornaEDesassina(t *testing.T) {
	_, _, _, h, cancel, errCh := montarSessaoTeste(t, cfgLongo())

	cancel()

	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("esperava Sessao retornar nil ao cancelar o ctx, veio %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timeout esperando Sessao retornar após cancelar")
	}

	deadline := time.Now().Add(1 * time.Second)
	for h.ativo() {
		if time.Now().After(deadline) {
			t.Fatal("hub deveria ficar inativo (ativo() == false) após a única sessão cancelar")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestStream_ErroDoSink_Retorna(t *testing.T) {
	fonte := newFakeFonte()
	list := &fakeListador{lista: []*PessoaUsuario{{PessoaID: "p1"}}}
	h := newHub(fonte, list, 5*time.Millisecond)

	vigiaCh := make(chan *fakeVigia, 1)
	resolver := &fakeResolver{principal: principalTeste()}
	sink := newFakeSink()
	sink.falharNoEvento("lista", errors.New("cliente sumiu"))
	svc := newStreamServiceCom(h, fakeVigiaFactory(vigiaCh), resolver, cfgLongo())

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	errCh := make(chan error, 1)
	go func() { errCh <- svc.Sessao(ctx, principalTeste(), time.Time{}, sink) }()

	fonte.enviar(eventoFonte{pronto: true})

	select {
	case err := <-errCh:
		if err == nil {
			t.Fatal("esperava erro do sink propagar, veio nil")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timeout esperando Sessao retornar erro do sink")
	}
}
