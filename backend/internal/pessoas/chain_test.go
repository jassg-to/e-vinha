package pessoas

import (
	"context"
	"errors"
	"net"
	"testing"

	"cloud.google.com/go/firestore"
	pb "cloud.google.com/go/firestore/apiv1/firestorepb"
	"google.golang.org/api/option"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// Unit de ResolveChain com um `get` real, porém sem o emulador Firestore
// (Firebase/Java) — em vez disso, um servidor gRPC mínimo, local e
// in-process que só implementa BatchGetDocuments (o RPC por trás de
// DocumentRef.Get). *firestore.DocumentSnapshot não tem construtor público,
// então é isto ou uma segunda implementação de ResolveChain em cima de dados
// falsos — o precedente de duplicação é justamente o que o D1 existe para
// evitar. AD-008 continua valendo: nenhuma dependência do emulator/Java.

// fakeChainServer implementa só BatchGetDocuments — o único RPC que
// DocumentRef.Get() emite.
type fakeChainServer struct {
	pb.UnimplementedFirestoreServer
	docs map[string]*pb.Document // por nome completo do recurso
}

func (s *fakeChainServer) BatchGetDocuments(req *pb.BatchGetDocumentsRequest, stream pb.Firestore_BatchGetDocumentsServer) error {
	for _, name := range req.Documents {
		if doc, ok := s.docs[name]; ok {
			if err := stream.Send(&pb.BatchGetDocumentsResponse{
				Result:   &pb.BatchGetDocumentsResponse_Found{Found: doc},
				ReadTime: timestamppb.Now(),
			}); err != nil {
				return err
			}
			continue
		}
		if err := stream.Send(&pb.BatchGetDocumentsResponse{
			Result:   &pb.BatchGetDocumentsResponse_Missing{Missing: name},
			ReadTime: timestamppb.Now(),
		}); err != nil {
			return err
		}
	}
	return nil
}

const chainTestProject = "chain-test-project"

func docName(id string) string {
	return "projects/" + chainTestProject + "/databases/(default)/documents/" + Collection + "/" + id
}

// newChainTestClient sobe o servidor fake in-process (bufconn — sem rede,
// sem emulador) e devolve um *firestore.Client real ligado a ele, mais o
// mapa de documentos para o teste popular via seed.
func newChainTestClient(t *testing.T) (*firestore.Client, *fakeChainServer) {
	t.Helper()
	lis := bufconn.Listen(1024 * 1024)
	srv := grpc.NewServer()
	fake := &fakeChainServer{docs: map[string]*pb.Document{}}
	pb.RegisterFirestoreServer(srv, fake)
	go func() {
		_ = srv.Serve(lis)
	}()
	t.Cleanup(srv.Stop)

	ctx := context.Background()
	conn, err := grpc.DialContext(ctx, "bufnet",
		grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return lis.Dial() }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("dial bufconn: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	client, err := firestore.NewClient(ctx, chainTestProject, option.WithGRPCConn(conn))
	if err != nil {
		t.Fatalf("firestore.NewClient: %v", err)
	}
	t.Cleanup(func() { _ = client.Close() })
	return client, fake
}

// seed planta pessoas/{id} com mergedInto (vazio = registro vivo).
func (s *fakeChainServer) seed(id, mergedInto string) {
	fields := map[string]*pb.Value{}
	if mergedInto != "" {
		fields["mergedInto"] = &pb.Value{ValueType: &pb.Value_StringValue{StringValue: mergedInto}}
	}
	now := timestamppb.Now()
	s.docs[docName(id)] = &pb.Document{
		Name:       docName(id),
		Fields:     fields,
		CreateTime: now,
		UpdateTime: now,
	}
}

func chainGetFunc(ctx context.Context, client *firestore.Client) func(id string) (*firestore.DocumentSnapshot, error) {
	return func(id string) (*firestore.DocumentSnapshot, error) {
		return client.Collection(Collection).Doc(id).Get(ctx)
	}
}

func TestResolveChain_RegistroVivoDireto(t *testing.T) {
	client, fake := newChainTestClient(t)
	fake.seed("a", "")
	ctx := context.Background()

	canonicalID, snap, err := ResolveChain(chainGetFunc(ctx, client), "a")
	if err != nil {
		t.Fatalf("esperava nil error, veio %v", err)
	}
	if canonicalID != "a" {
		t.Errorf("canonicalID = %q, esperava %q", canonicalID, "a")
	}
	if snap == nil || !snap.Exists() {
		t.Errorf("esperava snapshot existente")
	}
}

func TestResolveChain_UmHop(t *testing.T) {
	client, fake := newChainTestClient(t)
	fake.seed("a", "b")
	fake.seed("b", "")
	ctx := context.Background()

	canonicalID, _, err := ResolveChain(chainGetFunc(ctx, client), "a")
	if err != nil {
		t.Fatalf("esperava nil error, veio %v", err)
	}
	if canonicalID != "b" {
		t.Errorf("canonicalID = %q, esperava %q", canonicalID, "b")
	}
}

func TestResolveChain_DoisHopsEncadeados(t *testing.T) {
	client, fake := newChainTestClient(t)
	fake.seed("a", "b")
	fake.seed("b", "c")
	fake.seed("c", "")
	ctx := context.Background()

	canonicalID, _, err := ResolveChain(chainGetFunc(ctx, client), "a")
	if err != nil {
		t.Fatalf("esperava nil error, veio %v", err)
	}
	if canonicalID != "c" {
		t.Errorf("canonicalID = %q, esperava %q", canonicalID, "c")
	}
}

func TestResolveChain_Laco(t *testing.T) {
	client, fake := newChainTestClient(t)
	fake.seed("a", "b")
	fake.seed("b", "a")
	ctx := context.Background()

	_, _, err := ResolveChain(chainGetFunc(ctx, client), "a")
	if !errors.Is(err, ErrCadeiaCorrompida) {
		t.Fatalf("esperava ErrCadeiaCorrompida, veio %v", err)
	}
}

func TestResolveChain_CadeiaLongaDemais(t *testing.T) {
	client, fake := newChainTestClient(t)
	// 6 saltos: a→b→c→d→e→f→g (vivo). MaxMergeHops=5 não alcança g.
	fake.seed("a", "b")
	fake.seed("b", "c")
	fake.seed("c", "d")
	fake.seed("d", "e")
	fake.seed("e", "f")
	fake.seed("f", "g")
	fake.seed("g", "")
	ctx := context.Background()

	_, _, err := ResolveChain(chainGetFunc(ctx, client), "a")
	if !errors.Is(err, ErrCadeiaCorrompida) {
		t.Fatalf("esperava ErrCadeiaCorrompida, veio %v", err)
	}
}

func TestResolveChain_NaoEncontrada(t *testing.T) {
	client, _ := newChainTestClient(t)
	ctx := context.Background()

	_, _, err := ResolveChain(chainGetFunc(ctx, client), "inexistente")
	if !errors.Is(err, ErrPessoaNaoEncontrada) {
		t.Fatalf("esperava ErrPessoaNaoEncontrada, veio %v", err)
	}
}

func TestResolveChain_ErroDeInfraPropagadoCru(t *testing.T) {
	boom := status.Error(codes.Unavailable, "boom")
	get := func(id string) (*firestore.DocumentSnapshot, error) {
		return nil, boom
	}
	_, _, err := ResolveChain(get, "a")
	if !errors.Is(err, boom) {
		t.Fatalf("esperava o erro de infra propagado cru, veio %v", err)
	}
	if errors.Is(err, ErrPessoaNaoEncontrada) || errors.Is(err, ErrCadeiaCorrompida) {
		t.Fatalf("erro de infra não pode ser confundido com sentinela de cadeia: %v", err)
	}
}
