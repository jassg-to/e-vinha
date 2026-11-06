package pessoasmerge_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/jassg-to/e-vinha/backend/internal/membros"
	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
	"github.com/jassg-to/e-vinha/backend/internal/pessoasmerge"
)

// Integration de Preview (GET /pessoas/merge/preview) — o endpoint do D6.
// Antes deste arquivo (eval 2026-08-01, Finding 2) Preview tinha 9.5% de
// cobertura: os únicos testes que o tocavam usavam cliente nil e voltavam nos
// gates pré-I/O, então tudo que depende de leitura — a restrição de endereco
// por papel (BR-MBR-009), o cálculo de ConsolidaMembro/PodeConcluir/
// MotivoBloqueio, a contagem de Referencias e a resolução de tombstone —
// rodava sem uma única asserção.
//
// Helpers (setup, seedPessoa, seedMembroCompleto, …) vêm de
// merge_integration_test.go, mesmo pacote de teste externo.

const enderecoAlvo = "Rua do Alvo Preview, 10"
const enderecoDup = "Rua da Duplicata Preview, 20"

// TestIntegration_Preview_EnderecoSoParaSecretario é a asserção de segurança
// que faltava: BR-MBR-009 restringe endereco ao secretario, e a comparação do
// merge foi o PRIMEIRO endpoint de fora do módulo Membros a expor campos de
// Membro (por isso a regra precisou ser alargada no Step 29b).
//
// Verifica nos dois papéis e nos dois lados, e — o que fecha de vez o R1-B1 —
// no JSON serializado: a chave "endereco" não pode nem aparecer no wire para
// quem não é secretario.
func TestIntegration_Preview_EnderecoSoParaSecretario(t *testing.T) {
	client, svc := setup(t)
	defer client.Close()
	ctx := context.Background()

	targetID := seedPessoa(t, client, "Prev Alvo", "")
	duplicateID := seedPessoa(t, client, "Prev Duplicado", "")
	seedMembroCompleto(t, client, targetID, "2022-01-01", enderecoAlvo, true)
	seedMembroCompleto(t, client, duplicateID, "2020-01-01", enderecoDup, false)

	t.Run("secretario vê endereco dos dois lados", func(t *testing.T) {
		preview, err := svc.Preview(ctx, pessoas.Principal{Roles: gestaoSecretarioRoles()}, targetID, duplicateID)
		if err != nil {
			t.Fatalf("Preview como secretario: %v", err)
		}
		if preview.MembroTarget == nil || preview.MembroDuplicate == nil {
			t.Fatalf("esperava MembroResumo dos dois lados, veio target=%v duplicate=%v",
				preview.MembroTarget, preview.MembroDuplicate)
		}
		if preview.MembroTarget.Endereco == nil || *preview.MembroTarget.Endereco != enderecoAlvo {
			t.Errorf("endereco do target = %v, esperava %q", preview.MembroTarget.Endereco, enderecoAlvo)
		}
		if preview.MembroDuplicate.Endereco == nil || *preview.MembroDuplicate.Endereco != enderecoDup {
			t.Errorf("endereco do duplicate = %v, esperava %q", preview.MembroDuplicate.Endereco, enderecoDup)
		}
	})

	t.Run("só-gestao não vê endereco de lado nenhum", func(t *testing.T) {
		preview, err := svc.Preview(ctx, pessoas.Principal{Roles: gestaoRoles()}, targetID, duplicateID)
		if err != nil {
			t.Fatalf("Preview como só-gestao: %v", err)
		}
		if preview.MembroTarget == nil || preview.MembroDuplicate == nil {
			t.Fatalf("a EXISTÊNCIA da filiação é divulgada deliberadamente (BR-ACL-019) — os resumos devem vir")
		}
		if preview.MembroTarget.Endereco != nil {
			t.Errorf("BR-MBR-009 violada: endereco do target vazou para só-gestao (%q)", *preview.MembroTarget.Endereco)
		}
		if preview.MembroDuplicate.Endereco != nil {
			t.Errorf("BR-MBR-009 violada: endereco do duplicate vazou para só-gestao (%q)", *preview.MembroDuplicate.Endereco)
		}

		// Campos não-restritos continuam vindo — a regra filtra endereco, não
		// esconde o resumo inteiro.
		if preview.MembroTarget.DataRegistro != "2022-01-01" {
			t.Errorf("dataRegistro do target = %q, esperava 2022-01-01", preview.MembroTarget.DataRegistro)
		}
		if !preview.MembroTarget.AutorizaImagem {
			t.Errorf("autorizaImagem do target deveria vir true")
		}

		// R1-B1 no wire: a chave não pode nem existir no JSON. Guarda contra
		// alguém trocar MembroResumo.Endereco por string sem omitempty — aí o
		// ponteiro nil viraria `"endereco": ""` e o assert acima ainda passaria.
		body, err := json.Marshal(preview)
		if err != nil {
			t.Fatalf("marshal do preview: %v", err)
		}
		if strings.Contains(string(body), "endereco") {
			t.Errorf("JSON do preview para só-gestao contém a chave \"endereco\": %s", body)
		}
		if strings.Contains(string(body), enderecoAlvo) || strings.Contains(string(body), enderecoDup) {
			t.Errorf("JSON do preview para só-gestao contém o VALOR do endereco: %s", body)
		}
	})
}

