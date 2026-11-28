package importacao

import (
	"context"
	"fmt"
	"time"

	"cloud.google.com/go/firestore"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// travaDocID é o nome fixo do documento de trava — uma trava ÚNICA para
// todas as fontes (Architect.md §D8: "duas execuções de fontes diferentes
// também escrevem em pessoas, e rodando juntas as duas criariam a mesma
// pessoa nova").
const travaDocID = "trava"

// ultimaCargaDocID monta o nome do documento que aponta a última carga de
// UMA fonte — importacaoControle/ultimaCarga_<fonte> (Architect.md
// §Modelo de dados).
func ultimaCargaDocID(fonte Fonte) string {
	return "ultimaCarga_" + string(fonte)
}

func travaRef(fs *firestore.Client) *firestore.DocumentRef {
	return fs.Collection(CollectionImportacaoControle).Doc(travaDocID)
}

func execucaoRef(fs *firestore.Client, execucaoID string) *firestore.DocumentRef {
	return fs.Collection(collectionImportacoes).Doc(execucaoID)
}

// TravaAtiva é o shape do documento importacaoControle/trava (Architect.md
// §D8/§Modelo de dados).
type TravaAtiva struct {
	ExecucaoID      string
	Fonte           string
	Destino         string
	IniciadaEm      time.Time
	EscritaIniciada bool
}

// ErroTravaAtiva é devolvido quando já existe uma execução em andamento —
// nomeia execucaoId, fonte e iniciadaEm da dona anterior e explica o que
// fazer (Architect.md §D8), para quem chama (cmd/importar) poder imprimir
// a mensagem tal como veio.
type ErroTravaAtiva struct {
	Trava TravaAtiva
}

func (e *ErroTravaAtiva) Error() string {
	return fmt.Sprintf(
		"importacao: já existe uma execução em andamento (execucaoId=%s, fonte=%s, iniciada em %s) — "+
			"espere ela terminar ou, se souber que ela morreu, assuma com --assumir-trava %s",
		e.Trava.ExecucaoID, e.Trava.Fonte, e.Trava.IniciadaEm.Format(time.RFC3339), e.Trava.ExecucaoID,
	)
}

func travaData(execucaoID string, fonte Fonte, destino string, iniciadaEm time.Time, escritaIniciada bool) map[string]interface{} {
	return map[string]interface{}{
		"execucaoId":      execucaoID,
		"fonte":           string(fonte),
		"destino":         destino,
		"iniciadaEm":      iniciadaEm,
		"escritaIniciada": escritaIniciada,
	}
}

func travaDeSnap(snap *firestore.DocumentSnapshot) TravaAtiva {
	d := snap.Data()
	t := TravaAtiva{}
	if v, ok := d["execucaoId"].(string); ok {
		t.ExecucaoID = v
	}
	if v, ok := d["fonte"].(string); ok {
		t.Fonte = v
	}
	if v, ok := d["destino"].(string); ok {
		t.Destino = v
	}
	if v, ok := d["iniciadaEm"].(time.Time); ok {
		t.IniciadaEm = v
	}
	if v, ok := d["escritaIniciada"].(bool); ok {
		t.EscritaIniciada = v
	}
	return t
}

func lerTravaAtual(ctx context.Context, fs *firestore.Client) (TravaAtiva, error) {
	snap, err := travaRef(fs).Get(ctx)
	if err != nil {
		return TravaAtiva{}, err
	}
	return travaDeSnap(snap), nil
}

// TravaEmAndamento diz se há uma execução do importador com a trava na mão,
// sem escrever nada. Existe para a migração de contatos abortar em --aplicar
// quando o importador está rodando (telefone-padrao-busca-final, R1-W2): a
// migração não adquire a trava (ela é amarrada a uma Fonte), mas respeita a
// do importador. NotFound do Get = sem trava, o caso normal — não é erro
// (R2-N3). Não fecha a corrida inversa (importador começando no meio da
// migração); essa fica só no runbook.
func TravaEmAndamento(ctx context.Context, fs *firestore.Client) (bool, TravaAtiva, error) {
	atual, err := lerTravaAtual(ctx, fs)
	if err != nil {
		if status.Code(err) == codes.NotFound {
			return false, TravaAtiva{}, nil
		}
		return false, TravaAtiva{}, fmt.Errorf("importacao: lendo a trava do importador: %w", err)
	}
	return true, atual, nil
}

// execucaoData monta o documento inicial de importacoes/{autoId} — só os
// campos que este pacote já conhece no momento da aquisição da trava
// (Architect.md §D9 passo 4); o resto (fonteLida, estadoAntes, etc., §D12)
// é preenchido por Executar ao longo do pipeline (Passo 19).
func execucaoData(execucaoID string, fonte Fonte, destino string, iniciadoEm time.Time) map[string]interface{} {
	return map[string]interface{}{
		"status":     "em-andamento",
		"fonte":      string(fonte),
		"destino":    destino,
		"iniciadoEm": iniciadoEm,
	}
}

// AdquirirTrava tenta criar a trava (Architect.md §D8), criando também
// importacoes/{autoId} com status "em-andamento" na MESMA transação (§D9
// passo 4). tx.Create é o árbitro entre duas execuções concorrentes
// (mesmo idioma de AD-048): a segunda falha com AlreadyExists — mas essa
// checagem só é feita pelo SERVIDOR no commit, então o erro nunca surge
// dentro da closure, só no retorno de RunTransaction (mesmo padrão de
// servico_service.go:CriarServicoMensal). Quando isso acontece, uma
// leitura (fora da transação, best-effort) nomeia a dona atual em
// ErroTravaAtiva.
func AdquirirTrava(ctx context.Context, fs *firestore.Client, fonte Fonte, destino string) (execucaoID string, err error) {
	ref := fs.Collection(collectionImportacoes).NewDoc()
	execucaoID = ref.ID
	tRef := travaRef(fs)

	txErr := fs.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		agora := time.Now().UTC()
		if err := tx.Create(tRef, travaData(execucaoID, fonte, destino, agora, false)); err != nil {
			return err
		}
		return tx.Create(ref, execucaoData(execucaoID, fonte, destino, agora))
	})
	if txErr != nil {
		if status.Code(txErr) == codes.AlreadyExists {
			atual, lerErr := lerTravaAtual(ctx, fs)
			if lerErr != nil {
				return "", fmt.Errorf("importacao: já existe uma trava ativa, mas não consegui lê-la para nomear a dona: %w", lerErr)
			}
			return "", &ErroTravaAtiva{Trava: atual}
		}
		return "", fmt.Errorf("importacao: adquirindo a trava: %w", txErr)
	}
	return execucaoID, nil
}

