package firebase

import (
	"context"
	"sync"

	"cloud.google.com/go/firestore"
	firebase "firebase.google.com/go/v4"
	"firebase.google.com/go/v4/auth"
)

// TokenVerifier allows mocking Firebase token verification in tests.
// Usa VerifyIDTokenAndCheckRevoked (checa revokeRefreshTokens): custa uma ida ao
// Auth por request e exige roles/firebaseauth.viewer na SA de runtime (AD-077).
type TokenVerifier interface {
	VerifyIDTokenAndCheckRevoked(ctx context.Context, idToken string) (*auth.Token, error)
}

var (
	once            sync.Once
	firestoreClient *firestore.Client
	authClient      *auth.Client
	initErr         error
)

func initialize(ctx context.Context, projectID string) {
	once.Do(func() {
		// Uses Application Default Credentials automatically.
		// Emulators are detected via FIRESTORE_EMULATOR_HOST and
		// FIREBASE_AUTH_EMULATOR_HOST env vars — no conditional code needed.
		app, err := firebase.NewApp(ctx, &firebase.Config{ProjectID: projectID})
		if err != nil {
			initErr = err
			return
		}

		authClient, err = app.Auth(ctx)
		if err != nil {
			initErr = err
			return
		}

		firestoreClient, err = app.Firestore(ctx)
		if err != nil {
			initErr = err
			return
		}
	})
}

// Init initializes the Firebase Admin SDK. Must be called once at startup.
func Init(ctx context.Context, projectID string) error {
	initialize(ctx, projectID)
	return initErr
}

// FirestoreClient returns the initialized Firestore client.
func FirestoreClient() *firestore.Client {
	return firestoreClient
}

// AuthClient returns the initialized Auth client, which also implements TokenVerifier.
func AuthClient() *auth.Client {
	return authClient
}
