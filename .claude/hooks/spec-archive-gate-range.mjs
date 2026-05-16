#!/usr/bin/env node
import { execSync } from 'child_process';

const args = process.argv.slice(2);

let files = [];

if (args.includes('--base') || args.includes('--head')) {
  const baseIdx = args.indexOf('--base');
  const headIdx = args.indexOf('--head');
  const base = baseIdx >= 0 ? args[baseIdx + 1] : null;
  const head = headIdx >= 0 ? args[headIdx + 1] : null;

  if (!base || !head) {
    process.stderr.write(
      'spec-archive-gate-range: --base e --head são obrigatórios juntos. Gate skipped.\n',
    );
    process.exit(0);
  }

  try {
    const out = execSync(`git diff --name-only ${base} ${head}`, {
      encoding: 'utf8',
      stdio: ['pipe', 'pipe', 'pipe'],
    });
    files = out.split('\n').map((s) => s.trim()).filter(Boolean);
  } catch (err) {
    process.stderr.write(
      `spec-archive-gate-range: base ou head não determinável (${err.message.split('\n')[0]}) — gate skipped.\n`,
    );
    process.exit(0);
  }
} else {
  files = args.map((s) => s.trim()).filter(Boolean);
}

if (files.length === 0) process.exit(0);

const archiveRegex = /^specs\/archive\//;
const hasArchiveChange = files.some((f) => archiveRegex.test(f));
const stateUpdated = files.includes('specs/STATE.md');

if (hasArchiveChange && !stateUpdated) {
  process.stderr.write(`⛔ spec-archive-gate-range: archivamento bloqueado.

Detectado arquivo(s) sendo adicionado/movido para specs/archive/ sem atualização em specs/STATE.md no mesmo range.

O que fazer:
1. Abra specs/STATE.md
2. Adicione uma entrada AD-NNN com: data, razão (referência ao Architect.md) e onde (arquivos impactados)
3. Se houve blockers, adicione B-NNN. Se houve lições, adicione L-NNN.
4. Commitar a atualização junto (ou em commit separado dentro do mesmo push)
5. Repetir o push.

Bypass de emergência (não recomendado): git push --no-verify — CI ainda enforça.

Seções relevantes em STATE.md: AD (Architectural Decisions), B (Blockers), L (Lições).
`);
  process.exit(1);
}

process.exit(0);
