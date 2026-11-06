package importacao

import (
	"reflect"
	"testing"
)

func oc(origem, nome, telefone string) OcorrenciaIdentidade {
	return OcorrenciaIdentidade{Origem: origem, NomeCru: nome, TelefoneCru: telefone}
}

func TestResolverIdentidade_Regra1_TelefoneIgual(t *testing.T) {
	ocorrencias := []OcorrenciaIdentidade{
		oc("almoco", "Zeze", "+15145550100"),
		oc("atendimento", "Jose Silva", "+15145550100"), // nome BEM diferente, mesmo telefone
	}
	resolvidas, candidatos, _ := ResolverIdentidade(ocorrencias)
	if len(resolvidas) != 1 {
		t.Fatalf("esperava 1 pessoa (telefone igual funde apesar do nome diferente), veio %d", len(resolvidas))
	}
	if len(candidatos) != 0 {
		t.Fatalf("não esperava candidato a mesclagem aqui, veio %+v", candidatos)
	}
}

func TestResolverIdentidade_Regra2_MesmoNomeUmaSoComTelefone(t *testing.T) {
	ocorrencias := []OcorrenciaIdentidade{
		oc("membros", "Maria Silva", "+15145550200"),
		oc("almoco", "maria silva", ""), // mesmo fold, sem telefone
	}
	resolvidas, candidatos, _ := ResolverIdentidade(ocorrencias)
	if len(resolvidas) != 1 {
		t.Fatalf("esperava 1 pessoa, veio %d: %+v", len(resolvidas), resolvidas)
	}
	// D6 (contato-whatsapp-pessoa, harden R2-B2): o telefone só de "membros"
	// NÃO alimenta o contato da Pessoa — só almoco/atendimento alimentam.
	// Como a ocorrência almoco não tem telefone, o contato da Pessoa fica
	// vazio (o telefone ONCA vai só para Membro.Telefone, Passo 13b).
	if resolvidas[0].Telefone != "" {
		t.Errorf("contato da Pessoa NÃO deveria vir de uma ocorrência 'membros' (D6) — esperava vazio, veio %q", resolvidas[0].Telefone)
	}
	if len(candidatos) != 0 {
		t.Fatalf("não esperava candidato, veio %+v", candidatos)
	}
}

// TestResolverIdentidade_D6_ContatoIgnoraOcorrenciaMembros cobre o
// comportamento novo diretamente: um grupo membros+almoco resolve o contato
// do ALMOCO, nunca do membros, mesmo com o membros tendo maior precedência
// de origem (a precedência de CONTATO mudou, a de nome não).
func TestResolverIdentidade_D6_ContatoIgnoraOcorrenciaMembros(t *testing.T) {
	ocorrencias := []OcorrenciaIdentidade{
		oc("membros", "Ana Beatriz", "+15145550210"),
		oc("almoco", "ana beatriz", "+15145550210"), // mesmo telefone — funde por Regra 1
	}
	resolvidas, _, _ := ResolverIdentidade(ocorrencias)
	if len(resolvidas) != 1 {
		t.Fatalf("esperava 1 pessoa (mesmo telefone, Regra 1 funde), veio %d: %+v", len(resolvidas), resolvidas)
	}
	if resolvidas[0].Telefone != "+15145550210" {
		t.Errorf("esperava contato '+15145550210' (vindo da ocorrência almoco, não membros), veio %q", resolvidas[0].Telefone)
	}
	if resolvidas[0].Nome != "Ana Beatriz" {
		t.Errorf("nome ainda deveria vir de 'membros' (maior precedência) — D6 só muda telefone, veio %q", resolvidas[0].Nome)
	}
}

// TestResolverIdentidade_D6_SoMembros_ContatoVazio: uma pessoa que só
// aparece na planilha de Membros nasce com contato "" — consequência aceita
// de D6 (Architect: "um associado que não aparece no Almoço nem no AF fica
// sem link de WhatsApp operacional até alguém preencher o contato").
func TestResolverIdentidade_D6_SoMembros_ContatoVazio(t *testing.T) {
	ocorrencias := []OcorrenciaIdentidade{
		oc("membros", "Carlos Eduardo", "+15145550220"),
	}
	resolvidas, _, _ := ResolverIdentidade(ocorrencias)
	if len(resolvidas) != 1 {
		t.Fatalf("esperava 1 pessoa, veio %d", len(resolvidas))
	}
	if resolvidas[0].Telefone != "" {
		t.Errorf("esperava contato vazio (só-membros nunca alimenta contato, D6), veio %q", resolvidas[0].Telefone)
	}
	if resolvidas[0].Nome != "Carlos Eduardo" {
		t.Errorf("nome deveria continuar vindo de membros, veio %q", resolvidas[0].Nome)
	}
}

