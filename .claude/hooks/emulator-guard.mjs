let data = '';
process.stdin.setEncoding('utf8');
for await (const chunk of process.stdin) data += chunk;

const input = JSON.parse(data);
const { tool_name, tool_input } = input;

if (tool_name !== 'Bash') process.exit(0);

const command = tool_input?.command ?? '';

// Anchor to command segment boundary to avoid false positives inside echo strings.
// Matches: go run at start, after &&, ||, ; — optionally preceded by env var assignments.
// cmd/importar entra aqui junto com cmd/server (specs/archive/2026-09-05-importacao-dados-reais-2026,
// Architect.md §D3): o mesmo risco de escrita silenciosa em produção vale para os dois.
if (!/(?:^|&&|\|\||;)\s*(?:[A-Z_]+=\S+\s+)*go\s+run\s+.*\bcmd\/(?:server|importar)\b/.test(command)) process.exit(0);

// --nuvem e --producao são os dois caminhos que EXIGEM a var ausente, por
// construção (carga.Abrir/AbrirProducao recusam se ela estiver setada) — o
// hook deixaria passar um comando que a própria ferramenta vai recusar de
// qualquer jeito, então a exceção aqui não abre brecha nenhuma.
const temFlagDeDestinoQueExigeVarAusente = /--nuvem\b|--producao\b/.test(command);
if (temFlagDeDestinoQueExigeVarAusente) process.exit(0);

const hasInline = command.includes('FIRESTORE_EMULATOR_HOST=');
const hasEnv = Boolean(process.env.FIRESTORE_EMULATOR_HOST);

if (hasInline || hasEnv) process.exit(0);

console.log(`⛔ emulator-guard: comando bloqueado.

Risco: sem FIRESTORE_EMULATOR_HOST, o Firebase Admin SDK conecta silenciosamente no Firestore de PRODUÇÃO.
Não haverá log, não haverá erro — os writes saem para o projeto remoto.

Opção 1 (recomendado): use o justfile, que injeta as vars automaticamente:
  just api

Opção 2: setar manualmente antes de rodar o backend:
  PowerShell:
    $env:FIRESTORE_EMULATOR_HOST = "localhost:8080"
    $env:FIREBASE_AUTH_EMULATOR_HOST = "localhost:9099"
  bash/zsh:
    export FIRESTORE_EMULATOR_HOST=localhost:8080
    export FIREBASE_AUTH_EMULATOR_HOST=localhost:9099

Referência: .claude/procedures/LOCAL_DEV.md`);
process.exit(2);
