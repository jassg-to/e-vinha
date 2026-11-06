package googlesheets

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// --- G1: ExtrairID ---

func TestExtrairID_Extrai(t *testing.T) {
	casos := map[string]string{
		"https://docs.google.com/spreadsheets/d/1AbC-XyZ_123/edit#gid=0":       "1AbC-XyZ_123",
		"https://docs.google.com/spreadsheets/d/1AbC-XyZ_123/edit?usp=sharing": "1AbC-XyZ_123",
		"1AbCdEfGhIjKlMnOpQrSt": "1AbCdEfGhIjKlMnOpQrSt", // ID nu, 21 chars
	}
	for entrada, esperado := range casos {
		got, err := ExtrairID(entrada)
		if err != nil {
			t.Errorf("ExtrairID(%q): erro inesperado: %v", entrada, err)
			continue
		}
		if got != esperado {
			t.Errorf("ExtrairID(%q) = %q, want %q", entrada, got, esperado)
		}
	}
}

func TestExtrairID_Recusa(t *testing.T) {
	casos := []string{
		"https://docs.google.com/document/d/1AbC-XyZ_123/edit", // link de Docs, não Sheets
		"",
		"curto",
	}
	for _, entrada := range casos {
		if _, err := ExtrairID(entrada); err == nil {
			t.Errorf("ExtrairID(%q) deveria recusar", entrada)
		}
	}
}

// --- G9: EmailDaCredencial ---

func TestEmailDaCredencial_DevolveSoOEmail(t *testing.T) {
	dir := t.TempDir()
	caminho := filepath.Join(dir, "sa.json")
	conteudo := `{
		"type": "service_account",
		"client_email": "robo@evinha-etl.iam.gserviceaccount.com",
		"private_key": "FAKE-PRIVATE-KEY-NAO-E-REAL-SENTINELA-NUNCA-DEVOLVIDA"
	}`
	if err := os.WriteFile(caminho, []byte(conteudo), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	got, err := EmailDaCredencial(caminho)
	if err != nil {
		t.Fatalf("EmailDaCredencial: %v", err)
	}
	if got != "robo@evinha-etl.iam.gserviceaccount.com" {
		t.Fatalf("got %q, want o client_email", got)
	}
}

func TestEmailDaCredencial_NuncaDevolveAChavePrivada(t *testing.T) {
	dir := t.TempDir()
	caminho := filepath.Join(dir, "sa.json")
	conteudo := `{"client_email": "robo@x.iam.gserviceaccount.com", "private_key": "SENTINELA-PRIVATE-KEY"}`
	if err := os.WriteFile(caminho, []byte(conteudo), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	got, err := EmailDaCredencial(caminho)
	if err != nil {
		t.Fatalf("EmailDaCredencial: %v", err)
	}
	if strings.Contains(got, "SENTINELA-PRIVATE-KEY") {
		t.Fatal("private_key vazou no valor devolvido")
	}
}

func TestEmailDaCredencial_JSONInvalido_Recusa(t *testing.T) {
	dir := t.TempDir()
	caminho := filepath.Join(dir, "sa.json")
	if err := os.WriteFile(caminho, []byte("não é json"), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if _, err := EmailDaCredencial(caminho); err == nil {
		t.Fatal("esperava recusa: JSON inválido")
	}
}

func TestEmailDaCredencial_SemClientEmail_Recusa(t *testing.T) {
	dir := t.TempDir()
	caminho := filepath.Join(dir, "sa.json")
	if err := os.WriteFile(caminho, []byte(`{"type":"service_account"}`), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if _, err := EmailDaCredencial(caminho); err == nil {
		t.Fatal("esperava recusa: sem client_email")
	}
}