// TestIntegration_Preview_TelefoneSoParaSecretario é o mesmo teste de
// TestIntegration_Preview_EnderecoSoParaSecretario, para o campo NOVO
// (contato-whatsapp-pessoa, D4): telefone de filiação segue a MESMA
// restrição de endereco no preview de mesclagem — mesmo booleano em
// membroResumoFromMembro. Telefone dos dois lados é DISTINTO de propósito
// (L-006/eval 2026-08-01): comparar dois valores iguais não afirma nada.
func TestIntegration_Preview_TelefoneSoParaSecretario(t *testing.T) {
	client, svc := setup(t)
	defer client.Close()
	ctx := context.Background()

	const telefoneAlvo = "+15145551001"
	const telefoneDup = "+15145551002"

	targetID := seedPessoa(t, client, "Prev Tel Alvo", "")
	duplicateID := seedPessoa(t, client, "Prev Tel Duplicado", "")
	msvc := membros.NewService(client)
	secretarioPr := pessoas.Principal{PessoaID: "uid-membros", Roles: gestaoSecretarioRoles()}
	membroTargetID, err := msvc.CreateMembro(ctx, secretarioPr,
		membros.CreateMembroPayload{PessoaID: targetID, DataRegistro: strPtr("2022-01-01"), Telefone: strPtr(telefoneAlvo)})
	if err != nil {
		t.Fatalf("CreateMembro target: %v", err)
	}
	_, err = msvc.CreateMembro(ctx, secretarioPr,
		membros.CreateMembroPayload{PessoaID: duplicateID, DataRegistro: strPtr("2020-01-01"), Telefone: strPtr(telefoneDup)})
	if err != nil {
		t.Fatalf("CreateMembro duplicate: %v", err)
	}
	_ = membroTargetID

	t.Run("secretario vê telefone dos dois lados", func(t *testing.T) {
		preview, err := svc.Preview(ctx, pessoas.Principal{Roles: gestaoSecretarioRoles()}, targetID, duplicateID)
		if err != nil {
			t.Fatalf("Preview como secretario: %v", err)
		}
		if preview.MembroTarget == nil || preview.MembroTarget.Telefone == nil || *preview.MembroTarget.Telefone != telefoneAlvo {
			t.Errorf("telefone do target = %v, esperava %q", preview.MembroTarget, telefoneAlvo)
		}
		if preview.MembroDuplicate == nil || preview.MembroDuplicate.Telefone == nil || *preview.MembroDuplicate.Telefone != telefoneDup {
			t.Errorf("telefone do duplicate = %v, esperava %q", preview.MembroDuplicate, telefoneDup)
		}
	})

	t.Run("só-gestao não vê telefone de lado nenhum", func(t *testing.T) {
		preview, err := svc.Preview(ctx, pessoas.Principal{Roles: gestaoRoles()}, targetID, duplicateID)
		if err != nil {
			t.Fatalf("Preview como só-gestao: %v", err)
		}
		if preview.MembroTarget == nil || preview.MembroDuplicate == nil {
			t.Fatalf("resumo deveria existir (existência é pública, BR-ACL-019)")
		}
		if preview.MembroTarget.Telefone != nil {
			t.Errorf("BR-MBR-009 violada: telefone do target vazou para só-gestao (%q)", *preview.MembroTarget.Telefone)
		}
		if preview.MembroDuplicate.Telefone != nil {
			t.Errorf("BR-MBR-009 violada: telefone do duplicate vazou para só-gestao (%q)", *preview.MembroDuplicate.Telefone)
		}
		body, err := json.Marshal(preview)
		if err != nil {
			t.Fatalf("marshal do preview: %v", err)
		}
		if strings.Contains(string(body), telefoneAlvo) || strings.Contains(string(body), telefoneDup) {
			t.Errorf("JSON do preview para só-gestao contém o VALOR do telefone: %s", body)
		}
	})
}

