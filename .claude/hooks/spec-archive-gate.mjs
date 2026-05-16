import { execSync } from 'child_process';

let data = '';
process.stdin.setEncoding('utf8');
for await (const chunk of process.stdin) data += chunk;

const input = JSON.parse(data);
const { tool_name, tool_input } = input;

let isArchiving = false;

if (tool_name === 'Bash') {
  const command = tool_input?.command ?? '';
  // Known limitation: also triggers on `mv single-file.md specs/archive/single-file.md`.
  // Accepted — updating STATE.md before any write to specs/archive/ is always correct.
  isArchiving = /\b(mv|cp|mkdir)\b[^|;#]*specs\/archive\//.test(command);
} else if (tool_name === 'Write') {
  const filePath = tool_input?.file_path ?? '';
  isArchiving = filePath.includes('specs/archive/');
}

if (!isArchiving) process.exit(0);

try {
  const statusOut = execSync('git status --porcelain -- specs/STATE.md', {
    encoding: 'utf8',
    stdio: ['pipe', 'pipe', 'pipe'],
  });
  const logOut = execSync('git log --oneline --since="12 hours ago" -- specs/STATE.md', {
    encoding: 'utf8',
    stdio: ['pipe', 'pipe', 'pipe'],
  });

  if (statusOut.trim() || logOut.trim()) process.exit(0);
} catch (err) {
  process.stderr.write(`spec-archive-gate: falha ao verificar git — ${err.message}\n`);
  process.exit(0);
}

console.log(`⛔ spec-archive-gate: archivamento bloqueado.

Antes de arquivar uma spec, é obrigatório registrar as decisões em specs/STATE.md.

O que fazer:
1. Abra specs/STATE.md
2. Adicione uma entrada AD-NNN com: data, razão (referência ao Architect.md) e onde (arquivos impactados)
3. Se houve blockers, adicione B-NNN. Se houve lições, adicione L-NNN.
4. Salve o arquivo (sem commitar — basta ter mudança uncommitted)
5. Repita o comando de arquivamento.

Seções relevantes em STATE.md: AD (Architectural Decisions), B (Blockers), L (Lições).`);
process.exit(2);
