#!/usr/bin/env node
// Pre-push do archive gate. Lê do stdin as linhas que o git entrega ao hook pre-push
// (`<ref local> <sha local> <ref remoto> <sha remoto>`, via `use_stdin` no lefthook.yaml)
// e roda spec-archive-gate-range.mjs com --base/--head uma vez por ref empurrada.
//
// Não recebe {push_files} de propósito: no Windows o lefthook divide uma lista longa em
// várias execuções (limite de linha de comando), e o gate precisa ver o range inteiro
// para checar "archive + STATE.md juntos" — um pedaço sem o STATE.md reprovava em falso.
// O fallback do {push_files} para branch nova (`git diff HEAD main`, contra o main LOCAL,
// possivelmente velho) também inflava o range. Verificação Windows de 2026-10-09.
import { execFileSync, spawnSync } from 'child_process';
import { readFileSync } from 'fs';
import { fileURLToPath } from 'url';
import { dirname, join } from 'path';

const here = dirname(fileURLToPath(import.meta.url));
const gate = join(here, 'spec-archive-gate-range.mjs');
const ZERO = /^0+$/;
// Árvore vazia do git: base para quando o range começa num commit raiz.
const EMPTY_TREE = '4b825dc642cb6eb9a060e54bf8d69288fbee4904';

const git = (...args) =>
  execFileSync('git', args, { encoding: 'utf8', stdio: ['ignore', 'pipe', 'pipe'] }).trim();

const exists = (sha) => {
  try {
    git('cat-file', '-e', `${sha}^{commit}`);
    return true;
  } catch {
    return false;
  }
};

// Base para um sha local cujo par remoto não existe (branch nova) ou não está neste
// clone: o pai do commit mais antigo que nenhum remoto conhece. null = nada novo.
const baseForNew = (head) => {
  const novos = git('rev-list', '--topo-order', '--reverse', head, '--not', '--remotes');
  if (!novos) return null;
  const oldest = novos.split('\n')[0];
  return exists(`${oldest}^`) ? `${oldest}^` : EMPTY_TREE;
};

let stdin = '';
try {
  stdin = readFileSync(0, 'utf8');
} catch {
  // sem stdin (ex.: `lefthook run pre-push` manual) → nada a checar
}

let status = 0;
for (const line of stdin.split('\n')) {
  const [, localSha, , remoteSha] = line.trim().split(/\s+/);
  if (!localSha || ZERO.test(localSha)) continue; // linha vazia ou delete de ref

  const base = remoteSha && !ZERO.test(remoteSha) && exists(remoteSha) ? remoteSha : baseForNew(localSha);
  if (!base) continue;

  const result = spawnSync(process.execPath, [gate, '--base', base, '--head', localSha], {
    stdio: 'inherit',
  });
  if ((result.status ?? 1) !== 0) status = 1;
}

process.exit(status);