// MarcarEscritaIniciada vira escritaIniciada: true na trava, CONFERINDO O
// DONO (execucaoId) — Architect.md §D9 passo 8, harden R1-B3: só a partir
// daqui a regra de "assumir exige mesma fonte" passa a valer, porque só a
// partir daqui alguma escrita de dado aconteceu.
func MarcarEscritaIniciada(ctx context.Context, fs *firestore.Client, execucaoID string) error {
	tRef := travaRef(fs)
	return fs.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		snap, err := tx.Get(tRef)
		if err != nil {
			if status.Code(err) == codes.NotFound {
				return fmt.Errorf("importacao: não há trava para marcar escrita iniciada (execucaoId esperado %s)", execucaoID)
			}
			return err
		}
		atual := travaDeSnap(snap)
		if atual.ExecucaoID != execucaoID {
			return fmt.Errorf("importacao: perdi a posse da trava (dona atual é %s, não %s) — outra execução deve ter assumido", atual.ExecucaoID, execucaoID)
		}
		return tx.Set(tRef, map[string]interface{}{"escritaIniciada": true}, firestore.MergeAll)
	})
}

// AssumirTrava toma a trava de uma execução anterior, por NOME — a
// operadora digita o execucaoId da execução interrompida (Architect.md
// §D8: "não é um --forçar", todas as barreiras rodam de novo depois).
//
// Regra de mesma fonte (harden R1-B3): só exigida se a escrita da anterior
// já tinha começado (EscritaIniciada == true) — nesse caso a anterior vira
// "interrompida". Se não tinha começado, qualquer fonte pode assumir (nada
// foi escrito, não há módulo parcial a proteger) e a anterior vira
// "falhou-antes-de-escrever".
//
// Cria um NOVO importacoes/{autoId} (status "em-andamento", assumiuDe: a
// anterior) e regrava a trava inteira com o novo dono (escritaIniciada:
// false) — tudo na MESMA transação que marca a anterior (§D9 passo 4).
func AssumirTrava(ctx context.Context, fs *firestore.Client, execucaoIDAnterior string, fonte Fonte, destino string) (novoExecucaoID string, err error) {
	tRef := travaRef(fs)
	ref := fs.Collection(collectionImportacoes).NewDoc()
	novoExecucaoID = ref.ID

	txErr := fs.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		snap, err := tx.Get(tRef)
		if err != nil {
			if status.Code(err) == codes.NotFound {
				return fmt.Errorf("importacao: não há trava ativa para assumir (esperava execucaoId %s)", execucaoIDAnterior)
			}
			return err
		}
		atual := travaDeSnap(snap)
		if atual.ExecucaoID != execucaoIDAnterior {
			return fmt.Errorf("importacao: a trava ativa é de outra execução (%s), não %s — confira o id com --assumir-trava", atual.ExecucaoID, execucaoIDAnterior)
		}

		statusAnterior := "falhou-antes-de-escrever"
		if atual.EscritaIniciada {
			if atual.Fonte != string(fonte) {
				return fmt.Errorf(
					"importacao: a execução %s já tinha começado a escrever %s — só pode ser assumida por outra execução da MESMA fonte, não %s",
					execucaoIDAnterior, atual.Fonte, fonte,
				)
			}
			statusAnterior = "interrompida"
		}

		agora := time.Now().UTC()
		anteriorRef := execucaoRef(fs, execucaoIDAnterior)
		if err := tx.Set(anteriorRef, map[string]interface{}{"status": statusAnterior, "terminadoEm": agora}, firestore.MergeAll); err != nil {
			return err
		}
		if err := tx.Set(tRef, travaData(novoExecucaoID, fonte, destino, agora, false)); err != nil {
			return err
		}
		dados := execucaoData(novoExecucaoID, fonte, destino, agora)
		dados["assumiuDe"] = execucaoIDAnterior
		return tx.Create(ref, dados)
	})
	if txErr != nil {
		return "", txErr
	}
	return novoExecucaoID, nil
}

