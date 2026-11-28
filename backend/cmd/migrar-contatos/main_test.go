package main

import (
	"bytes"
	"strings"
	"testing"
)

// Flags e combinações inválidas: todas devem morrer ANTES de qualquer conexão.

func TestParseFlags_Padrao_EhSimulacaoNoEmulador(t *testing.T) {
	o, err := parseFlags(nil, &bytes.Buffer{})
	if err != nil {
		t.Fatalf("parseFlags: %v", err)
	}
	if o.Aplicar || o.Nuvem || o.Producao || o.Backup != "" {
		t.Errorf("padrão devia ser simulação no emulador, veio %+v", o)
	}
	if o.destino() != "o emulador local" {
		t.Errorf("destino = %q", o.destino())
	}
}

func TestParseFlags_Validas(t *testing.T) {
	for nome, args := range map[string][]string{
		"aplicar no emulador":       {"--aplicar"},
		"simular nuvem":             {"--nuvem"},
		"aplicar nuvem":             {"--nuvem", "--aplicar"},
		"simular produção":          {"--producao"},
		"aplicar produção + backup": {"--producao", "--aplicar", "--backup", "gs://bk/export-1"},
	} {
		if _, err := parseFlags(args, &bytes.Buffer{}); err != nil {
			t.Errorf("%s: %v", nome, err)
		}
	}
}

func TestParseFlags_Invalidas(t *testing.T) {
	casos := map[string]struct {
		args []string
		msg  string
	}{
		"nuvem e producao juntas":        {[]string{"--nuvem", "--producao"}, "escolha um destino"},
		"aplicar em producao sem backup": {[]string{"--producao", "--aplicar"}, "--backup é obrigatória"},
		"backup sem aplicar":             {[]string{"--producao", "--backup", "gs://x"}, "--backup só vale"},
		"backup sem producao":            {[]string{"--aplicar", "--backup", "gs://x"}, "--backup só vale"},
		"backup na nuvem":                {[]string{"--nuvem", "--aplicar", "--backup", "gs://x"}, "--backup só vale"},
		"argumento solto":                {[]string{"--aplicar", "sim"}, "argumentos inesperados"},
		"flag desconhecida":              {[]string{"--force"}, ""},
	}
	for nome, c := range casos {
		_, err := parseFlags(c.args, &bytes.Buffer{})
		if err == nil {
			t.Errorf("%s: esperava erro", nome)
			continue
		}
		if c.msg != "" && !strings.Contains(err.Error(), c.msg) {
			t.Errorf("%s: erro %q sem %q", nome, err, c.msg)
		}
	}
}

// run devolve o código de BARREIRA (1) e não conecta em nada nas combinações inválidas.
func TestRun_FlagsInvalidas_SaidaBarreiraSemConectar(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"--nuvem", "--producao"}, strings.NewReader(""), &out, &errOut); code != saidaBarreira {
		t.Errorf("código = %d, esperava %d", code, saidaBarreira)
	}
	if out.Len() != 0 {
		t.Errorf("não devia imprimir nada em stdout antes de validar: %q", out.String())
	}
	if !strings.Contains(errOut.String(), "migrar-contatos:") {
		t.Errorf("stderr sem prefixo: %q", errOut.String())
	}
}

func TestRun_ProducaoSemCredencialOuComEmuladorSetado_Barreira(t *testing.T) {
	t.Setenv("FIRESTORE_EMULATOR_HOST", "localhost:8080")
	var out, errOut bytes.Buffer
	if code := run([]string{"--producao"}, strings.NewReader(""), &out, &errOut); code != saidaBarreira {
		t.Errorf("código = %d, esperava %d (Barreira 1)", code, saidaBarreira)
	}
	if !strings.Contains(errOut.String(), "AUSENTE") {
		t.Errorf("a mensagem devia explicar a Barreira 1: %q", errOut.String())
	}
}

func TestRun_NuvemComFraseErrada_Barreira(t *testing.T) {
	t.Setenv("FIRESTORE_EMULATOR_HOST", "")
	var out, errOut bytes.Buffer
	code := run([]string{"--nuvem"}, strings.NewReader("errado\n"), &out, &errOut)
	if code != saidaBarreira {
		t.Errorf("código = %d, esperava %d", code, saidaBarreira)
	}
}
