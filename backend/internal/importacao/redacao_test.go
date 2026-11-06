package importacao

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/jassg-to/e-vinha/backend/internal/googlesheets"
)

// redacao_test.go — o teste das sentinelas (Architect.md §D8). Monta uma
// fixture em que TODO valor textual de dado pessoal (nome, telefone,
// whatsapp, anotação/notes) é uma sentinela única, roda o pipeline inteiro
// de parse + resolução de identidade + renderização de relatório, e afirma
// que ZERO sentinelas aparecem no relatório renderizado, em qualquer
// err.Error() devolvido pelo pipeline, e num payload equivalente ao
// documento de `importacoes` (Contagens/Recusas/GuardasSuspensas/
// Candidatos/ColunasIgnoradas — os mesmos campos que o Relatorio expõe).
//
// Este teste NÃO PODE SER AFROUXADO: se falhar, o vazamento é real.

// planilhaMutavel imita a superfície mínima de *excelize.File que este
// arquivo usava (SetSheetName/NewSheet/SetCellStr) para montar fixture por
// coordenada — mas sem excelize, sem disco: guarda célula→valor em memória
// por aba, e planilha(t) converte para um googlesheets.Snapshot (via
// DeMatriz) só no fim, quando todas as sentinelas já foram plantadas
// (Architect.md §D2, Analyst.md §Privacidade: fixture nunca derivada do
// dado real, mão sempre à vista aqui).
type planilhaMutavel struct {
	porAba map[string]map[string]string
}

func novaPlanilhaMutavel() *planilhaMutavel {
	return &planilhaMutavel{porAba: map[string]map[string]string{}}
}

func (p *planilhaMutavel) SetSheetName(_, aba string) error {
	if p.porAba[aba] == nil {
		p.porAba[aba] = map[string]string{}
	}
	return nil
}

func (p *planilhaMutavel) NewSheet(aba string) (int, error) {
	if p.porAba[aba] == nil {
		p.porAba[aba] = map[string]string{}
	}
	return 0, nil
}

func (p *planilhaMutavel) SetCellStr(aba, eixo, valor string) error {
	if p.porAba[aba] == nil {
		p.porAba[aba] = map[string]string{}
	}
	p.porAba[aba][eixo] = valor
	return nil
}

// planilha converte para Planilha (googlesheets.Snapshot), com as abas na
// ordem passada — só as abas listadas entram no snapshot.
func (p *planilhaMutavel) planilha(t *testing.T, abas []string) Planilha {
	t.Helper()
	celulas := make(map[string][][]string, len(abas))
	for _, aba := range abas {
		celulas[aba] = matrizDeCelulas(t, p.porAba[aba])
	}
	return googlesheets.DeMatriz(abas, celulas)
}

const sentinelaPrefixo = "ZZSENTINELA-"

func sentinela(n *int) string {
	*n++
	return fmt.Sprintf("%s%04d", sentinelaPrefixo, *n)
}

func contemSentinela(s string) bool {
	return strings.Contains(s, sentinelaPrefixo)
}