// TestResolverIdentidade_D6_Regra1_AindaFundeMembrosEAlmoco_MesmoTelefone
// prova que a DEDUPLICAÇÃO (Regra 1, phoneKey por ocorrência) continua
// indexando TODAS as origens, inclusive membros — D6 só muda o que
// ALIMENTA o contato, nunca o que a escada usa para reconhecer a mesma
// pessoa. Se isso mudasse, a mesma pessoa voltaria a ser dividida em duas
// (Architect D6, "Consequência aceita").
func TestResolverIdentidade_D6_Regra1_AindaFundeMembrosEAlmoco_MesmoTelefone(t *testing.T) {
	ocorrencias := []OcorrenciaIdentidade{
		oc("membros", "Debora Lima", "+15145550230"),
		oc("almoco", "Nome Bem Diferente", "+15145550230"), // nome não bate, telefone bate
	}
	resolvidas, candidatos, _ := ResolverIdentidade(ocorrencias)
	if len(resolvidas) != 1 {
		t.Fatalf("esperava 1 pessoa (Regra 1 funde por telefone, independente da origem), veio %d: %+v", len(resolvidas), resolvidas)
	}
	if len(candidatos) != 0 {
		t.Fatalf("não esperava candidato (fusão incondicional por telefone), veio %+v", candidatos)
	}
}

func TestResolverIdentidade_Regra3_TelefonesDistintos_SeparaEMarcaCandidato(t *testing.T) {
	ocorrencias := []OcorrenciaIdentidade{
		oc("membros", "Joao Souza", "+15145550300"),
		oc("atendimento", "Joao Souza", "+15145550400"), // mesmo fold, telefone DIFERENTE
		oc("almoco", "Joao Souza", ""),                  // mesmo fold, sem telefone
	}
	resolvidas, candidatos, _ := ResolverIdentidade(ocorrencias)
	if len(resolvidas) != 3 {
		t.Fatalf("esperava 3 pessoas separadas (2 por telefone + 1 sem telefone), veio %d: %+v", len(resolvidas), resolvidas)
	}
	if len(candidatos) != 1 {
		t.Fatalf("esperava 1 candidato a mesclagem cobrindo o grupo inteiro, veio %+v", candidatos)
	}
	if len(candidatos[0].Grupo) != 3 {
		t.Fatalf("candidato deveria cobrir as 3 pessoas, veio %+v", candidatos[0].Grupo)
	}
}

func TestResolverIdentidade_Regra4_NenhumaCorrespondencia(t *testing.T) {
	ocorrencias := []OcorrenciaIdentidade{
		oc("membros", "Ana Paula", "+15145550500"),
		oc("almoco", "Beltrano Testes", "+15145550600"),
	}
	resolvidas, candidatos, _ := ResolverIdentidade(ocorrencias)
	if len(resolvidas) != 2 {
		t.Fatalf("esperava 2 pessoas próprias, veio %d", len(resolvidas))
	}
	if len(candidatos) != 0 {
		t.Fatalf("não esperava candidato, veio %+v", candidatos)
	}
}

func TestResolverIdentidade_Precedencia_MembrosAtendimentoAlmoco(t *testing.T) {
	// Mesmo fold name (accent-fold + case-fold) nas três origens, para que a
	// escolha do Nome final seja decidida pela precedência de origem, não
	// pela escada de correspondência.
	ocorrencias := []OcorrenciaIdentidade{
		oc("almoco", "fulana testes", "+15145550700"),
		oc("atendimento", "Fulana Testes", ""),
		oc("membros", "FULANA TESTES", ""),
	}
	resolvidas, _, _ := ResolverIdentidade(ocorrencias)
	if len(resolvidas) != 1 {
		t.Fatalf("esperava 1 pessoa (mesmo fold name), veio %d: %+v", len(resolvidas), resolvidas)
	}
	if resolvidas[0].Nome != "FULANA TESTES" {
		t.Errorf("nome deveria vir de 'membros' (maior precedência), veio %q", resolvidas[0].Nome)
	}
}

func TestResolverIdentidade_Determinismo_DuasExecucoesMesmaOrdem(t *testing.T) {
	ocorrencias := []OcorrenciaIdentidade{
		oc("membros", "Carlos Souza", "+15145550800"),
		oc("almoco", "Ana Paula", ""),
		oc("atendimento", "Beltrano Testes", "+15145550900"),
		oc("almoco", "Carlos Souza", "+15145550800"),
	}
	r1, c1, _ := ResolverIdentidade(ocorrencias)
	r2, c2, _ := ResolverIdentidade(ocorrencias)
	if !reflect.DeepEqual(r1, r2) {
		t.Fatalf("duas execuções produziram ordens diferentes:\n%+v\n%+v", r1, r2)
	}
	if !reflect.DeepEqual(c1, c2) {
		t.Fatalf("candidatos divergiram entre execuções:\n%+v\n%+v", c1, c2)
	}
}

