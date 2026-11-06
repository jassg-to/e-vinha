#!/usr/bin/env node
// e2e-ci.mjs — sobe api + dev server, espera a stack ficar pronta, roda a suíte Playwright
// e derruba tudo. É a metade da stack que `firebase emulators:exec` NÃO sobe.
//
// Port Node de scripts/e2e-ci.sh: roda igual em Linux, macOS e Windows nativo (PowerShell 7,
// sem bash/WSL). Sem dependências além do Node.
//
// Uso (a forma canônica — `just e2e-ci` faz exatamente isto):
//
//     firebase emulators:exec --project test-evinha 'node scripts/e2e-ci.mjs'
//
// O `emulators:exec` fornece firestore:8080 + auth:9099, roda este script e derruba os
// emuladores no fim propagando o exit code — mesma forma do gate de integração do Go
// (deploy.yaml / preview.yaml). Aqui dentro sobem só os outros dois processos:
//
//     api (Go)     5172   ← backend/bin/e2e-server[.exe], compilado abaixo
//     dev (Vite)   5173   ← baseURL do playwright.config.ts
//
// Diferente de `just e2e`, que assume `just all` já rodando noutro terminal. Este script é
// self-contained de propósito: em CI não há "outro terminal", e localmente é o que reproduz
// o job de CI de ponta a ponta (o mesmo papel que `just test-emu` faz para o backend).
//
// Argumentos extras vão direto para o `playwright test` do PRIMEIRO passe:
//     node scripts/e2e-ci.mjs e2e/smoke.test.ts --headed
//
// Segundo passe (AD-074): depois da suíte, o Vite é reiniciado com VITE_AMBIENTE=prod e só
// e2e/ambiente.test.ts roda de novo (E2E_AMBIENTE_ESPERADO=prod). Prova que prod não mostra
// marcador. Usa test-results-prod/ e playwright-report-prod/ para não apagar o trace e o
// relatório do primeiro passe. Roda mesmo se o primeiro falhar; o exit é 1 se qualquer um falhar.

import { spawn, spawnSync } from 'node:child_process';
import { closeSync, mkdirSync, openSync, readFileSync } from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const IS_WIN = process.platform === 'win32';
const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const BACKEND = path.join(ROOT, 'backend');
const FRONTEND = path.join(ROOT, 'frontend');
process.chdir(ROOT);

// $RUNNER_TEMP em CI; ./tmp local (gitignorado pela entrada `/tmp/` do .gitignore).
const LOG_DIR = process.env.RUNNER_TEMP || path.join(ROOT, 'tmp');
mkdirSync(LOG_DIR, { recursive: true });
const API_LOG = path.join(LOG_DIR, 'e2e-api.log');
const DEV_LOG = path.join(LOG_DIR, 'e2e-dev.log');
const DEV_PROD_LOG = path.join(LOG_DIR, 'e2e-dev-prod.log');

// ---------------------------------------------------------------------------
// Env dos dois processos.
//
// As duas vars de emulador são setadas AQUI e não deixadas por conta do
// `emulators:exec`: sem elas o Admin SDK conecta no projeto real de
// FIREBASE_PROJECT_ID sem log, sem erro e sem sintoma (CLAUDE.md, invariantes que
// sangraram / AD-011). É o failure mode que mais custa neste repo — não é lugar de
// confiar na herança de env de outra ferramenta.
//
// `godotenv.Load()` do backend NÃO sobrescreve o que já está no ambiente, então estas
// vencem o `backend/.env` local (que é gitignorado e nem existe no runner).
//
// O Vite lê `VITE_*` do process.env por cima dos arquivos `.env` (é o mesmo mecanismo de
// que o `Build frontend` do deploy.yaml depende). As duas VITE_* abaixo são o que
// `frontend/.env.development.local` faz na máquina de dev — gitignorado, logo inexistente
// no runner (VITE_AMBIENTE=local entra aqui pelo mesmo motivo, AD-074). As outras seis `VITE_FIREBASE_*` vêm do `.env.development` commitado
// (test-evinha). Nenhum secret é necessário neste job.
// ---------------------------------------------------------------------------
const ENV = {
  ...process.env,
  FIREBASE_PROJECT_ID: 'test-evinha',
  FRONTEND_ORIGINS: 'http://localhost:5173',
  PORT: '5172',
  FIRESTORE_EMULATOR_HOST: 'localhost:8080',
  FIREBASE_AUTH_EMULATOR_HOST: 'localhost:9099',
  VITE_API_BASE_URL: 'http://localhost:5172',
  VITE_USE_FIREBASE_EMULATOR: 'true',
  VITE_AMBIENTE: 'local',
};