// TestIntegration_Preview_ConsolidaMembro_SinalizaBloqueioAntesDaEscolha cobre
// a exigência do Analyst §Behaviour de que o bloqueio por falta de secretario
// apareça JÁ na comparação, com o motivo explícito — para o operador não
// perder o trabalho ao confirmar.
func TestIntegration_Preview_ConsolidaMembro_SinalizaBloqueioAntesDaEscolha(t *testing.T) {
	client, svc := setup(t)
	defer client.Close()
	ctx := context.Background()

	targetID := seedPessoa(t, client, "Bloq Prev Alvo", "")
	duplicateID := seedPessoa(t, client, "Bloq Prev Duplicado", "")
	seedMembroCompleto(t, client, targetID, "2022-01-01", enderecoAlvo, true)
	seedMembroCompleto(t, client, duplicateID, "2020-01-01", enderecoDup, false)

	const motivoEsperado = "Ambas as pessoas possuem registro de membro. Concluir esta mesclagem exige papel de secretário no módulo Membros."

	soGestao, err := svc.Preview(ctx, pessoas.Principal{Roles: gestaoRoles()}, targetID, duplicateID)
	if err != nil {
		t.Fatalf("Preview como só-gestao: %v", err)
	}
	if !soGestao.ConsolidaMembro {
		t.Errorf("ConsolidaMembro = false, esperava true (os dois lados têm Membro)")
	}
	if soGestao.PodeConcluir {
		t.Errorf("PodeConcluir = true, esperava false (só-gestao não consolida)")
	}
	if soGestao.MotivoBloqueio != motivoEsperado {
		t.Errorf("MotivoBloqueio = %q, esperava %q", soGestao.MotivoBloqueio, motivoEsperado)
	}

	comSecretario, err := svc.Preview(ctx, pessoas.Principal{Roles: gestaoSecretarioRoles()}, targetID, duplicateID)
	if err != nil {
		t.Fatalf("Preview como secretario: %v", err)
	}
	if !comSecretario.ConsolidaMembro {
		t.Errorf("ConsolidaMembro = false para secretario, esperava true")
	}
	if !comSecretario.PodeConcluir {
		t.Errorf("PodeConcluir = false para secretario, esperava true")
	}
	if comSecretario.MotivoBloqueio != "" {
		t.Errorf("MotivoBloqueio = %q, esperava vazio quando PodeConcluir", comSecretario.MotivoBloqueio)
	}
}

// TestIntegration_Preview_ContaReferenciasDaDuplicata verifica a contagem que
// a tela mostra antes de confirmar — inclusive a query de collection group
// atravessando eventos diferentes. Sem Membro no target: não consolida, então
// um ator só-gestao conclui (BR-ACL-019).
func TestIntegration_Preview_ContaReferenciasDaDuplicata(t *testing.T) {
	client, svc := setup(t)
	defer client.Close()
	ctx := context.Background()

	targetID := seedPessoa(t, client, "Ref Prev Alvo", "")
	duplicateID := seedPessoa(t, client, "Ref Prev Duplicado", "")

	ev1 := seedEvento(t, client, dataFutura(t, 12))
	ev2 := seedEvento(t, client, dataFutura(t, 42))
	seedReserva(t, client, ev1, "Ref R1", duplicateID)
	seedReserva(t, client, ev2, "Ref R2", duplicateID)
	seedAgendamento(t, client, "Ref AG", duplicateID)
	seedMembroCompleto(t, client, duplicateID, "2021-01-01", enderecoDup, false)

	// Uma reserva do TARGET não deve entrar na conta: o D0 diz que referência
	// do target não é tocada, então contá-la inflaria o aviso da tela.
	seedReserva(t, client, ev1, "Ref do alvo", targetID)

	preview, err := svc.Preview(ctx, pessoas.Principal{Roles: gestaoRoles()}, targetID, duplicateID)
	if err != nil {
		t.Fatalf("Preview: %v", err)
	}
	if preview.Referencias.Reservas != 2 {
		t.Errorf("Referencias.Reservas = %d, esperava 2 (só as da duplicata, em dois eventos)", preview.Referencias.Reservas)
	}
	if preview.Referencias.Agendamentos != 1 {
		t.Errorf("Referencias.Agendamentos = %d, esperava 1", preview.Referencias.Agendamentos)
	}
	if preview.Referencias.Membros != 1 {
		t.Errorf("Referencias.Membros = %d, esperava 1", preview.Referencias.Membros)
	}
	if preview.ConsolidaMembro {
		t.Errorf("ConsolidaMembro = true, esperava false (só a duplicata tem Membro)")
	}
	if !preview.PodeConcluir {
		t.Errorf("PodeConcluir = false, esperava true (sem consolidação, só-gestao basta)")
	}
	if preview.MembroTarget != nil {
		t.Errorf("MembroTarget deveria ser nil (target não tem Membro), veio %+v", preview.MembroTarget)
	}
	if preview.MembroDuplicate == nil {
		t.Errorf("MembroDuplicate não deveria ser nil")
	}
}

