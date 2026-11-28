package pessoas

import (
	"regexp"
	"strings"
)

// TipoContato é a classificação do contato de uma Pessoa — derivada na
// LEITURA (link a exibir, espelho em TypeScript) e na ESCRITA (chave de
// busca persistida, este arquivo). NUNCA persistida como discriminador: o
// campo `contact` continua string livre (BR-AF-AGD-020, Analyst.md
// §Não-objetivos) — a classificação é recalculada a cada leitura/escrita,
// nunca gravada.
type TipoContato string

const (
	ContatoTelefone  TipoContato = "telefone"
	ContatoUsername  TipoContato = "username"
	ContatoInstagram TipoContato = "instagram"
	ContatoLivre     TipoContato = "livre"
)

// usernameGrammar é a gramática SIMPLIFICADA decidida no gate de Fase 1
// (Analyst.md §Roteamento do contato) — não a gramática completa da Central
// de Ajuda do WhatsApp (que também recusa ponto duplo, ponto líder/final e
// sufixo tipo domínio). 3–30 caracteres, só minúsculas/dígitos/ponto/
// sublinhado. "Ao menos uma letra" NÃO está na regex — Go regexp não tem
// lookahead — e é checado à parte por casaGramaticaUsername.
var usernameGrammar = regexp.MustCompile(`^[a-z0-9._]{3,30}$`)

// instagramHandleGrammar valida o handle depois do marcador `ig:` — mais
// permissiva que a gramática de username (aceita maiúsculas: o Instagram,
// diferente do WhatsApp, não é case-sensitive em handle).
var instagramHandleGrammar = regexp.MustCompile(`^[A-Za-z0-9._]{1,30}$`)

// telefoneShapeRe é o critério de FORMA do ramo telefone (Architect D2,
// harden R1-B3): sem nenhuma letra, só dígitos/+/parênteses/espaço/ponto/
// hífen. NÃO é CanonPhone — CanonPhone decide a CHAVE (E.164 canônico ou
// ""), esta regex decide o TIPO. Um valor classifica como telefone mesmo
// quando não canoniza (ex.: "555-1234", 7 dígitos → telefone, phoneKey="").
var telefoneShapeRe = regexp.MustCompile(`^[0-9+()\s.\-]+$`)

func hasLetter(s string) bool {
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') {
			return true
		}
	}
	return false
}

func hasDigit(s string) bool {
	for _, r := range s {
		if r >= '0' && r <= '9' {
			return true
		}
	}
	return false
}

// casaGramaticaUsername aplica a gramática simplificada + a exigência de ao
// menos uma letra (substituto do lookahead que Go não tem).
func casaGramaticaUsername(s string) bool {
	return usernameGrammar.MatchString(s) && hasLetter(s)
}

// ClassificarContato aplica a ordem de avaliação decidida no gate (Architect
// D2/D5, harden R2): `ig:` → `@` → dígitos/`+` → gramática de username →
// texto livre. A ORDEM IMPORTA e é testada explicitamente (harden R2): se a
// gramática fosse avaliada antes do `ig:`, a string "ig:maria" casaria a
// gramática de username (minúsculas, tem letra, sem espaço, dentro do
// tamanho) e viraria link de WhatsApp para um username "ig:maria" que não
// existe.
func ClassificarContato(raw string) TipoContato {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ContatoLivre
	}

	// 1. ig:<handle> — marcador explícito, case-insensitive. `:` nunca
	// ocorre em telefone nem em username de WhatsApp (gramática oficial não
	// o admite), então o marcador é inambíguo por construção e precisa vir
	// ANTES da gramática de username para não ser capturado por ela.
	if len(trimmed) >= 3 && strings.EqualFold(trimmed[:3], "ig:") {
		handle := strings.TrimSpace(trimmed[3:])
		handle = strings.TrimPrefix(handle, "@")
		if handle != "" && instagramHandleGrammar.MatchString(handle) {
			return ContatoInstagram
		}
		return ContatoLivre
	}

	// 2. @<username> — handle baixado para MINÚSCULAS antes da gramática: o
	// `@` já declara intenção de username, então a caixa digitada é ruído
	// (diferente do ramo pelado, ordem 4, que é case-sensitive).
	if strings.HasPrefix(trimmed, "@") {
		handle := strings.ToLower(strings.TrimPrefix(trimmed, "@"))
		if handle != "" && casaGramaticaUsername(handle) {
			return ContatoUsername
		}
		return ContatoLivre
	}

	// 3. Telefone por FORMA — sem nenhuma letra, ao menos um dígito, só
	// dígitos/+/()/espaço/./-. Vem antes da gramática de username porque
	// username exige ao menos uma letra (os dois espaços de valor nunca
	// colidem — Analyst.md §Pesquisa externa).
	if !hasLetter(trimmed) && hasDigit(trimmed) && telefoneShapeRe.MatchString(trimmed) {
		return ContatoTelefone
	}

	// 4. Username PELADO — gramática aplicada SEM baixar caixa (mantém
	// "Maria"/"Recado", com maiúscula, como texto livre — é a defesa contra
	// anotação virar link falso, Analyst.md §Edge cases).
	if casaGramaticaUsername(trimmed) {
		return ContatoUsername
	}

	// 5. Texto livre — inclui `ig:` sem handle válido e `@` sem handle
	// válido, que os ramos 1/2 já devolveram acima.
	return ContatoLivre
}

