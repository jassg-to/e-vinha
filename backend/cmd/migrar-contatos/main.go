// Command migrar-contatos é a migração one-time do telefone-padrao-busca-final:
// regrava em E.164 o contato das Pessoas e o telefone de filiação dos Membros
// já gravados e preenche as chaves de busca (phoneKey/phoneKeyRev/usernameKey).
//
// Binário FINO de propósito (mesmo desenho de cmd/importar): flags, leitura de
// confirmação em stdin, exit codes e impressão. Nenhuma decisão de negócio mora
// aqui — o plano e a execução vivem em internal/migracaocontatos, testáveis sem
// este binário; as barreiras de destino vivem em internal/carga.
//
// SIMULAÇÃO é o padrão: sem --aplicar nada é gravado (nem o ator do audit).
//
// NÃO chama godotenv.Load(), diferente de cmd/server/main.go — de propósito:
// backend/.env distribui FIRESTORE_EMULATOR_HOST, e carregá-lo faria todo
// --producao rodado de dentro de backend/ morrer na Barreira 1 por um motivo que
// a operadora não veria (mesma razão de cmd/importar). O ambiente deste binário
// é exatamente o que a operadora digitou, inclusive EVINHA_CREDENCIAL_PRODUCAO.
//
// Rollback: o valor cru original NÃO é guardado em lugar nenhum (telefone é dado
// pessoal e o repositório é aberto); reverter é restaurar o export do Firestore
// declarado em --backup. Ver .claude/procedures/MIGRACAO_CONTATOS.md.
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"

	"cloud.google.com/go/firestore"

	"github.com/jassg-to/e-vinha/backend/internal/carga"
	"github.com/jassg-to/e-vinha/backend/internal/migracaocontatos"
)

// Códigos de saída: 0 sucesso · 1 uso/barreira (nada foi gravado) · 2 falha de
// execução (interrompida ou com falhas — é seguro rodar de novo: idempotente).
const (
	saidaOK       = 0
	saidaBarreira = 1
	saidaExecucao = 2
)

// opcoesCLI são as flags já parseadas.
type opcoesCLI struct {
	Nuvem    bool
	Producao bool
	Aplicar  bool
	Backup   string
}

// destino é um nome legível para as mensagens.
func (o opcoesCLI) destino() string {
	switch {
	case o.Producao:
		return "PRODUÇÃO"
	case o.Nuvem:
		return "test-evinha (nuvem)"
	default:
		return "o emulador local"
	}
}

// parseFlags lê e valida as flags. Combinações inválidas viram erro pt-BR ANTES
// de qualquer conexão.
func parseFlags(args []string, saida io.Writer) (opcoesCLI, error) {
	var o opcoesCLI
	fs := flag.NewFlagSet("migrar-contatos", flag.ContinueOnError)
	fs.SetOutput(saida)
	fs.BoolVar(&o.Nuvem, "nuvem", false, "conecta em test-evinha na nuvem, em vez do emulador")
	fs.BoolVar(&o.Producao, "producao", false, "conecta no banco de produção — ver o runbook antes de usar")
	fs.BoolVar(&o.Aplicar, "aplicar", false, "grava de verdade (sem esta flag é só SIMULAÇÃO: nada é gravado)")
	fs.StringVar(&o.Backup, "backup", "", "URI do export do Firestore feito antes — obrigatória com --producao --aplicar (registrada, NÃO verificada)")
	if err := fs.Parse(args); err != nil {
		return o, err
	}
	if fs.NArg() > 0 {
		return o, fmt.Errorf("argumentos inesperados: %s", strings.Join(fs.Args(), " "))
	}
	if o.Nuvem && o.Producao {
		return o, errors.New("--nuvem e --producao juntas não fazem sentido — escolha um destino")
	}
	if o.Backup != "" && !(o.Producao && o.Aplicar) {
		return o, errors.New("--backup só vale com --producao --aplicar")
	}
	if o.Producao && o.Aplicar && o.Backup == "" {
		return o, errors.New("--backup é obrigatória com --producao --aplicar: faça `gcloud firestore export` (com --project explícito) e passe a URI")
	}
	return o, nil
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	o, err := parseFlags(args, stderr)
	if err != nil {
		if !errors.Is(err, flag.ErrHelp) {
			fmt.Fprintln(stderr, "migrar-contatos:", err)
		}
		return saidaBarreira
	}

	// Ctrl-C interrompe com elegância: o contexto cancelado faz Executar parar
	// entre documentos; rodar de novo retoma (idempotente).
	ctx, parar := signal.NotifyContext(context.Background(), os.Interrupt)
	defer parar()

	leitor := bufio.NewReader(stdin)
	lerLinha := func() string {
		linha, _ := leitor.ReadString('\n')
		return strings.TrimRight(linha, "\r\n")
	}

	client, err := abrirDestino(ctx, o, lerLinha, stdout)
	if err != nil {
		fmt.Fprintln(stderr, "migrar-contatos:", err)
		return saidaBarreira
	}
	defer client.Close()

	modo := "SIMULAÇÃO (nada será gravado)"
	if o.Aplicar {
		modo = "APLICAÇÃO (vai gravar)"
	}
	fmt.Fprintf(stdout, "Destino: %s · modo: %s\n", o.destino(), modo)

	rel, err := migracaocontatos.Executar(ctx, client, migracaocontatos.Opcoes{Aplicar: o.Aplicar})
	fmt.Fprint(stdout, rel.Texto(o.Aplicar))
	switch {
	case err == nil:
		if !o.Aplicar {
			fmt.Fprintln(stdout, "\nSimulação concluída. Confira os números acima e rode com --aplicar para gravar.")
		}
		return saidaOK
	case errors.Is(err, migracaocontatos.ErroImportadorEmAndamento):
		fmt.Fprintln(stderr, "migrar-contatos:", err)
		return saidaBarreira
	default:
		fmt.Fprintln(stderr, "migrar-contatos:", err)
		return saidaExecucao
	}
}

// abrirDestino conecta no destino pedido, passando pelas barreiras de cada um
// (emulador: carga.Abrir; --nuvem: frase de confirmação; --producao:
// carga.AbrirProducaoParaMigracao).
func abrirDestino(ctx context.Context, o opcoesCLI, lerLinha func() string, stdout io.Writer) (*firestore.Client, error) {
	switch {
	case o.Producao:
		desafio := ""
		if o.Aplicar {
			fmt.Fprintln(stdout, "Você está prestes a GRAVAR no banco de PRODUÇÃO da associação.")
			fmt.Fprintf(stdout, "Backup declarado: %s\n", o.Backup)
			fmt.Fprintf(stdout, "Digite a frase exata para confirmar: %s\n> ", carga.FraseDesafioMigracao)
			desafio = lerLinha()
		}
		return carga.AbrirProducaoParaMigracao(ctx, carga.OpcoesProducaoMigracao{
			Aplicar: o.Aplicar, Backup: o.Backup, Desafio: desafio,
		})
	case o.Nuvem:
		fmt.Fprintln(stdout, "Você está prestes a conectar em test-evinha, na nuvem.")
		fmt.Fprintf(stdout, "Digite a frase exata para confirmar: %s\n> ", carga.FraseConfirmacao)
		confirmacao := lerLinha()
		client, _, err := carga.Abrir(ctx, carga.Opcoes{Nuvem: true, Confirmacao: confirmacao})
		return client, err
	default:
		client, _, err := carga.Abrir(ctx, carga.Opcoes{})
		return client, err
	}
}