func TestRedacao_ZeroSentinelasNoRelatorioENosErros(t *testing.T) {
	seq := 0

	// --- almoco.xlsx: 1 aba válida (evento), mais três planilhas cuja
	// primeira aba falha a validação A1/T4 (erro fatal desde AD-071/§D15),
	// com sentinela nas células validadas e numa linha que nunca deveria ser
	// lida — prova que as mensagens de erro fatal não vazam nada. ---
	almocoNome := sentinela(&seq)
	almocoTelefone := sentinela(&seq)
	fAlmoco := novaPlanilhaMutavel()
	aba := "25 de janeiro"
	must(t, fAlmoco.SetSheetName("Sheet1", aba))
	must(t, fAlmoco.SetCellStr(aba, "A1", "46047")) // serial de 2026-01-25 — texto não é mais aceito (AD-064)
	must(t, fAlmoco.SetCellStr(aba, "E2", "25.00"))
	must(t, fAlmoco.SetCellStr(aba, "F2", "25.00"))
	must(t, fAlmoco.SetCellStr(aba, "G2", "25.00"))
	must(t, fAlmoco.SetCellStr(aba, "H2", "18.00"))
	must(t, fAlmoco.SetCellStr(aba, "T4", "Notas"))
	must(t, fAlmoco.SetCellStr(aba, "A4", almocoTelefone))
	must(t, fAlmoco.SetCellStr(aba, "B4", almocoNome))
	must(t, fAlmoco.SetCellStr(aba, "C4", "ok"))
	must(t, fAlmoco.SetCellStr(aba, "D4", "here"))
	must(t, fAlmoco.SetCellStr(aba, "E4", "1"))
	// Uma segunda linha com valor AMBÍGUO (dispara err.Error() do parser de
	// dinheiro) — o valor em si também é sentinela, para provar que o erro
	// não a ecoa.
	almocoNome2 := sentinela(&seq)
	must(t, fAlmoco.SetCellStr(aba, "B5", almocoNome2))
	must(t, fAlmoco.SetCellStr(aba, "D5", "here"))
	must(t, fAlmoco.SetCellStr(aba, "E5", "1"))
	must(t, fAlmoco.SetCellStr(aba, "N5", sentinela(&seq))) // "Extra" ilegível como dinheiro

	var errosCapturados []error
	eventos, err := ParseAlmoco(fAlmoco.planilha(t, []string{aba}), "almoco.xlsx", aba)
	if err != nil {
		errosCapturados = append(errosCapturados, err)
	}

	// --- Planilhas SEPARADAS, uma por erro fatal de AD-071/§D15 (primeira
	// aba sem "Notas" em T4, A1 texto, A1 de outro ano), sem colidir com o
	// erro de dinheiro ambíguo acima. Cada uma tem uma linha de dado com
	// sentinela que NUNCA deveria ser lida, porque a validação vem antes.
	// A mensagem de "A1 fora do ano" não comporta sentinela (A1 precisa ser
	// serial numérico para chegar nela) — ali a prova é que o serial usado
	// não aparece no erro (Fase 3, R2-N3). ---
	serialForaDoAno := "46388" // 2027-01-01
	casosFatais := []struct {
		nome, a1, t4 string
	}{
		{"T4 sem Notas", "46173", sentinela(&seq)}, // A1 válido; T4 é sentinela
		{"A1 texto", sentinela(&seq), "Notas"},     // A1 é sentinela
		{"A1 fora do ano", serialForaDoAno, "Notas"},
	}
	var sentinelasAlmocoFatal []string
	for _, c := range casosFatais {
		nomeNuncaLido := sentinela(&seq)
		sentinelasAlmocoFatal = append(sentinelasAlmocoFatal, nomeNuncaLido)
		for _, v := range []string{c.a1, c.t4} {
			if contemSentinela(v) {
				sentinelasAlmocoFatal = append(sentinelasAlmocoFatal, v)
			}
		}
		fAlmocoFatal := novaPlanilhaMutavel()
		abaFatal := "Maio (impressão)"
		must(t, fAlmocoFatal.SetSheetName("Sheet1", abaFatal))
		must(t, fAlmocoFatal.SetCellStr(abaFatal, "A1", c.a1))
		must(t, fAlmocoFatal.SetCellStr(abaFatal, "E2", "25.00"))
		must(t, fAlmocoFatal.SetCellStr(abaFatal, "H2", "18.00"))
		must(t, fAlmocoFatal.SetCellStr(abaFatal, "T4", c.t4))
		must(t, fAlmocoFatal.SetCellStr(abaFatal, "B4", nomeNuncaLido))
		must(t, fAlmocoFatal.SetCellStr(abaFatal, "D4", "here"))
		must(t, fAlmocoFatal.SetCellStr(abaFatal, "E4", "1"))

		eventosFatal, errFatal := ParseAlmoco(fAlmocoFatal.planilha(t, []string{abaFatal}), "almoco.xlsx", abaFatal)
		if errFatal == nil || eventosFatal != nil {
			t.Fatalf("sanity check (%s): esperava erro fatal sem eventos, veio eventos=%+v err=%v", c.nome, eventosFatal, errFatal)
		}
		if c.a1 == serialForaDoAno && strings.Contains(errFatal.Error(), serialForaDoAno) {
			t.Errorf("erro de A1 fora do ano interpola o serial cru de A1: %v", errFatal)
		}
		errosCapturados = append(errosCapturados, errFatal)
	}

	// --- atendimento.xlsx: AF 2026 + Passe 2026 com sentinelas ---
	fAt := novaPlanilhaMutavel()
	abaAF := "AF 2026"
	must(t, fAt.SetSheetName("Sheet1", abaAF))
	must(t, fAt.SetCellStr(abaAF, "A1", "titulo"))
	must(t, fAt.SetCellStr(abaAF, "A2", "Atendente"))
	must(t, fAt.SetCellStr(abaAF, "B2", "NOME ATENDIDO"))
	must(t, fAt.SetCellStr(abaAF, "C2", "WHATSAPP"))
	must(t, fAt.SetCellStr(abaAF, "D2", "Data"))
	must(t, fAt.SetCellStr(abaAF, "E2", "Horário"))
	must(t, fAt.SetCellStr(abaAF, "F2", "Status"))
	must(t, fAt.SetCellStr(abaAF, "G2", "Anotação"))
	atendenteSentinela := sentinela(&seq)
	nomeAtendidoSentinela := sentinela(&seq)
	whatsappSentinela := sentinela(&seq)
	anotacaoSentinela := sentinela(&seq)
	must(t, fAt.SetCellStr(abaAF, "A3", atendenteSentinela))
	must(t, fAt.SetCellStr(abaAF, "B3", nomeAtendidoSentinela))
	must(t, fAt.SetCellStr(abaAF, "C3", whatsappSentinela))
	must(t, fAt.SetCellStr(abaAF, "D3", "2026-06-24"))
	must(t, fAt.SetCellStr(abaAF, "E3", "6:10 PM - 6:35 PM"))
	must(t, fAt.SetCellStr(abaAF, "F3", "atendido"))
	must(t, fAt.SetCellStr(abaAF, "G3", anotacaoSentinela))

	agendamentos, ocorrenciasAF, err := ParseAtendimentoAF(fAt.planilha(t, []string{abaAF}), "atendimento.xlsx", abaAF)
	if err != nil {
		errosCapturados = append(errosCapturados, err)
	}

	abaPasse := "Passe 2026"
	if _, err := fAt.NewSheet(abaPasse); err != nil {
		t.Fatalf("NewSheet: %v", err)
	}
	must(t, fAt.SetCellStr(abaPasse, "C1", "Janeiro"))
	must(t, fAt.SetCellStr(abaPasse, "A3", "NOME ATENDIDO"))
	must(t, fAt.SetCellStr(abaPasse, "B3", "PASSES"))
	must(t, fAt.SetCellStr(abaPasse, "C3", "7"))
	nomePasseSentinela := sentinela(&seq)
	must(t, fAt.SetCellStr(abaPasse, "A4", nomePasseSentinela))
	must(t, fAt.SetCellStr(abaPasse, "B4", "1"))
	must(t, fAt.SetCellStr(abaPasse, "C4", "1"))

	passes, _, err := ParseAtendimentoPasse(fAt.planilha(t, []string{abaPasse}), "atendimento.xlsx", abaPasse)
	if err != nil {
		errosCapturados = append(errosCapturados, err)
	}

	// --- membros.xlsx com sentinelas ---
	fMembros := novaPlanilhaMutavel()
	must(t, fMembros.SetSheetName("Sheet1", abaMasterMemberList))
	must(t, fMembros.SetCellStr(abaMasterMemberList, "A1", "ID Membro"))
	must(t, fMembros.SetCellStr(abaMasterMemberList, "B1", "Nome completo"))
	must(t, fMembros.SetCellStr(abaMasterMemberList, "C1", "Email"))
	must(t, fMembros.SetCellStr(abaMasterMemberList, "D1", "Telefone"))
	must(t, fMembros.SetCellStr(abaMasterMemberList, "E1", "Endereço Completo"))
	must(t, fMembros.SetCellStr(abaMasterMemberList, "F1", "Data membro desde"))
	must(t, fMembros.SetCellStr(abaMasterMemberList, "G1", "Status atual"))
	must(t, fMembros.SetCellStr(abaMasterMemberList, "H1", "Data do último pagamento"))
	nomeMembroSentinela := sentinela(&seq)
	emailSentinela := strings.ToLower(sentinela(&seq)) + "@example.test"
	telefoneMembroSentinela := sentinela(&seq)
	must(t, fMembros.SetCellStr(abaMasterMemberList, "B2", nomeMembroSentinela))
	must(t, fMembros.SetCellStr(abaMasterMemberList, "C2", emailSentinela))
	must(t, fMembros.SetCellStr(abaMasterMemberList, "D2", telefoneMembroSentinela))
	must(t, fMembros.SetCellStr(abaMasterMemberList, "F2", "2020"))
	must(t, fMembros.SetCellStr(abaMasterMemberList, "G2", "Active"))

	if _, err := fMembros.NewSheet(abaPaymentHistory); err != nil {
		t.Fatalf("NewSheet: %v", err)
	}
	must(t, fMembros.SetCellStr(abaPaymentHistory, "A1", "ID_Transação"))
	must(t, fMembros.SetCellStr(abaPaymentHistory, "B1", "Nome do membro"))
	must(t, fMembros.SetCellStr(abaPaymentHistory, "C1", "E-mail do membro"))
	must(t, fMembros.SetCellStr(abaPaymentHistory, "D1", "Data do pagamento"))
	must(t, fMembros.SetCellStr(abaPaymentHistory, "E1", "Ano Referência"))
	nomePagamentoSentinela := sentinela(&seq)
	must(t, fMembros.SetCellStr(abaPaymentHistory, "B2", nomePagamentoSentinela))
	must(t, fMembros.SetCellStr(abaPaymentHistory, "C2", emailSentinela))
	must(t, fMembros.SetCellStr(abaPaymentHistory, "D2", "15/01/2026"))
	must(t, fMembros.SetCellStr(abaPaymentHistory, "E2", "2026"))

	if _, err := fMembros.NewSheet(abaFormResponses); err != nil {
		t.Fatalf("NewSheet: %v", err)
	}
	must(t, fMembros.SetCellStr(abaFormResponses, "A1", "Consentimento CASL"))

	membrosParseados, err := ParseMembros(
		fMembros.planilha(t, []string{abaMasterMemberList, abaPaymentHistory, abaFormResponses}),
		"membros.xlsx",
	)
	if err != nil {
		errosCapturados = append(errosCapturados, err)
	}

	// --- resolução de identidade sobre TODAS as ocorrências ---
	var ocorrenciasIdentidade []OcorrenciaIdentidade
	for _, ev := range eventos {
		for _, r := range ev.Reservas {
			ocorrenciasIdentidade = append(ocorrenciasIdentidade, OcorrenciaIdentidade{
				Origem: "almoco", NomeCru: r.Nome, TelefoneCru: r.Contato,
			})
		}
	}
	for _, a := range agendamentos {
		ocorrenciasIdentidade = append(ocorrenciasIdentidade, OcorrenciaIdentidade{
			Origem: "atendimento", NomeCru: a.NomeAtendido, TelefoneCru: a.Whatsapp,
		})
	}
	for _, p := range passes {
		ocorrenciasIdentidade = append(ocorrenciasIdentidade, OcorrenciaIdentidade{
			Origem: "atendimento", NomeCru: p.NomeAtendido,
		})
	}
	for _, m := range membrosParseados.Membros {
		ocorrenciasIdentidade = append(ocorrenciasIdentidade, OcorrenciaIdentidade{
			Origem: "membros", NomeCru: m.Nome, TelefoneCru: m.Telefone,
		})
	}
	// Duas ocorrências com o MESMO nome sentinela e telefones sentinela
	// DISTINTOS — dispara a Regra 3 (Pessoas separadas + candidato a
	// mesclagem), garantindo que o teste exercite o caminho de renderização
	// de Candidatos, não só o de Recusas.
	nomeColisaoSentinela := sentinela(&seq)
	ocorrenciasIdentidade = append(ocorrenciasIdentidade,
		OcorrenciaIdentidade{Origem: "almoco", NomeCru: nomeColisaoSentinela, TelefoneCru: "+15145550001"},
		OcorrenciaIdentidade{Origem: "atendimento", NomeCru: nomeColisaoSentinela, TelefoneCru: "+15145550002"},
	)

	pessoasResolvidas, candidatos, _ := ResolverIdentidade(ocorrenciasIdentidade)
	if len(candidatos) == 0 {
		t.Fatal("sanity check: fixture deveria produzir ao menos 1 candidato a mesclagem, para exercitar aquele caminho de renderização")
	}

	// --- Passo 21: a conferência é a ÚNICA exceção a "coordenada, nunca
	// conteúdo" — ela mostra NOMES (Architect.md §D7, Q4i) — mas continua
	// proibida de mostrar telefone/contato. O par de mesma nome sentinela
	// (nomeColisaoSentinela) é um candidato INTERNO da Etapa A, que
	// MontarPlano também transforma em ItemConferencia (grupo×grupo) — o
	// mesmo caminho de código que os itens grupo×existente.
	corresp := Corresponder(pessoasResolvidas, candidatos, Catalogo{}, ProcedenciaCarga{})
	plano := MontarPlano("emulador", FonteAlmoco, "hash-teste", Catalogo{}, ContagemModulo{}, map[string]string{}, ProcedenciaCarga{}, pessoasResolvidas, candidatos, corresp)
	conf := MontarConferenciaGravada("emulador", plano, Catalogo{})
	if len(conf.Itens) == 0 {
		t.Fatal("sanity check: o par de mesmo nome deveria virar item de conferência (grupo×grupo)")
	}
	confJSONBytes, err := json.Marshal(conf)
	if err != nil {
		t.Fatalf("json.Marshal(conf): %v", err)
	}
	confMD := renderizarConferenciaMD(conf)
	confTexto := string(confJSONBytes) + confMD

	// --- monta o Relatorio e renderiza ---
	rel := NovoRelatorio("emulador", true)
	rel.Contagens["pessoas"] = len(pessoasResolvidas)
	rel.Contagens["eventos"] = len(eventos)
	for _, ev := range eventos {
		rel.Recusas = append(rel.Recusas, ev.Ocorrencias...)
	}
	rel.Recusas = append(rel.Recusas, ocorrenciasAF...)
	rel.Pessoas = pessoasResolvidas
	rel.Candidatos = candidatos
	rel.ColunasIgnoradas = membrosParseados.ColunasIgnoradas
	rel.Avisos = append(rel.Avisos, "aviso de teste sem sentinela")

	renderizado := rel.Renderizar()

	// --- payload equivalente ao documento `importacoes` ---
	docEquivalente := fmt.Sprintf(
		"%v|%v|%v|%v|%v",
		rel.Contagens, rel.Recusas, rel.GuardasSuspensas, rel.Candidatos, rel.ColunasIgnoradas,
	)

	// telefoneESentinelas: as únicas sentinelas de TELEFONE/CONTATO puro
	// (nunca podem aparecer na conferência, nem como nome — Q4i/Q9: nem
	// telefone, nem Membro.Telefone). As demais (nomes) podem legitimamente
	// aparecer NA CONFERÊNCIA — é a exceção documentada em Architect.md §D7
	// — mas continuam proibidas no relatório/registro.
	telefoneESentinelas := []string{almocoTelefone, whatsappSentinela, emailSentinela, telefoneMembroSentinela}
	todasAsSentinelas := []string{
		almocoNome, almocoTelefone, almocoNome2, atendenteSentinela, nomeAtendidoSentinela,
		whatsappSentinela, anotacaoSentinela, nomePasseSentinela, nomeMembroSentinela,
		emailSentinela, telefoneMembroSentinela, nomePagamentoSentinela, nomeColisaoSentinela,
	}
	todasAsSentinelas = append(todasAsSentinelas, sentinelasAlmocoFatal...)

	for _, s := range todasAsSentinelas {
		if strings.Contains(renderizado, s) {
			t.Errorf("sentinela %q vazou no relatório renderizado", s)
		}
		if strings.Contains(docEquivalente, s) {
			t.Errorf("sentinela %q vazou no payload equivalente ao documento importacoes", s)
		}
	}
	for _, s := range telefoneESentinelas {
		if strings.Contains(confTexto, s) {
			t.Errorf("sentinela de telefone/contato %q vazou na conferência (JSON+md) — Q4i/Q9 proíbem isto mesmo lá", s)
		}
	}
	// nomeColisaoSentinela É um nome, e a conferência É a exceção que
	// mostra nomes (Q4i) — tem de aparecer aqui, mesmo estando ausente do
	// relatório/registro (checado acima).
	if !strings.Contains(confTexto, nomeColisaoSentinela) {
		t.Error("nomeColisaoSentinela deveria APARECER na conferência (Q4i: a exceção a \"coordenada, nunca conteúdo\") — não achei nem no JSON nem no .md")
	}
	for _, err := range errosCapturados {
		if contemSentinela(err.Error()) {
			t.Errorf("sentinela vazou em err.Error(): %v", err)
		}
	}

	// Sanity check adicional: garante que o teste realmente EXERCITOU algo
	// (não passaria trivialmente por não ter rodado nada).
	if len(pessoasResolvidas) == 0 {
		t.Fatal("sanity check: nenhuma pessoa resolvida — o teste não exercitou o pipeline")
	}
	if !strings.Contains(renderizado, "Relatório de importação") {
		t.Fatal("sanity check: Renderizar() não produziu o cabeçalho esperado")
	}
	_ = strconv.Itoa(seq) // seq só serve para gerar sentinelas únicas
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("SetCellStr: %v", err)
	}
}