// ContatoDerivado é o resultado único de DerivarContato: o valor a GRAVAR em
// `contact` e as três chaves de busca derivadas dele. Struct (não tupla) de
// propósito (telefone-padrao-busca-final D1): um chamador que esquecesse um
// campo novo é o modo de falha que o harden R1-B1 de contato-whatsapp-pessoa
// achou na mesclagem (usernameKey apagada em silêncio).
type ContatoDerivado struct {
	// Contato é NormalizarContato(raw): E.164 quando telefone canonizável,
	// senão o texto aparado como veio.
	Contato string
	// PhoneKey é o E.164 canônico (igualdade); "" fora do ramo telefone ou
	// quando não canoniza.
	PhoneKey string
	// PhoneKeyRev são os dígitos de PhoneKey invertidos, sem "+": a busca
	// pelo FINAL do número vira prefixo nesta chave (D4).
	PhoneKeyRev string
	// UsernameKey é a chave de username (sem @, minúscula); "" fora do ramo.
	UsernameKey string
}

// DerivarContato é a ÚNICA fonte do valor gravado em `contact` e das chaves
// derivadas de pessoas/{id} — phoneKey, phoneKeyRev e usernameKey (Architect
// D1; sucede a antiga função de duas chaves, D3 do contato-whatsapp-pessoa).
// Chamada por TODO caminho que grava `contact`: CreatePessoa, UpdatePessoa,
// PreencherContatoSeVazio e pessoasmerge.Merge.
//
// PhoneKey e UsernameKey são mutuamente exclusivas por construção (um contato
// classifica como telefone OU como username, nunca os dois — a gramática de
// username exige ao menos uma letra; a forma de telefone não admite letra
// nenhuma). PhoneKeyRev só existe quando PhoneKey existe.
func DerivarContato(raw string) ContatoDerivado {
	trimmed := strings.TrimSpace(raw)
	d := ContatoDerivado{Contato: trimmed}
	switch ClassificarContato(raw) {
	case ContatoTelefone:
		if key, ok := CanonPhone(trimmed); ok {
			d.Contato = key
			d.PhoneKey = key
			d.PhoneKeyRev = reverterDigitos(key)
		}
	case ContatoUsername:
		d.UsernameKey = normalizeUsernameKey(trimmed)
	}
	return d
}

// NormalizarContato devolve o valor a gravar em `contact` (ou em
// `membros.telefone`): E.164 quando o texto é telefone E canoniza; em
// qualquer outro caso, o texto aparado como veio. Nunca recusa — a API segue
// aceitando qualquer string (BR-AF-AGD-020).
func NormalizarContato(raw string) string {
	return DerivarContato(raw).Contato
}

// reverterDigitos inverte os dígitos de um phoneKey, descartando o "+".
// "" → "". Opera em bytes: phoneKey só tem "+" e dígitos ASCII.
func reverterDigitos(phoneKey string) string {
	digits := strings.TrimPrefix(phoneKey, "+")
	if digits == "" {
		return ""
	}
	b := []byte(digits)
	for i, j := 0, len(b)-1; i < j; i, j = i+1, j-1 {
		b[i], b[j] = b[j], b[i]
	}
	return string(b)
}

// normalizeUsernameKey normaliza a chave de username: `@` líder removido,
// caixa baixa. A gramática oficial já exige minúsculas no ramo pelado, mas
// o operador digita como vier (ramo `@`, ou uma busca digitada com
// maiúscula) — normalizar É a mesma assimetria que CanonPhone já aplica ao
// telefone (entrada crua vs. chave canônica). Chamada tanto na GRAVAÇÃO
// (DerivarContato) quanto na CONSULTA (BuscaPorContato, Passo 8) — é
// isso que faz "@Maria.Silva", "maria.silva" e "@maria.silva" acharem o
// mesmo registro (Architect §Normalização de usernameKey).
func normalizeUsernameKey(trimmed string) string {
	return strings.ToLower(strings.TrimPrefix(trimmed, "@"))
}
