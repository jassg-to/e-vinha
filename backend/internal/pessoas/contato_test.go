package pessoas

import "testing"

// Unit puro — sem I/O, sem emulator (AD-008). A tabela de vetores abaixo é
// replicada VERBATIM em frontend/src/lib/contato.test.ts (Architect Riscos
// §R1, harden: "a tabela replicada é a mitigação, não um JSON cross-
// linguagem"). Assere só a coluna TIPO — é o que as duas linguagens
// compartilham (Contrato de classificação, Architect D2); Go e TypeScript
// derivam a chave/link de telefone cada uma com sua função (CanonPhone em
// Go, guessE164 em TS). Desde o quick fix de 2026-09-23 as duas inferem país
// com a mesma heurística — a divergência original (CanonPhone exigia "+")
// deixava 117 de 152 contatos importados sem phoneKey.
var vetoresContato = []struct {
	nome string
	raw  string
	tipo TipoContato
}{
	// --- telefone (forma, não canonização) ---
	{"10 dígitos sem +", "4165551234", ContatoTelefone},
	{"11 dígitos sem +", "14165551234", ContatoTelefone},
	{"E.164 completo", "+14165551234", ContatoTelefone},
	{"+ fora de +1/+55", "+447911123456", ContatoTelefone},
	{"parênteses/espaço/hífen", "(416) 555-1234", ContatoTelefone},

	// --- username, prefixo @ (caixa baixada antes da gramática) ---
	{"@ + username minúsculo", "@maria.silva", ContatoUsername},
	{"@ + username com maiúscula", "@Maria.Silva", ContatoUsername},
	{"@ sozinho", "@", ContatoLivre},
	{"@ + espaço interno", "@Maria Silva", ContatoLivre},

	// --- username pelado (gramática, SEM baixar caixa) ---
	{"username pelado minúsculo", "maria.silva", ContatoUsername},
	{"username pelado com dígitos e letra", "123abc", ContatoUsername},
	{"pelado com maiúscula não casa (nome próprio)", "Maria.Silva", ContatoLivre},
	{"pelado com maiúscula não casa (Recado)", "Recado", ContatoLivre},
	{"pelado só dígitos não casa (é telefone)", "123456", ContatoTelefone},
	{"curto demais (2 chars)", "ab", ContatoLivre},
	{"exatamente 30 chars (fronteira válida)", "abcdefghijklmnopqrstuvwxyz1234"[:30], ContatoUsername},
	{"31 chars (fronteira inválida)", "abcdefghijklmnopqrstuvwxyz12345", ContatoLivre},
	{"falso-positivo aceito: anotação minúscula sem espaço", "recado", ContatoUsername},

	// --- Instagram, marcador explícito ig: ---
	{"ig: minúsculo", "ig:maria", ContatoInstagram},
	{"IG: maiúsculo (case-insensitive)", "IG:maria", ContatoInstagram},
	{"Ig: misto", "Ig:Maria.Silva", ContatoInstagram},
	{"ig: sozinho, sem handle", "ig:", ContatoLivre},
	{"ig: com só espaços", "ig:   ", ContatoLivre},
	{"ig: nunca capturado pela gramática de username (ordem)", "ig:maria", ContatoInstagram},

	// --- texto livre ---
	{"vazio", "", ContatoLivre},
	{"anotação com espaço", "sem whats", ContatoLivre},
	{"anotação com espaço e maiúscula", "casa da Maria", ContatoLivre},
}

func TestClassificarContato_TabelaDeVetores(t *testing.T) {
	for _, v := range vetoresContato {
		t.Run(v.nome, func(t *testing.T) {
			got := ClassificarContato(v.raw)
			if got != v.tipo {
				t.Errorf("ClassificarContato(%q) = %q, esperava %q", v.raw, got, v.tipo)
			}
		})
	}
}

// TestDerivarChavesContato_Exclusividade assere, sobre TODOS os vetores, que
// phoneKey e usernameKey nunca estão as duas preenchidas ao mesmo tempo —
// invariante do modelo de dados (Architect §Invariante, R8) que a gramática
// garante mas nenhum tipo força.
func TestDerivarChavesContato_Exclusividade(t *testing.T) {
	for _, v := range vetoresContato {
		t.Run(v.nome, func(t *testing.T) {
			phoneKey, usernameKey := DerivarChavesContato(v.raw)
			if phoneKey != "" && usernameKey != "" {
				t.Errorf("DerivarChavesContato(%q) = (%q, %q) — as duas chaves preenchidas ao mesmo tempo",
					v.raw, phoneKey, usernameKey)
			}
		})
	}
}

func TestDerivarChavesContato_Valores(t *testing.T) {
	tests := []struct {
		nome            string
		raw             string
		wantPhoneKey    string
		wantUsernameKey string
	}{
		{"telefone sem + infere país como guessE164 (quick fix 2026-09-23)", "4165551234", "+14165551234", ""},
		{"telefone E.164 canoniza", "+14165551234", "+14165551234", ""},
		{"username com @ e maiúscula normaliza para minúscula sem @", "@Maria.Silva", "", "maria.silva"},
		{"username pelado já minúsculo", "maria.silva", "", "maria.silva"},
		{"username com @ minúsculo", "@maria.silva", "", "maria.silva"},
		{"instagram não deriva chave nenhuma", "ig:maria", "", ""},
		{"texto livre não deriva chave nenhuma", "casa da Maria", "", ""},
		{"vazio não deriva chave nenhuma", "", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.nome, func(t *testing.T) {
			phoneKey, usernameKey := DerivarChavesContato(tt.raw)
			if phoneKey != tt.wantPhoneKey {
				t.Errorf("phoneKey = %q, esperava %q", phoneKey, tt.wantPhoneKey)
			}
			if usernameKey != tt.wantUsernameKey {
				t.Errorf("usernameKey = %q, esperava %q", usernameKey, tt.wantUsernameKey)
			}
		})
	}
}

// TestClassificarContato_OrdemDeAvaliacao documenta explicitamente (R2 do
// Architect) por que a ordem ig: → @ → dígitos/+ → gramática → livre
// importa: trocar dois ramos de lugar muda o resultado sem quebrar
// compilação nem tipo.
func TestClassificarContato_OrdemDeAvaliacao(t *testing.T) {
	// Se a gramática de username fosse avaliada ANTES do marcador ig:,
	// "ig:maria" casaria a gramática (minúsculas, tem letra, sem espaço,
	// dentro do tamanho) e viraria um username "ig:maria" inexistente.
	if got := ClassificarContato("ig:maria"); got != ContatoInstagram {
		t.Fatalf("ig:maria = %q, esperava instagram (ig: precisa vencer a gramática de username)", got)
	}
	// "@" precisa ser avaliado antes da gramática pelada — @ não faz parte
	// dela (Architect D5).
	if got := ClassificarContato("@maria"); got != ContatoUsername {
		t.Fatalf("@maria = %q, esperava username", got)
	}
}