// LiberarTrava apaga a trava CONFERINDO O DONO (execucaoId) — chamada
// quando a execução termina bem ou falha ANTES da primeira escrita de dado
// (Architect.md §D8: "nada foi tocado"). Idempotente: trava já ausente não
// é erro (pode ter sido apagada por uma liberação anterior que retry
// repete).
func LiberarTrava(ctx context.Context, fs *firestore.Client, execucaoID string) error {
	tRef := travaRef(fs)
	return fs.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		snap, err := tx.Get(tRef)
		if err != nil {
			if status.Code(err) == codes.NotFound {
				return nil
			}
			return err
		}
		atual := travaDeSnap(snap)
		if atual.ExecucaoID != execucaoID {
			return fmt.Errorf("importacao: recusando liberar a trava — dona atual é %s, não %s", atual.ExecucaoID, execucaoID)
		}
		return tx.Delete(tRef)
	})
}

// NovaVerificacaoDePosse monta o VerificarPosseNaTransacao real (reset.go,
// Architect.md §D3: "os testes sem trava passam um verificador injetado")
// — fecha sobre o execucaoId do dono e faz o tx.Get() da trava DENTRO da
// mesma transação já aberta pelo chamador, sem abrir uma segunda
// transação (a janela que o harden fechou).
func NovaVerificacaoDePosse(fs *firestore.Client, execucaoID string) VerificarPosseNaTransacao {
	tRef := travaRef(fs)
	return func(tx *firestore.Transaction) error {
		snap, err := tx.Get(tRef)
		if err != nil {
			if status.Code(err) == codes.NotFound {
				return fmt.Errorf("importacao: perdi a posse da trava — ela foi apagada (execucaoId esperado %s)", execucaoID)
			}
			return err
		}
		atual := travaDeSnap(snap)
		if atual.ExecucaoID != execucaoID {
			return fmt.Errorf("importacao: perdi a posse da trava (dona atual é %s, não %s) — outra execução deve ter assumido", atual.ExecucaoID, execucaoID)
		}
		return nil
	}
}

