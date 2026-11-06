// Testes do guarda scripts/check-dockerfile-go.mjs (node:test, sem dependência).
// Spec: specs/archive/2026-08-26-mise-cicd/Architect.md §D6. Rodar: node --test scripts/check-dockerfile-go.test.mjs

import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';

import {
  compararMajorMinor,
  lerGoDoDockerfile,
  lerGoDoMise,
  verificar,
} from './check-dockerfile-go.mjs';

const SCRIPT = join(dirname(fileURLToPath(import.meta.url)), 'check-dockerfile-go.mjs');

const mise = (go = '"1.26.6"') => `[tools]\ngo = ${go}\nnode = "24.13.1"\n`;
const docker = (from = 'FROM golang:1.26-alpine AS builder') =>
  `${from}\nWORKDIR /app\n\nFROM gcr.io/distroless/static:nonroot\n`;

// --- comparação ---

test('MAJOR.MINOR igual com patch diferente -> ok', () => {
  assert.equal(verificar(mise('"1.26.6"'), docker('FROM golang:1.26.2-alpine')).ok, true);
  assert.equal(compararMajorMinor('1.26.6', '1.26'), true);
});

test('Dockerfile sem patch -> ok', () => {
  assert.equal(verificar(mise(), docker('FROM golang:1.26-alpine')).ok, true);
});

test('mise 1.27 x Docker 1.26 -> falha', () => {
  assert.equal(verificar(mise('"1.27.0"'), docker()).ok, false);
});

test('Docker 1.27 x mise 1.26 -> falha (simetria)', () => {
  assert.equal(verificar(mise(), docker('FROM golang:1.27-alpine')).ok, false);
  assert.equal(compararMajorMinor('1.27', '1.26.6'), false);
});

test('mensagem de divergência contém os dois valores e o que ajustar', () => {
  const r = verificar(mise('"1.26.6"'), docker('FROM golang:1.27-alpine'));
  assert.equal(r.ok, false);
  assert.match(r.mensagem, /1\.26\.6/);
  assert.match(r.mensagem, /golang:1\.27-alpine/);
  assert.match(r.mensagem, /backend\/Dockerfile/);
  assert.match(r.mensagem, /mise\.toml/);
});

// --- leitura do mise.toml ---

test('chave go ausente -> falha', () => {
  assert.throws(() => lerGoDoMise('[tools]\nnode = "24.13.1"\n'), /não consegui ler/);
  assert.equal(verificar('[tools]\nnode = "24"\n', docker()).ok, false);
});

test('go = "latest" -> falha', () => {
  assert.throws(() => lerGoDoMise(mise('"latest"')), /não consegui ler/);
  assert.equal(verificar(mise('"latest"'), docker()).ok, false);
});

test('chave "go:golang.org/x/vuln/..." sozinha não satisfaz go -> falha', () => {
  const t = '[tools]\n"go:golang.org/x/vuln/cmd/govulncheck" = "1.7.0"\n';
  assert.throws(() => lerGoDoMise(t), /não consegui ler/);
});

test('go fora de [tools] não conta', () => {
  const t = '[env]\ngo = "1.26.6"\n\n[tools]\nnode = "24"\n';
  assert.throws(() => lerGoDoMise(t), /não consegui ler/);
});

test('go com aspas na chave é lido', () => {
  assert.equal(lerGoDoMise('[tools]\n"go" = "1.26.6"\n'), '1.26.6');
});

// --- leitura do Dockerfile ---

test('FROM golang:${GO_VERSION}-alpine -> falha', () => {
  assert.throws(() => lerGoDoDockerfile('FROM golang:${GO_VERSION}-alpine\n'), /formato do FROM/);
});

test('golang:1.26-bookworm -> falha', () => {
  assert.throws(() => lerGoDoDockerfile('FROM golang:1.26-bookworm\n'), /formato do FROM/);
});

test('golang@sha256 sem tag -> falha', () => {
  assert.throws(
    () => lerGoDoDockerfile(`FROM golang@sha256:${'a'.repeat(64)}\n`),
    /formato do FROM/,
  );
});

test('zero FROM golang -> falha', () => {
  assert.throws(() => lerGoDoDockerfile('FROM alpine:3.20\n'), /nenhum FROM golang/);
});

test('--platform=... golang:1.26-alpine AS b -> ok', () => {
  const r = lerGoDoDockerfile('FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS b\n');
  assert.equal(r[0].versao, '1.26');
});

test('dois FROM golang divergentes entre si -> falha', () => {
  const d = 'FROM golang:1.26-alpine AS a\nFROM golang:1.27-alpine AS b\n';
  assert.equal(verificar(mise(), d).ok, false);
});

test('golang:1.26-alpine3.20 -> falha (âncora)', () => {
  assert.throws(() => lerGoDoDockerfile('FROM golang:1.26-alpine3.20\n'), /formato do FROM/);
  assert.throws(() => lerGoDoDockerfile('FROM golang:1.26-alpinefoo\n'), /formato do FROM/);
});

test('golang:1.26-alpine@sha256:<hex> -> ok', () => {
  const r = lerGoDoDockerfile(`FROM golang:1.26-alpine@sha256:${'ab'.repeat(32)} AS b\n`);
  assert.equal(r[0].versao, '1.26');
});

test('segundo estágio `from golang:1.27-alpine` em minúsculas, primeiro 1.26 -> falha (caixa)', () => {
  const d = 'FROM golang:1.26-alpine AS a\nfrom golang:1.27-alpine\n';
  assert.equal(verificar(mise(), d).ok, false);
});

