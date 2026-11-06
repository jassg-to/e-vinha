#!/usr/bin/env node
// check-dockerfile-go.mjs — guarda de drift MAJOR.MINOR entre mise.toml e backend/Dockerfile.
// Spec: specs/archive/2026-08-26-mise-cicd/Architect.md §D5
//
// O CI lê as versões de Go/Node/Java/firebase-tools do mise.toml (composite
// .github/actions/mise-toolchain). O FROM do backend/Dockerfile é o único sítio que
// o mise não alcança: ele flutua no patch (golang:1.26-alpine) de propósito, mas o
// MAJOR.MINOR tem de acompanhar o mise.toml, senão o binário de prod compila com um
// Go diferente do que o CI testou. Este script falha quando divergem.
//
// Fail-closed: qualquer coisa que o script não consiga ler (go ausente, "latest",
// FROM com ${ARG}, variante diferente de -alpine, digest sem tag) é FALHA, nunca ok.
//
// Uso:  node scripts/check-dockerfile-go.mjs [--raiz <dir>]
// Exit: 0 ok · 1 divergência ou leitura impossível.

import { readFileSync } from 'node:fs';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

const DICA_FORMATO =
  'formato do FROM não reconhecido; ajuste o Dockerfile ou estenda o guarda em scripts/check-dockerfile-go.mjs';

/**
 * Lê a versão de Go (chave exata `go`) da seção [tools] do mise.toml.
 * @param {string} texto conteúdo do mise.toml
 * @returns {string} versão, ex.: "1.26.6" ou "1.26"
 */
export function lerGoDoMise(texto) {
  let emTools = false;
  for (const linha of texto.split(/\r?\n/)) {
    const l = linha.trim();
    if (l.startsWith('[')) {
      emTools = l.replace(/\s+/g, '') === '[tools]';
      continue;
    }
    if (!emTools) continue;
    const m = l.match(/^(?:"go"|'go'|go)\s*=\s*(?:"([^"]*)"|'([^']*)')\s*(?:#.*)?$/);
    if (!m) continue;
    const valor = (m[1] ?? m[2]).trim();
    if (/^\d+\.\d+(\.\d+)?$/.test(valor)) return valor;
    throw new Error(
      `não consegui ler a versão de Go do mise.toml (valor "${valor}"; esperado MAJOR.MINOR[.PATCH])`,
    );
  }
  throw new Error('não consegui ler a versão de Go do mise.toml (chave `go` ausente em [tools])');
}

/**
 * Junta o Dockerfile em instruções lógicas, como o Docker faz: respeita a diretiva
 * `# escape=` (só `\` e crase; outro valor falha), descarta comentários e linhas vazias,
 * inclusive dentro de continuação, e une as linhas terminadas no caractere de escape.
 * @param {string} texto
 * @returns {string[]}
 */
function instrucoes(texto) {
  const linhas = texto.split(/\r?\n/);
  let escape = '\\';
  // Diretivas só valem no topo, antes de qualquer instrução/comentário comum.
  for (const linha of linhas) {
    const d = /^\s*#\s*([a-z]+)\s*=\s*(.*?)\s*$/i.exec(linha);
    if (!d) break;
    const nome = d[1].toLowerCase();
    // Diretiva desconhecida: o BuildKit a trata como comentário e para de ler diretivas,
    // mantendo o escape anterior. Em vez de imitar isso, falha fechado (E5).
    if (!['syntax', 'escape', 'check'].includes(nome)) {
      throw new Error(`diretiva desconhecida "${d[1]}" no topo; ${DICA_FORMATO}`);
    }
    if (nome !== 'escape') continue;
    if (d[2] !== '\\' && d[2] !== '`') {
      throw new Error(`diretiva escape=${d[2]} não suportada; ${DICA_FORMATO}`);
    }
    escape = d[2];
  }
  const saida = [];
  let atual = null;
  for (const linha of linhas) {
    const l = linha.trim();
    if (l === '' || l.startsWith('#')) continue;
    // O BuildKit só emenda quando só espaço/tab segue o escape; NBSP/VT/FF etc. falham (E6).
    const fim = linha.replace(/[ \t]+$/, '').trimStart();
    const continua = fim.endsWith(escape);
    if (!continua && l.endsWith(escape)) {
      throw new Error(`escape seguido de espaço não ASCII no fim da linha; ${DICA_FORMATO}`);
    }
    const parte = continua ? fim.slice(0, -1).trim() : l;
    atual = atual === null ? parte : `${atual} ${parte}`;
    if (!continua) {
      saida.push(atual);
      atual = null;
    }
  }
  if (atual !== null) saida.push(atual);
  return saida;
}