// NovaVerificacaoDePossePlana monta um verificador de posse SIMPLES (sem
// transação) — usado fora do reset (Architect.md §D8/§D9): a cada 100
// `CreatePessoa`/`PreencherContatoSeVazio` e a cada 100 escritas de módulo
// (dentro de `executorDeFonte.Escrever`, que recebe exatamente esta
// assinatura `func() error`). Um `Get` avulso da trava — sem a garantia
// atômica que o reset precisa (cada lote do reset comita em bloco; aqui
// cada escrita já comitou sozinha ANTES da checagem rodar, então a janela
// entre a escrita e a checagem é aceita — risco residual nomeado em
// §Riscos R4).
func NovaVerificacaoDePossePlana(ctx context.Context, fs *firestore.Client, execucaoID string) func() error {
	return func() error {
		atual, err := lerTravaAtual(ctx, fs)
		if err != nil {
			if status.Code(err) == codes.NotFound {
				return fmt.Errorf("importacao: perdi a posse da trava — ela foi apagada (execucaoId esperado %s)", execucaoID)
			}
			return err
		}
		if atual.ExecucaoID != execucaoID {
			return fmt.Errorf("importacao: perdi a posse da trava (dona atual é %s, não %s) — outra execução deve ter assumido", atual.ExecucaoID, execucaoID)
		}
		return nil
	}
}

// FinalizarExecucaoELiberarTrava marca importacoes/{execucaoID} com os
// campos finais (status, terminadoEm, contagens, ...) e apaga a trava —
// tudo numa transação que CONFERE O DONO (Architect.md §D8: "se a execução
// termina bem, a trava é apagada numa transação que confere execucaoId,
// junto com a marcação concluida"; §D9 passo 14). Evita a janela entre
// "marcar concluída" e "liberar a trava" em que outra operadora poderia
// assumir por engano uma trava que já não protege nada. Idempotente sobre
// trava já ausente (grava os campos finais do mesmo jeito, sem erro) — um
// retry depois de uma finalização parcial não deveria travar a operadora.
func FinalizarExecucaoELiberarTrava(ctx context.Context, fs *firestore.Client, execucaoID string, camposFinais map[string]interface{}) error {
	tRef := travaRef(fs)
	execRef := execucaoRef(fs, execucaoID)
	return fs.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		snap, err := tx.Get(tRef)
		if err != nil {
			if status.Code(err) == codes.NotFound {
				return tx.Set(execRef, camposFinais, firestore.MergeAll)
			}
			return err
		}
		atual := travaDeSnap(snap)
		if atual.ExecucaoID != execucaoID {
			return fmt.Errorf("importacao: recusando finalizar — dona atual da trava é %s, não %s", atual.ExecucaoID, execucaoID)
		}
		if err := tx.Set(execRef, camposFinais, firestore.MergeAll); err != nil {
			return err
		}
		return tx.Delete(tRef)
	})
}

// GravarProcedencia grava a procedência desta execução (Architect.md §D5:
// pessoa final de cada grupo, separada por estado de telefone) no registro
// de execução E aponta importacaoControle/ultimaCarga_<fonte> para ele —
// tudo numa transação que CONFERE O DONO da trava (§D9 passo 11b, harden
// R1-W1): uma queda DEPOIS deste passo não perde a procedência, porque a
// recarga seguinte já enxerga esta execução como a última carga da fonte.
func GravarProcedencia(ctx context.Context, fs *firestore.Client, execucaoID string, fonte Fonte, procedencia ProcedenciaCarga) error {
	tRef := travaRef(fs)
	execRef := execucaoRef(fs, execucaoID)
	ultimaCargaRef := fs.Collection(CollectionImportacaoControle).Doc(ultimaCargaDocID(fonte))

	return fs.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		snap, err := tx.Get(tRef)
		if err != nil {
			if status.Code(err) == codes.NotFound {
				return fmt.Errorf("importacao: perdi a posse da trava ao gravar a procedência — ela foi apagada (execucaoId esperado %s)", execucaoID)
			}
			return err
		}
		atual := travaDeSnap(snap)
		if atual.ExecucaoID != execucaoID {
			return fmt.Errorf("importacao: perdi a posse da trava ao gravar a procedência (dona atual é %s, não %s)", atual.ExecucaoID, execucaoID)
		}

		if err := tx.Set(execRef, map[string]interface{}{
			"procedencia": map[string]interface{}{
				"comTelefone": procedencia.ComTelefone,
				"semTelefone": procedencia.SemTelefone,
			},
		}, firestore.MergeAll); err != nil {
			return err
		}
		return tx.Set(ultimaCargaRef, map[string]interface{}{
			"execucaoId": execucaoID,
			"gravadaEm":  time.Now().UTC(),
		})
	})
}
