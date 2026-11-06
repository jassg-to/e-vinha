package admin

import (
	"context"
	"net/http"
	"sync"
	"time"

	"cloud.google.com/go/firestore"

	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

// EventoSink é o destino dos eventos SSE de uma sessão de stream — abstrai a
// escrita HTTP (implementação real em handler.go, sseSink) para os testes
// deste arquivo poderem usar um fake sem net/http. Exportada (R2-B1): um fake
// em handler_test.go (package admin_test) precisa implementá-la.
type EventoSink interface {
	Evento(nome string, data any) error
	Ping() error
}

// PrincipalResolver resolve uid → Principal (a mesma função usada pelo
// middleware, que atravessa a cadeia de mesclagem). Satisfeita por
// *pessoas.Service.
type PrincipalResolver interface {
	ResolvePrincipal(ctx context.Context, uid string) (pessoas.Principal, error)
}

// UsuariosStreamer é o contrato que o handler usa (D4/D5). Exportada
// (R2-B1): o handler_test.go (package admin_test) declara um streamer fake
// que precisa satisfazer esta interface — com ela não-exportada o teste não
// compila.
type UsuariosStreamer interface {
	Abrir(ctx context.Context, pr pessoas.Principal) error
	Sessao(ctx context.Context, pr pessoas.Principal, tokenExp time.Time, sink EventoSink) error
}

// streamConfig reúne os intervalos da sessão (D5), sobrescrevíveis em teste
// para não esperar minutos reais.
type streamConfig struct {
	rotacao       time.Duration
	heartbeat     time.Duration
	redeSeguranca time.Duration
	debounce      time.Duration
}

func streamConfigPadrao() streamConfig {
	return streamConfig{
		rotacao:       240 * time.Second,
		heartbeat:     20 * time.Second,
		redeSeguranca: 60 * time.Second,
		debounce:      hubDebounceDefault,
	}
}

// sinalVigia é o que vigiaAcesso manda a cada snapshot dos dois listeners de
// documento — inclusive o sinal pronto (D4.2), que a sessão trata como
// qualquer outro sinal (dispara ResolvePrincipal).
type sinalVigia struct {
	pronto bool
	err    error
}

// vigiaAcesso observa users/{uid} e pessoas/{pessoaId} do viewer — imutável
// por conexão (D4.2: nunca reaponta pra outra pessoa em voo). Implementação
// Firestore real abaixo; o teste do passo 9 usa um fake.
type vigiaAcesso interface {
	observar(ctx context.Context) <-chan sinalVigia
}

// vigiaFactory constrói um vigiaAcesso para um viewer específico — StreamService
// guarda a factory, não uma instância, porque cada sessão vigia uma pessoa
// diferente.
type vigiaFactory func(uid, pessoaID string) vigiaAcesso

// vigiaAcessoFirestore observa os dois documentos via Doc(...).Snapshots(ctx),
// um goroutine por documento. Mesma regra de Stop do passo 6 (R1-W3): só o
// goroutine que chama Next() chama Stop, via defer; cancelamento é detectado
// por ctx.Err(), não pelo tipo do erro.
type vigiaAcessoFirestore struct {
	fs       *firestore.Client
	uid      string
	pessoaID string
}

func (v *vigiaAcessoFirestore) observar(ctx context.Context) <-chan sinalVigia {
	out := make(chan sinalVigia, 1)

	go func() {
		defer close(out)

		var mu sync.Mutex
		prontoUser, prontoPessoa := false, false

		emitirProntoSeAmbos := func() {
			mu.Lock()
			ambos := prontoUser && prontoPessoa
			mu.Unlock()
			if !ambos {
				return
			}
			select {
			case out <- sinalVigia{pronto: true}:
			case <-ctx.Done():
			}
		}

		observarDoc := func(ref *firestore.DocumentRef, marcarPronto func()) {
			it := ref.Snapshots(ctx)
			defer it.Stop()

			primeiro := true
			for {
				_, err := it.Next()
				if err != nil {
					if ctx.Err() != nil {
						return // cancelamento — sai em silêncio (D3/passo 6)
					}
					select {
					case out <- sinalVigia{err: err}:
					case <-ctx.Done():
					}
					return
				}

				if primeiro {
					primeiro = false
					marcarPronto()
					emitirProntoSeAmbos()
					continue
				}

				select {
				case out <- sinalVigia{}:
				case <-ctx.Done():
					return
				}
			}
		}

		done := make(chan struct{}, 2)
		go func() {
			observarDoc(v.fs.Collection("users").Doc(v.uid), func() {
				mu.Lock()
				prontoUser = true
				mu.Unlock()
			})
			done <- struct{}{}
		}()
		go func() {
			observarDoc(v.fs.Collection(pessoas.Collection).Doc(v.pessoaID), func() {
				mu.Lock()
				prontoPessoa = true
				mu.Unlock()
			})
			done <- struct{}{}
		}()
		<-done
		<-done
	}()

	return out
}

// StreamService implementa UsuariosStreamer (D4/D5). Construído sem I/O e
// sem desreferenciar fs/svc — só guarda referências; o hub só toca o
// Firestore no 1º assinar() (D3), e o vigia só no 1º Sessao().
type StreamService struct {
	hub       *hub
	novoVigia vigiaFactory
	resolver  PrincipalResolver
	cfg       streamConfig
}

// NewStreamService monta o StreamService de produção. fs pode ser nil (o
// teste de 403 do passo 11 passa NewStreamService(nil, nil, nil)): nada aqui
// desreferencia fs nem svc, só armazena.
func NewStreamService(fs *firestore.Client, svc *Service, resolver PrincipalResolver) *StreamService {
	cfg := streamConfigPadrao()
	h := newHub(&fonteUsuariosFirestore{fs: fs}, svc, cfg.debounce)
	novoVigia := func(uid, pessoaID string) vigiaAcesso {
		return &vigiaAcessoFirestore{fs: fs, uid: uid, pessoaID: pessoaID}
	}
	return newStreamServiceCom(h, novoVigia, resolver, cfg)
}

// newStreamServiceCom é o construtor interno usado pelos testes (fakes de
// hub/vigia/resolver/config).
func newStreamServiceCom(h *hub, novoVigia vigiaFactory, resolver PrincipalResolver, cfg streamConfig) *StreamService {
	return &StreamService{hub: h, novoVigia: novoVigia, resolver: resolver, cfg: cfg}
}

// Abrir checa o gate ANTES de qualquer I/O (backend-go.md §5) — mesmo gate
// de ListUsers, gestao presente (qualquer valor).
func (s *StreamService) Abrir(ctx context.Context, pr pessoas.Principal) error {
	if _, ok := pr.Roles["gestao"]; !ok {
		return &HTTPError{Code: http.StatusForbidden, Message: "acesso negado"}
	}
	return nil
}

// Sessao assina o hub compartilhado e inicia o vigia de acesso do viewer
// (imutável por conexão). Roda até a conexão terminar por deadline, perda de
// acesso, rotação de pessoa, erro, ou ctx.Done() — a decisão de "por quê"
// vira um evento SSE (D4/D5); erro de escrita no sink propaga e encerra.
func (s *StreamService) Sessao(ctx context.Context, pr pessoas.Principal, tokenExp time.Time, sink EventoSink) error {
	sub, cancelarHub := s.hub.assinar()
	defer cancelarHub()

	vigiaCtx, cancelarVigia := context.WithCancel(ctx)
	defer cancelarVigia()
	vigia := s.novoVigia(pr.UID, pr.PessoaID)
	sinais := vigia.observar(vigiaCtx)

	deadline := time.Now().Add(s.cfg.rotacao)
	if !tokenExp.IsZero() && tokenExp.Before(deadline) {
		// D4.5: tokenExp zero é ignorado (senão min cairia no passado e a
		// sessão entraria em laço de reconexão).
		deadline = tokenExp
	}
	deadlineTimer := time.NewTimer(time.Until(deadline))
	defer deadlineTimer.Stop()

	heartbeat := time.NewTicker(s.cfg.heartbeat)
	defer heartbeat.Stop()

	redeSeguranca := time.NewTicker(s.cfg.redeSeguranca)
	defer redeSeguranca.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil

		case lista, ok := <-sub.Listas:
			if !ok {
				continue
			}
			if err := sink.Evento("lista", lista); err != nil {
				return err
			}

		case <-sub.Falhou:
			if err := sink.Evento("erro", map[string]string{"motivo": "interno"}); err != nil {
				return err
			}
			return nil

		case sinal, ok := <-sinais:
			if !ok {
				continue
			}
			if sinal.err != nil {
				if err := sink.Evento("erro", map[string]string{"motivo": "interno"}); err != nil {
					return err
				}
				return nil
			}
			encerrar, err := s.revalidarEAgir(ctx, pr, sink)
			if err != nil {
				return err
			}
			if encerrar {
				return nil
			}

		case <-redeSeguranca.C:
			encerrar, err := s.revalidarEAgir(ctx, pr, sink)
			if err != nil {
				return err
			}
			if encerrar {
				return nil
			}

		case <-heartbeat.C:
			if err := sink.Ping(); err != nil {
				return err
			}

		case <-deadlineTimer.C:
			if err := sink.Evento("rotacao", map[string]string{}); err != nil {
				return err
			}
			return nil
		}
	}
}

// revalidarEAgir chama ResolvePrincipal (D4.2/D4.3) e decide: sem gestao (ou
// Principal vazio) → encerrado; PessoaID diferente do vigiado mas ainda com
// gestao → rotacao; erro do resolver → erro; senão segue (encerrar=false).
func (s *StreamService) revalidarEAgir(ctx context.Context, pr pessoas.Principal, sink EventoSink) (encerrar bool, err error) {
	resolved, rerr := s.resolver.ResolvePrincipal(ctx, pr.UID)
	if rerr != nil {
		if werr := sink.Evento("erro", map[string]string{"motivo": "interno"}); werr != nil {
			return true, werr
		}
		return true, nil
	}
	if _, ok := resolved.Roles["gestao"]; resolved.Empty() || !ok {
		if werr := sink.Evento("encerrado", map[string]string{"motivo": "acesso"}); werr != nil {
			return true, werr
		}
		return true, nil
	}
	if resolved.PessoaID != pr.PessoaID {
		if werr := sink.Evento("rotacao", map[string]string{}); werr != nil {
			return true, werr
		}
		return true, nil
	}
	return false, nil
}