/**
 * Lê todos os `FROM golang...` do Dockerfile. Fail-closed: todo FROM tem de casar a
 * gramática `FROM [--flag…] IMAGEM [AS nome]`, e a IMAGEM tem de ser provadamente não-golang
 * ou exatamente `golang:MAJOR.MINOR[.PATCH]-alpine[@sha256:…]`. Imagem com `$` (ARG/variável),
 * golang em qualquer outra forma, ou FROM malformado, falham. Também falha se zero golang.
 * @param {string} texto conteúdo do Dockerfile
 * @returns {{ versao: string, imagem: string }[]} versao = "MAJOR.MINOR[.PATCH]"
 */
export function lerGoDoDockerfile(texto) {
  const achados = [];
  for (const instrucao of instrucoes(texto)) {
    const toks = instrucao.split(/\s+/);
    if (!/^from$/i.test(toks[0])) continue;
    // Pula QUALQUER número de flags iniciais (--platform=…, --foo=…); a imagem é o 1º resto.
    let i = 1;
    while (i < toks.length && toks[i].startsWith('--')) i++;
    const resto = toks.slice(i);
    const forma = resto.length === 1 || (resto.length === 3 && /^as$/i.test(resto[1]));
    if (!forma) throw new Error(`${DICA_FORMATO} (${instrucao})`);
    const imagem = resto[0];
    const m = /^golang:(\d+\.\d+(?:\.\d+)?)-alpine(?:@sha256:[0-9a-f]+)?$/.exec(imagem);
    if (m) {
      achados.push({ versao: m[1], imagem });
      continue;
    }
    // Não casou o formato estrito: só é aceita se provadamente não for golang.
    if (imagem.includes('$') || /golang/i.test(imagem)) {
      throw new Error(`${DICA_FORMATO} (FROM ${resto.join(' ')})`);
    }
  }
  if (achados.length === 0) {
    throw new Error(`nenhum FROM golang encontrado no Dockerfile; ${DICA_FORMATO}`);
  }
  return achados;
}

/**
 * Compara só MAJOR.MINOR (patch ignorado, simétrico).
 * @param {string} a
 * @param {string} b
 */
export function compararMajorMinor(a, b) {
  return majorMinor(a) === majorMinor(b);
}

function majorMinor(v) {
  const [maj, min] = v.split('.');
  return `${maj}.${min}`;
}

/**
 * Núcleo testável: devolve { ok, mensagem } sem tocar em process.exit.
 * @param {string} miseTexto
 * @param {string} dockerTexto
 */
export function verificar(miseTexto, dockerTexto) {
  let goMise;
  let froms;
  try {
    goMise = lerGoDoMise(miseTexto);
    froms = lerGoDoDockerfile(dockerTexto);
  } catch (e) {
    return { ok: false, mensagem: `erro: ${e.message}` };
  }
  const divergentes = froms.filter((f) => !compararMajorMinor(goMise, f.versao));
  if (divergentes.length > 0) {
    const docker = froms.map((f) => f.imagem).join(', ');
    return {
      ok: false,
      mensagem:
        `erro: Go diverge — mise.toml go ${goMise} (${majorMinor(goMise)}) × ` +
        `backend/Dockerfile ${docker}.\n` +
        'Bumpe backend/Dockerfile (FROM) ou mise.toml para o mesmo MAJOR.MINOR — ' +
        'o guarda não presume qual dos dois está certo.',
    };
  }
  const f = froms[0];
  return {
    ok: true,
    mensagem: `ok: mise.toml go ${goMise} ~ Dockerfile ${f.imagem} (${majorMinor(goMise)})`,
  };
}

function main() {
  const args = process.argv.slice(2);
  const i = args.indexOf('--raiz');
  const raiz =
    i !== -1 && args[i + 1]
      ? resolve(args[i + 1])
      : resolve(dirname(fileURLToPath(import.meta.url)), '..');
  let mise;
  let docker;
  try {
    mise = readFileSync(join(raiz, 'mise.toml'), 'utf8');
    docker = readFileSync(join(raiz, 'backend', 'Dockerfile'), 'utf8');
  } catch (e) {
    console.error(`erro: não consegui ler os arquivos em ${raiz}: ${e.message}`);
    process.exit(1);
  }
  const r = verificar(mise, docker);
  (r.ok ? console.log : console.error)(r.mensagem);
  process.exit(r.ok ? 0 : 1);
}

if (process.argv[1] && import.meta.url === pathToFileURL(resolve(process.argv[1])).href) {
  main();
}