// --- CLI ---

function rodarCli(raiz) {
  return spawnSync(process.execPath, [SCRIPT, '--raiz', raiz], { encoding: 'utf8' });
}

function raizTemp(miseTxt, dockerTxt) {
  const dir = mkdtempSync(join(tmpdir(), 'check-go-'));
  mkdirSync(join(dir, 'backend'));
  writeFileSync(join(dir, 'mise.toml'), miseTxt);
  writeFileSync(join(dir, 'backend', 'Dockerfile'), dockerTxt);
  return dir;
}

// --- E1 (eval): 2º estágio golang 1.27 em sintaxe válida que o guarda precisa falhar fechado ---

const PRIMEIRO = 'FROM golang:1.26-alpine AS a\n';

test('E1a: continuação de linha `FROM \\\n golang:1.27-alpine AS b` -> falha', () => {
  const d = PRIMEIRO + 'FROM \\\n  golang:1.27-alpine AS b\n';
  assert.equal(verificar(mise(), d).ok, false);
});

test('E1b: prefixo de registry docker.io/library/golang:1.27-alpine -> falha', () => {
  const d = PRIMEIRO + 'FROM docker.io/library/golang:1.27-alpine AS b\n';
  assert.equal(verificar(mise(), d).ok, false);
  assert.throws(() => lerGoDoDockerfile(d), /formato do FROM/);
});

test('E1c: duas flags `--platform=x --foo=y golang:1.27-alpine` -> falha', () => {
  const d = PRIMEIRO + 'FROM --platform=x --foo=y golang:1.27-alpine AS b\n';
  assert.equal(verificar(mise(), d).ok, false);
});

// --- E3 (eval): mesma classe do E1 em outros formatos válidos; o guarda tem de falhar fechado ---

test('E3a: ARG BASE=golang:1.27-alpine + FROM ${BASE} / FROM $BASE -> falha', () => {
  for (const ref of ['${BASE}', '$BASE']) {
    const d = `ARG BASE=golang:1.27-alpine\n${PRIMEIRO}FROM ${ref} AS b\n`;
    assert.equal(verificar(mise(), d).ok, false, ref);
  }
});

test('E3b: comentário dentro da continuação do FROM -> falha', () => {
  const d = PRIMEIRO + 'FROM \\\n# c\n  golang:1.27-alpine AS b\n';
  assert.equal(verificar(mise(), d).ok, false);
});

test('E3c: linha em branco dentro da continuação do FROM -> falha', () => {
  const d = PRIMEIRO + 'FROM \\\n\n  golang:1.27-alpine AS b\n';
  assert.equal(verificar(mise(), d).ok, false);
});

test('E3d: diretiva `# escape=\\`` com continuação por crase -> falha', () => {
  const d = '# escape=`\n' + PRIMEIRO + 'FROM `\n  golang:1.27-alpine AS b\n';
  assert.equal(verificar(mise(), d).ok, false);
});

test('CLI com --raiz: arquivos concordantes -> exit 0', () => {
  const dir = raizTemp(mise(), docker());
  try {
    const r = rodarCli(dir);
    assert.equal(r.status, 0);
    assert.match(r.stdout, /^ok: /);
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
});

test('CLI com --raiz: divergência -> exit 1 com os dois valores', () => {
  const dir = raizTemp(mise(), docker('FROM golang:1.27-alpine'));
  try {
    const r = rodarCli(dir);
    assert.equal(r.status, 1);
    assert.match(r.stderr, /1\.26\.6/);
    assert.match(r.stderr, /golang:1\.27-alpine/);
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
});

test('CLI com --raiz: arquivos ausentes -> exit 1', () => {
  const dir = mkdtempSync(join(tmpdir(), 'check-go-'));
  try {
    assert.equal(rodarCli(dir).status, 1);
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
});

test('repo real (raiz default) -> exit 0', () => {
  const r = spawnSync(process.execPath, [SCRIPT], { encoding: 'utf8' });
  assert.equal(r.status, 0, r.stderr);
});

test('E5: diretiva desconhecida antes de `# escape=\\`` -> falha', () => {
  const df = [
    '# foo=bar',
    '# escape=`',
    'FROM golang:1.26-alpine AS a',
    'FROM \\',
    '  golang:1.27-alpine AS b',
  ].join('\n');
  assert.throws(() => lerGoDoDockerfile(df));
});

test('E5b: diretivas conhecidas (syntax) antes de escape continuam aceitas', () => {
  const df = '# syntax=docker/dockerfile:1\n# escape=`\nFROM golang:1.26-alpine AS a\n';
  assert.equal(lerGoDoDockerfile(df)[0].versao, '1.26');
});

for (const [nome, ch] of [
  ['NBSP', '\u00a0'],
  ['VT', '\v'],
  ['FF', '\f'],
]) {
  test(`E6: barra + ${nome} no fim da linha -> falha`, () => {
    const df = `FROM golang:1.26-alpine AS a\nRUN echo hi \\${ch}\nFROM golang:1.27-alpine AS b\n`;
    assert.throws(() => lerGoDoDockerfile(df));
  });
}

test('E6b: barra + espaço/tab no fim continua emendando', () => {
  const df = 'FROM \\ \t\n  golang:1.26-alpine AS a\n';
  assert.equal(lerGoDoDockerfile(df)[0].versao, '1.26');
});