func TestResolverIdentidade_CandidatoPorPrefixo(t *testing.T) {
	ocorrencias := []OcorrenciaIdentidade{
		oc("membros", "Maria S", "+15145551000"),
		oc("almoco", "Maria Silva", "+15145551100"), // telefone diferente, fold prefixo
	}
	resolvidas, candidatos, _ := ResolverIdentidade(ocorrencias)
	if len(resolvidas) != 2 {
		t.Fatalf("esperava 2 pessoas distintas (fold names diferentes), veio %d", len(resolvidas))
	}
	achouPrefixo := false
	for _, c := range candidatos {
		if c.Motivo == "nome prefixo do outro" {
			achouPrefixo = true
		}
	}
	if !achouPrefixo {
		t.Fatalf("esperava candidato por prefixo, veio %+v", candidatos)
	}
}

func TestResolverIdentidade_CandidatoPorPrimeiroEUltimoToken(t *testing.T) {
	ocorrencias := []OcorrenciaIdentidade{
		oc("membros", "Maria Silva", "+15145551200"),
		oc("almoco", "Maria Aparecida Silva", "+15145551300"),
	}
	_, candidatos, _ := ResolverIdentidade(ocorrencias)
	achou := false
	for _, c := range candidatos {
		if c.Motivo == "primeiro e último token iguais" {
			achou = true
		}
	}
	if !achou {
		t.Fatalf("esperava candidato por primeiro+último token, veio %+v", candidatos)
	}
}

// TestResolverIdentidade_FoneEvidencia_SoMembros_DiferenteDeTelefonePublico
// prova o acréscimo de §D5 (Passo 7): FoneEvidencia de um grupo só-Membros é
// a phoneKey do telefone de Membros — mas Telefone/PhoneKey (o CONTATO
// exibível/gravável da Pessoa, D6/AD-062) continuam "" porque a única
// ocorrência é de origem "membros".
func TestResolverIdentidade_FoneEvidencia_SoMembros_DiferenteDeTelefonePublico(t *testing.T) {
	ocorrencias := []OcorrenciaIdentidade{
		oc("membros", "Carlos Eduardo", "+15145550220"),
	}
	resolvidas, _, _ := ResolverIdentidade(ocorrencias)
	if len(resolvidas) != 1 {
		t.Fatalf("esperava 1 pessoa, veio %d", len(resolvidas))
	}
	if resolvidas[0].FoneEvidencia != "+15145550220" {
		t.Errorf("FoneEvidencia = %q, esperava a phoneKey do telefone de Membros (+15145550220)", resolvidas[0].FoneEvidencia)
	}
	if resolvidas[0].Telefone != "" {
		t.Errorf("Telefone (contato exibível) deveria continuar vazio (AD-062), veio %q", resolvidas[0].Telefone)
	}
	if resolvidas[0].PhoneKey != "" {
		t.Errorf("PhoneKey (contato exibível) deveria continuar vazio (AD-062), veio %q", resolvidas[0].PhoneKey)
	}
}

// TestResolverIdentidade_FoneEvidencia_GrupoSemTelefone_Vazia prova que
// FoneEvidencia é "" quando nenhuma ocorrência do grupo tem telefone
// canonizável — não confunde com "não verificado".
func TestResolverIdentidade_FoneEvidencia_GrupoSemTelefone_Vazia(t *testing.T) {
	ocorrencias := []OcorrenciaIdentidade{
		oc("almoco", "Sem Telefone Nenhum", ""),
	}
	resolvidas, _, _ := ResolverIdentidade(ocorrencias)
	if len(resolvidas) != 1 {
		t.Fatalf("esperava 1 pessoa, veio %d", len(resolvidas))
	}
	if resolvidas[0].FoneEvidencia != "" {
		t.Errorf("FoneEvidencia deveria ser vazia, veio %q", resolvidas[0].FoneEvidencia)
	}
}

func TestResolverIdentidade_IndicePessoaPorOcorrencia_LigaDeVoltaCorretamente(t *testing.T) {
	ocorrencias := []OcorrenciaIdentidade{
		oc("membros", "Fulana Testes", "+15145552000"),    // 0
		oc("almoco", "fulana testes", ""),                 // 1 — mesma pessoa (regra 2)
		oc("atendimento", "Outra Pessoa", "+15145552100"), // 2 — pessoa distinta
	}
	resolvidas, _, indice := ResolverIdentidade(ocorrencias)
	if len(indice) != 3 {
		t.Fatalf("esperava mapeamento para as 3 ocorrências originais, veio %d", len(indice))
	}
	if indice[0] != indice[1] {
		t.Fatalf("ocorrências 0 e 1 deveriam apontar para a MESMA pessoa (regra 2), vieram %d e %d", indice[0], indice[1])
	}
	if indice[2] == indice[0] {
		t.Fatalf("ocorrência 2 é pessoa distinta, não deveria apontar para o mesmo índice")
	}
	if resolvidas[indice[0]].Nome != "Fulana Testes" {
		t.Fatalf("pessoa apontada por indice[0] tem nome %q, esperava 'Fulana Testes'", resolvidas[indice[0]].Nome)
	}
}
