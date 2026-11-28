package migracaocontatos

import "testing"

// Unit puro, sem emulador. O foco é: (1) cada categoria cai na ação certa;
// (2) o plano é idempotente — aplicar o resultado e replanejar dá "nada".

func aplicarNoEstado(c CamposPessoa, p PlanoPessoa) CamposPessoa {
	switch p.Acao {
	case AcaoNormalizarContato:
		c.Contact = p.Novo.Contato
		fallthrough
	case AcaoSoChaves:
		c.PhoneKey, c.PhoneKeyRev, c.UsernameKey = p.Novo.PhoneKey, p.Novo.PhoneKeyRev, p.Novo.UsernameKey
	}
	return c
}

func TestPlanejarPessoa_Categorias(t *testing.T) {
	tests := []struct {
		nome       string
		in         CamposPessoa
		wantAcao   Acao
		wantCat    Categoria
		wantOrigem Origem
	}{
		{"telefone formatado com + → normaliza (explícito)",
			CamposPessoa{Contact: "+1 (416) 555-1234", PhoneKey: "+14165551234", PhoneKeyRev: "43215556141"},
			AcaoNormalizarContato, CategoriaTelefone, OrigemExplicito},
		{"telefone sem + inferido +1",
			CamposPessoa{Contact: "416 555 1234", PhoneKey: "+14165551234"},
			AcaoNormalizarContato, CategoriaTelefone, OrigemInferidoMais1},
		{"11 dígitos com 1 inferido +1",
			CamposPessoa{Contact: "14165551234"},
			AcaoNormalizarContato, CategoriaTelefone, OrigemInferidoMais1},
		{"celular BR sem + inferido +55",
			CamposPessoa{Contact: "11987654321"},
			AcaoNormalizarContato, CategoriaTelefone, OrigemInferidoMais55},
		{"já E.164 mas sem phoneKeyRev → só chaves",
			CamposPessoa{Contact: "+14165551234", PhoneKey: "+14165551234"},
			AcaoSoChaves, CategoriaTelefone, OrigemExplicito},
		{"já E.164 com tudo em dia → nada",
			CamposPessoa{Contact: "+14165551234", PhoneKey: "+14165551234", PhoneKeyRev: "43215556141"},
			AcaoNada, CategoriaTelefone, OrigemExplicito},
		{"phoneKey antiga (pré-correção dos 11 dígitos) → normaliza",
			CamposPessoa{Contact: "14165551234", PhoneKey: "+5514165551234"},
			AcaoNormalizarContato, CategoriaTelefone, OrigemInferidoMais1},
		{"telefone não canonizável → nada (valor fica como veio)",
			CamposPessoa{Contact: "555-1234"},
			AcaoNada, CategoriaTelefoneNaoCanon, OrigemNenhuma},
		{"não canonizável com espaço nas pontas → nada, sem regravar (R1-W6)",
			CamposPessoa{Contact: " 555-1234"},
			AcaoNada, CategoriaTelefoneNaoCanon, OrigemNenhuma},
		{"texto livre com espaço no fim → nada (R1-W6)",
			CamposPessoa{Contact: "Recado "},
			AcaoNada, CategoriaNaoTelefone, OrigemNenhuma},
		{"username sem usernameKey → só chaves",
			CamposPessoa{Contact: "@maria.silva"},
			AcaoSoChaves, CategoriaNaoTelefone, OrigemNenhuma},
		{"username com chave em dia → nada",
			CamposPessoa{Contact: "@maria.silva", UsernameKey: "maria.silva"},
			AcaoNada, CategoriaNaoTelefone, OrigemNenhuma},
		{"Instagram → nada",
			CamposPessoa{Contact: "ig:maria"},
			AcaoNada, CategoriaNaoTelefone, OrigemNenhuma},
		{"vazio → nada",
			CamposPessoa{},
			AcaoNada, CategoriaVazio, OrigemNenhuma},
		{"chave residual de contato vazio → só chaves",
			CamposPessoa{PhoneKey: "+14165551234"},
			AcaoSoChaves, CategoriaVazio, OrigemNenhuma},
		{"tombstone → ignora, mesmo com contato cru",
			CamposPessoa{Contact: "416 555 1234", MergedInto: "outra"},
			AcaoIgnorarTombstone, CategoriaTombstone, OrigemNenhuma},
	}
	for _, tt := range tests {
		t.Run(tt.nome, func(t *testing.T) {
			got := PlanejarPessoa(tt.in)
			if got.Acao != tt.wantAcao || got.Categoria != tt.wantCat || got.Origem != tt.wantOrigem {
				t.Errorf("PlanejarPessoa = {%s %s %s}, esperava {%s %s %s}",
					got.Acao, got.Categoria, got.Origem, tt.wantAcao, tt.wantCat, tt.wantOrigem)
			}
		})
	}
}

func TestPlanejarPessoa_Idempotente(t *testing.T) {
	entradas := []CamposPessoa{
		{Contact: "+1 (416) 555-1234"}, {Contact: "416 555 1234"}, {Contact: "14165551234"},
		{Contact: "11987654321"}, {Contact: "+55 (11) 98765-4321"}, {Contact: "555-1234"},
		{Contact: " 555-1234"}, {Contact: "Recado "}, {Contact: "@Maria.Silva"}, {Contact: "maria.silva"},
		{Contact: "ig:maria"}, {Contact: ""}, {PhoneKey: "+14165551234"},
		{Contact: "+14165551234", PhoneKey: "+14165551234"},
	}
	for _, in := range entradas {
		depois := aplicarNoEstado(in, PlanejarPessoa(in))
		if again := PlanejarPessoa(depois); again.Acao != AcaoNada {
			t.Errorf("replanejar %+v → %+v deu %s, esperava nada (não idempotente)", in, depois, again.Acao)
		}
	}
}

func TestPlanejarMembro(t *testing.T) {
	tests := []struct {
		nome       string
		in         string
		wantAcao   Acao
		wantNovo   string
		wantCat    Categoria
		wantOrigem Origem
	}{
		{"formatado → normaliza", "+1 (514) 555-0042", AcaoNormalizarContato, "+15145550042", CategoriaTelefone, OrigemExplicito},
		{"sem + inferido +1", "(514) 555-0042", AcaoNormalizarContato, "+15145550042", CategoriaTelefone, OrigemInferidoMais1},
		{"celular BR inferido +55", "11987654321", AcaoNormalizarContato, "+5511987654321", CategoriaTelefone, OrigemInferidoMais55},
		{"já E.164 → nada", "+15145550042", AcaoNada, "+15145550042", CategoriaTelefone, OrigemExplicito},
		{"não canonizável → nada", " 555-1234", AcaoNada, "555-1234", CategoriaTelefoneNaoCanon, OrigemNenhuma},
		{"texto livre → nada", "Recado ", AcaoNada, "Recado", CategoriaNaoTelefone, OrigemNenhuma},
		{"vazio → nada", "", AcaoNada, "", CategoriaVazio, OrigemNenhuma},
	}
	for _, tt := range tests {
		t.Run(tt.nome, func(t *testing.T) {
			got := PlanejarMembro(tt.in)
			if got.Acao != tt.wantAcao || got.Novo != tt.wantNovo || got.Categoria != tt.wantCat || got.Origem != tt.wantOrigem {
				t.Errorf("PlanejarMembro(%q) = %+v", tt.in, got)
			}
			// idempotência: o valor planejado, replanejado, não gera ação.
			if again := PlanejarMembro(got.Novo); again.Acao != AcaoNada {
				t.Errorf("replanejar %q deu %s", got.Novo, again.Acao)
			}
		})
	}
}
