package admin

import (
	"context"
	"net/http"

	"cloud.google.com/go/firestore"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// ReresolveSessao cura o ponteiro obsoleto de um login sob demanda, SEM
// registrar isso como um novo login (D6) — reusar SyncUser marcaria
// lastLoginAt, campo exibido na tela de espera e lido como sinal de
// atividade. É o único caminho de recuperação que o SPA aciona quando falha
// repetidamente em ler a Pessoa (D10) e o que o botão da tela de espera
// dispara antes de reler (D12).
//
// Não cria Pessoa: criar é do caminho de login (SyncUser); um endpoint sem
// RequirePrincipal que cria Pessoa é superfície nova que o Analyst não pediu.
// users/{uid} inexistente → 404 (recurso realmente não existe). Cadeia sem
// registro vivo → 409 (o login é real, o token é válido — o que está errado
// é o estado, não o recurso).
func (s *Service) ReresolveSessao(ctx context.Context, uid string) (*SessaoDoc, error) {
	var out *SessaoDoc

	err := s.fs.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		userRef := s.fs.Collection("users").Doc(uid)
		userSnap, err := tx.Get(userRef)
		if err != nil {
			if status.Code(err) == codes.NotFound {
				return &HTTPError{Code: http.StatusNotFound, Message: "login não encontrado"}
			}
			return err
		}
		existing := snapToUserDoc(userSnap)
		if existing.PessoaID == "" {
			return &HTTPError{Code: http.StatusConflict, Message: "não foi possível resolver a identidade deste login — faça login novamente"}
		}

		curado, _, rerr := s.resolverECurar(ctx, tx, uid, existing)
		if rerr != nil {
			return rerr
		}
		if curado == nil {
			return &HTTPError{Code: http.StatusConflict, Message: "não foi possível resolver a identidade deste login — faça login novamente"}
		}
		out = curado
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}