// TestIntegration_Preview_IDTombstonedResolveAoCanonico garante que a
// comparação resolve o ponteiro igual ao Merge (D11) e devolve qual registro
// foi de fato usado — é o que a tela mostra ao operador antes de escolher.
func TestIntegration_Preview_IDTombstonedResolveAoCanonico(t *testing.T) {
	client, svc := setup(t)
	defer client.Close()
	ctx := context.Background()

	x := seedPessoa(t, client, "Prev X Canonico", "")
	y := seedPessoa(t, client, "Prev Y Absorvida", "")
	z := seedPessoa(t, client, "Prev Z Nova", "")

	if _, err := svc.Merge(ctx, pessoas.Principal{PessoaID: "uid-gestao", Roles: gestaoRoles()}, pessoasmerge.MergePessoasPayload{
		TargetID: x, DuplicateID: y, Name: pessoasmerge.OrigemTarget, Contact: pessoasmerge.OrigemTarget,
	}); err != nil {
		t.Fatalf("merge preparatório (Y em X): %v", err)
	}

	// Operador mira Y, que agora é tombstone apontando para X.
	preview, err := svc.Preview(ctx, pessoas.Principal{Roles: gestaoRoles()}, y, z)
	if err != nil {
		t.Fatalf("Preview com target tombstoned: %v", err)
	}
	if preview.ResolvedTargetID != x {
		t.Errorf("ResolvedTargetID = %s, esperava %s (resolução ao canônico)", preview.ResolvedTargetID, x)
	}
	if preview.ResolvedDuplicateID != z {
		t.Errorf("ResolvedDuplicateID = %s, esperava %s", preview.ResolvedDuplicateID, z)
	}
	if preview.Target == nil || preview.Target.ID != x {
		t.Errorf("Preview.Target deveria ser o canônico X (%s), veio %+v", x, preview.Target)
	}

	// Os dois lados resolvendo ao mesmo canônico → 400, mesmo no Preview.
	if _, err := svc.Preview(ctx, pessoas.Principal{Roles: gestaoRoles()}, x, y); err == nil {
		t.Errorf("esperava 400 ao comparar X com o tombstone que aponta para X")
	} else {
		he, ok := err.(*pessoasmerge.HTTPError)
		if !ok || he.Code != 400 {
			t.Errorf("esperava *HTTPError 400, veio %T: %v", err, err)
		}
	}
}

// TestIntegration_Preview_PessoaInexistente_Returns400 fecha o edge case do
// Analyst ("qualquer um dos dois IDs não existe → 400") no caminho de leitura.
func TestIntegration_Preview_PessoaInexistente_Returns400(t *testing.T) {
	client, svc := setup(t)
	defer client.Close()
	ctx := context.Background()

	existente := seedPessoa(t, client, "Prev Existente", "")

	_, err := svc.Preview(ctx, pessoas.Principal{Roles: gestaoRoles()}, existente, "id-que-nao-existe")
	if err == nil {
		t.Fatalf("esperava 400, veio nil")
	}
	he, ok := err.(*pessoasmerge.HTTPError)
	if !ok || he.Code != 400 {
		t.Fatalf("esperava *HTTPError 400, veio %T: %v", err, err)
	}
	if he.Message != "pessoa não encontrada" {
		t.Errorf("mensagem = %q, esperava \"pessoa não encontrada\"", he.Message)
	}
}

// guarda de compilação: os testes acima dependem do vocabulário exportado do
// pacote de membros para o papel de secretario.
var _ = membros.PapelSecretario
var _ = pessoas.Collection