const children = []; // { name, child }

// `kill` nos dois processos na saída: sem isto uma falha no meio deixa api e vite órfãos
// segurando as portas, e a próxima execução falha no preflight por culpa da anterior.
// Windows: `taskkill /T /F` derruba a árvore (o Vite pode ter filhos). POSIX: os filhos
// sobem com `detached: true` (líder do próprio grupo), então `kill(-pid)` pega o grupo.
function killTree(child) {
  if (!child || child.pid === undefined || child.exitCode !== null || child.signalCode !== null) return;
  try {
    if (IS_WIN) {
      spawnSync('taskkill', ['/PID', String(child.pid), '/T', '/F'], { stdio: 'ignore' });
    } else {
      process.kill(-child.pid, 'SIGTERM');
    }
  } catch {
    try {
      child.kill('SIGKILL');
    } catch {
      /* já morreu */
    }
  }
}

let cleaned = false;
function cleanup() {
  if (cleaned) return;
  cleaned = true;
  for (const { child } of children) killTree(child);
}

// 'exit' cobre a saída normal e process.exit(); os sinais cobrem Ctrl+C / kill do
// `emulators:exec`. O handler de 'exit' só pode ser síncrono — por isso killTree é síncrono.
process.on('exit', cleanup);
for (const sig of ['SIGINT', 'SIGTERM', 'SIGHUP']) {
  process.on(sig, () => {
    cleanup();
    process.exit(130);
  });
}

function tail(file, n) {
  try {
    const lines = readFileSync(file, 'utf8').split(/\r?\n/);
    if (lines.at(-1) === '') lines.pop();
    return lines.slice(-n).join('\n');
  } catch {
    return '';
  }
}

function dumpLogs() {
  console.log('----- api (backend) -----');
  console.log(tail(API_LOG, 100));
  console.log('----- dev (vite) -----');
  console.log(tail(DEV_LOG, 100));
  console.log('----- dev (vite, passe prod) -----');
  console.log(tail(DEV_PROD_LOG, 100));
}

function runSync(cmd, args, opts = {}) {
  return spawnSync(cmd, args, { stdio: 'inherit', env: ENV, ...opts });
}

// Sobe um processo com stdout/stderr redirecionados para um arquivo de log.
function startLogged(name, cmd, args, cwd, logFile, env = ENV) {
  const fd = openSync(logFile, 'w');
  const child = spawn(cmd, args, {
    cwd,
    env,
    stdio: ['ignore', fd, fd],
    detached: !IS_WIN,
    windowsHide: true,
  });
  closeSync(fd); // o filho já herdou o descritor
  child.on('error', (err) => console.error(`❌ falha ao iniciar ${name}: ${err.message}`));
  children.push({ name, child });
  return child;
}

// ---------------------------------------------------------------------------
// Preflight: as portas que vamos ocupar têm de estar livres.
// Em CI é sempre verdade; localmente pega o `just all` esquecido noutro terminal, que
// faria a suíte rodar contra a stack alheia (ver o comentário do --free).
// ---------------------------------------------------------------------------
const stackStatus = path.join(ROOT, 'scripts', 'stack-status.mjs');
function stackStatusCmd(arg) {
  return runSync(process.execPath, [stackStatus, arg]).status === 0;
}

if (!stackStatusCmd('--free=5173,5172')) process.exit(1);

console.log('==> Compilando o backend');
const serverBin = path.join('bin', IS_WIN ? 'e2e-server.exe' : 'e2e-server');
const build = runSync('go', ['build', '-o', serverBin, './cmd/server'], { cwd: BACKEND });
if (build.error || build.status !== 0) {
  if (build.error) console.error(`❌ não consegui executar o go: ${build.error.message}`);
  process.exit(build.status || 1);
}

