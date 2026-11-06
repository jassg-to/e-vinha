package main

import (
	"strings"
	"testing"
	"time"

	"github.com/jassg-to/e-vinha/backend/internal/carga"
	"github.com/jassg-to/e-vinha/backend/internal/importacao"
)

// TestMontarExecucaoProducao_CarregaAConferencia é o teste do fio de produção
// do CLI (EvalReport finding 1): sem Conferencia em OpcoesExecucao, as
// decisões da dona, a Barreira 3b e o desafio recalculado são descartados.
func TestMontarExecucaoProducao_CarregaAConferencia(t *testing.T) {
	dir := t.TempDir()
	politica, err := carga.ConstruirPolitica(carga.Regra(""), nil, nil)
	if err != nil {
		t.Fatalf("ConstruirPolitica: %v", err)
	}
	conf := importacao.ConferenciaGravada{
		Versao: 2 /* versaoConferenciaAtual, não exportada */, ConferenciaID: "conf-id-1", Destino: "producao",
		Fonte: "almoco", GeradoEm: time.Now(), HashFonte: "h", Desafio: "x",
		Politica: importacao.PoliticaParaMapa(politica),
		Itens: []importacao.ItemConferenciaJSON{{
			Codigo: "C-001", ID: "item-1", Decisao: "aprovar",
			LadoA: importacao.LadoConferenciaJSON{Tipo: "planilha"}, LadoB: importacao.LadoConferenciaJSON{Tipo: "existente"},
		}},
	}
	caminho, err := importacao.EmitirConferencia(dir, conf)
	if err != nil {
		t.Fatalf("EmitirConferencia: %v", err)
	}

	var lido string
	opProd, opExec, err := montarExecucaoProducao(caminho, importacao.FonteAlmoco, "h", politica, false, "gs://bk",
		carga.Regra(""), nil, "exec-x", func() string { return lido })
	if err != nil {
		t.Fatalf("montarExecucaoProducao: %v", err)
	}
	if opExec.Conferencia == nil {
		t.Fatal("OpcoesExecucao.Conferencia ficou nil: decisões, Barreira 3b e desafio recalculado seriam ignorados")
	}
	if opExec.Conferencia.ConferenciaID != "conf-id-1" || opExec.Conferencia.Itens[0].Decisao != "aprovar" {
		t.Errorf("Conferencia carregada não é a do --conferido: %+v", opExec.Conferencia)
	}
	if opExec.Simular || opExec.Fonte != importacao.FonteAlmoco || opExec.AssumirTrava != "exec-x" || opExec.Backup != "gs://bk" {
		t.Errorf("opções de execução incoerentes: %+v", opExec)
	}
	if opProd.Backup != "gs://bk" || opProd.HashesAtuais["almoco"] != "h" {
		t.Errorf("opções da Barreira 3a incoerentes: %+v", opProd)
	}
	if opExec.ConfirmarDesafio == nil {
		t.Fatal("ConfirmarDesafio ausente")
	}
	lido = "desafio certo"
	if err := opExec.ConfirmarDesafio("desafio certo"); err != nil {
		t.Errorf("desafio igual deveria passar: %v", err)
	}
	lido = "outro"
	if err := opExec.ConfirmarDesafio("desafio certo"); err == nil {
		t.Error("desafio diferente deveria ser recusado")
	}
}

func TestMontarExecucaoProducao_SemConferenciaLegivel_Recusa(t *testing.T) {
	politica, _ := carga.ConstruirPolitica(carga.Regra(""), nil, nil)
	_, _, err := montarExecucaoProducao(t.TempDir()+"/nao-existe.json", importacao.FonteAlmoco, "h", politica, false, "gs://bk",
		carga.Regra(""), nil, "", func() string { return "" })
	if err == nil || strings.TrimSpace(err.Error()) == "" {
		t.Fatalf("esperava recusa sem conferência, veio %v", err)
	}
}