// Executáveis chamados direto (sem shell, sem `npx`/`npm run`): o PID é o do processo real,
// não o de um wrapper que morreria sem levar o filho junto. No Windows `node_modules/.bin/*`
// são shims .cmd — por isso chamamos o JS de entrada do vite/playwright com o próprio node.
console.log('==> Subindo api (:5172) e dev server (:5173)');
startLogged('api', path.join(BACKEND, serverBin), [], BACKEND, API_LOG);
const viteArgs = [path.join(FRONTEND, 'node_modules', 'vite', 'bin', 'vite.js'), 'dev', '--port', '5173', '--strictPort'];
const viteLocal = startLogged('vite', process.execPath, viteArgs, FRONTEND, DEV_LOG);

if (!stackStatusCmd('--wait=120')) {
  console.log('❌ a stack não subiu — logs abaixo.');
  dumpLogs();
  process.exit(1);
}

// Warmup: a primeira navegação de um dev server frio paga a transformação do grafo de
// módulos inteiro, e o fixture `authedPage` só espera 10s pelo `__testSignIn`. Pagar isso
// aqui, fora do relógio do primeiro teste, evita transformar lentidão de runner em
// vermelho intermitente. Falha ignorada porque isto é aquecimento, não asserção.
console.log('==> Aquecendo o dev server');
try {
  const res = await fetch('http://localhost:5173/login', { signal: AbortSignal.timeout(60_000) });
  await res.arrayBuffer();
} catch {
  /* aquecimento */
}

console.log('==> Playwright');
const playwrightCli = path.join(FRONTEND, 'node_modules', '@playwright', 'test', 'cli.js');
const pw = runSync(process.execPath, [playwrightCli, 'test', ...process.argv.slice(2)], { cwd: FRONTEND });
let status = pw.status ?? 1;
if (pw.error) console.error(`❌ não consegui executar o playwright: ${pw.error.message}`);

// ---------------------------------------------------------------------------
// Segundo passe (AD-074): mesmo emulador e mesma origem localhost:5173, mas o Vite sobe com
// VITE_AMBIENTE=prod e só e2e/ambiente.test.ts roda. Roda mesmo se o primeiro passe falhou.
// ---------------------------------------------------------------------------
console.log('==> Segundo passe: ambiente prod');
killTree(viteLocal);
let livre = false;
for (let i = 0; i < 20 && !livre; i++) {
  livre = spawnSync(process.execPath, [stackStatus, '--free=5173', '--quiet'], { stdio: 'ignore' }).status === 0;
  if (!livre) await new Promise((r) => setTimeout(r, 500));
}
let statusProd = 1;
if (!livre) {
  console.error('❌ a porta 5173 não liberou em 10s — passe prod não executado.');
} else {
  const envProd = { ...ENV, VITE_AMBIENTE: 'prod' };
  startLogged('vite-prod', process.execPath, viteArgs, FRONTEND, DEV_PROD_LOG, envProd);
  if (!stackStatusCmd('--wait=120')) {
    console.log('❌ a stack não subiu no passe prod.');
  } else {
    try {
      const res = await fetch('http://localhost:5173/login', { signal: AbortSignal.timeout(60_000) });
      await res.arrayBuffer();
    } catch {
      /* aquecimento */
    }
    const pwProd = runSync(
      process.execPath,
      [playwrightCli, 'test', 'e2e/ambiente.test.ts', '--output=test-results-prod'],
      {
        cwd: FRONTEND,
        env: { ...ENV, E2E_AMBIENTE_ESPERADO: 'prod', PLAYWRIGHT_HTML_OUTPUT_DIR: 'playwright-report-prod' },
      },
    );
    statusProd = pwProd.status ?? 1;
    if (pwProd.error) console.error(`❌ não consegui executar o playwright (prod): ${pwProd.error.message}`);
  }
}

// O log da api é o que diz se um teste vermelho foi 500 do backend ou asserção de UI —
// sem isto o runner só mostra o lado do browser.
const falhou = status !== 0 || statusProd !== 0;
if (falhou) dumpLogs();

process.exit(falhou ? 1 : 0);
