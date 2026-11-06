#!/usr/bin/env node
// stack-status.mjs — verifica de uma vez as portas da stack de dev local
// (emuladores + api + frontend), para não gastar N comandos de `ss`/`curl`
// espalhados a cada vez que o E2E precisa da stack de pé.
//
// Serviços e portas (fonte da verdade em comentário):
//   dev (Vite)          5173  — frontend/vite
//   api (backend Go)    5172  — backend/internal/config default PORT (5172)
//   firestore emulator  8080  — firebase.json
//   auth emulator       9099  — firebase.json
//   emulator UI         4000  — firebase.json (informativo, não bloqueia)
//
// Uso:
//   node scripts/stack-status.mjs           → tabela + exit 0 se os core estão de pé, senão 1
//   node scripts/stack-status.mjs --wait    → pola até os core subirem (timeout 120s) ou 1
//   node scripts/stack-status.mjs --wait=60 → idem, com timeout de 60s
//   node scripts/stack-status.mjs --quiet   → sem tabela, só o exit code (para loops)
//   node scripts/stack-status.mjs --free=5173,5172
//                                           → pergunta INVERSA: exit 0 só se as portas
//                                             listadas estiverem LIVRES. Para quem vai SUBIR
//                                             a stack (scripts/e2e-ci.mjs) em vez de usá-la:
//                                             sem isto, um `just all` esquecido noutro
//                                             terminal deixa as portas ocupadas, o script
//                                             novo falha ao bindar e a suíte roda contra a
//                                             stack ALHEIA — verde ou vermelho pelo motivo
//                                             errado, que é o modo de falha mais caro.
//
// "core" = dev + api + firestore + auth (o que o E2E exige). A UI (4000) é só
// informativa e não conta para o exit code.

import net from 'node:net';

// Os dois loopbacks, não só o IPv4. O Vite faz bind em `localhost`, que o Node
// resolve por `::1` nesta máquina — ele escuta SÓ em IPv6, enquanto o emulador
// de Auth escuta só em `127.0.0.1`. Sondar apenas um dos dois dava falso
// negativo no 5173 com o dev server de pé: `just stack` dizia "stack
// incompleta" enquanto `curl localhost:5173` respondia 200. Custa caro porque
// testing.md §7 manda rodar `just stack` como PRIMEIRO passo de diagnóstico do
// e2e — um falso negativo aqui manda quem depura atrás da stack errada, e faz o
// `--wait` de scripts/e2e-ci.mjs expirar com o dev server já servindo.
const HOSTS = ['127.0.0.1', '::1'];

const SERVICES = [
  { name: 'dev (Vite)', port: 5173, core: true },
  { name: 'api (backend)', port: 5172, core: true },
  { name: 'firestore', port: 8080, core: true },
  { name: 'auth', port: 9099, core: true },
  { name: 'emulator UI', port: 4000, core: false },
];

// Um socket TCP que conecta = porta escutando. Mais barato e portável que
// `ss`/`curl` (não depende de HTTP responder, só do listener).
function checkHostPort(host, port, timeout = 500) {
  return new Promise((resolve) => {
    const socket = new net.Socket();
    const finish = (up) => {
      socket.destroy();
      resolve(up);
    };
    socket.setTimeout(timeout);
    socket.once('connect', () => finish(true));
    socket.once('timeout', () => finish(false));
    socket.once('error', () => finish(false));
    socket.connect(port, host);
  });
}

// Escutar em QUALQUER um dos loopbacks basta — o browser e o `fetch` do
// global-setup chegam por `localhost`, que resolve para o que estiver de pé.
async function checkPort(port) {
  const results = await Promise.all(
    HOSTS.map((host) => checkHostPort(host, port)),
  );
  return results.some(Boolean);
}

async function probe() {
  return Promise.all(
    SERVICES.map(async (s) => ({ ...s, up: await checkPort(s.port) })),
  );
}

const coreUp = (results) => results.filter((r) => r.core).every((r) => r.up);

function render(results) {
  return results
    .map((r) => {
      const mark = r.up ? '✓' : '✗';
      const tag = r.core ? '' : '  (opcional)';
      return `  ${mark} ${String(r.port).padEnd(5)} ${r.name}${tag}`;
    })
    .join('\n');
}

// --- args ---
const args = process.argv.slice(2);
const quiet = args.includes('--quiet');
const waitArg = args.find((a) => a === '--wait' || a.startsWith('--wait='));
const wait = waitArg !== undefined;

let timeoutSec = 120;
if (waitArg?.includes('=')) {
  const n = Number(waitArg.split('=')[1]);
  if (Number.isFinite(n) && n > 0) timeoutSec = n;
}

const freeArg = args.find((a) => a.startsWith('--free='));

const INTERVAL_MS = 2000;
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

// --- modo --free: pergunta inversa, ninguém pode estar escutando nestas portas ---
//
// Sonda por BIND, não por connect. Duas razões, ambas mordidas na prática:
//   1. "Consigo bindar?" é literalmente a pergunta de quem vai subir o processo — um
//      connect que falha ainda deixa espaço para a porta estar tomada de um jeito que
//      não aceita conexão.
//   2. O connect só encontra quem escuta no loopback que ele sondar. O Vite binda em
//      `localhost`, que nesta máquina resolve para `::1`: uma sonda IPv4-only diz
//      "5173 livre" com o dev server de pé e o `curl localhost:5173` respondendo 200.
//      O bind erra EADDRINUSE nos dois casos, por família, sem depender disso.
// Tentar as duas famílias (mesmo HOSTS do probe de connect) e considerar ocupada se
// QUALQUER uma recusar.
function isPortFree(port) {
  const tryBind = (host) =>
    new Promise((resolve) => {
      const srv = net.createServer();
      srv.once('error', (err) => {
        // EADDRNOTAVAIL / EAFNOSUPPORT = esta família não existe aqui (host sem IPv6,
        // por exemplo). Ausência de família não é porta ocupada.
        resolve(err.code !== 'EADDRINUSE');
      });
      srv.once('listening', () => srv.close(() => resolve(true)));
      srv.listen({ host, port, exclusive: true });
    });

  return Promise.all(HOSTS.map(tryBind)).then((r) => r.every(Boolean));
}

if (freeArg) {
  const ports = freeArg
    .split('=')[1]
    .split(',')
    .map((p) => Number(p.trim()))
    .filter((p) => Number.isFinite(p) && p > 0);

  const busy = [];
  for (const port of ports) {
    if (!(await isPortFree(port))) busy.push(port);
  }

  if (busy.length && !quiet) {
    const nomes = busy.map(
      (p) => `${p}${SERVICES.find((s) => s.port === p) ? ` (${SERVICES.find((s) => s.port === p).name})` : ''}`,
    );
    console.log(
      `❌ porta(s) ocupada(s): ${nomes.join(', ')}\n` +
        `   Este script sobe a própria stack — derrube a que já está de pé (o \`just all\` de outro terminal) antes.`,
    );
  }
  process.exit(busy.length ? 1 : 0);
}

if (!wait) {
  const results = await probe();
  if (!quiet) {
    console.log(render(results));
    console.log(
      coreUp(results)
        ? '\n✅ stack de pé (todos os serviços core).'
        : '\n⏳ stack incompleta — inicie com `just all`.',
    );
  }
  process.exit(coreUp(results) ? 0 : 1);
}

// --- modo --wait: pola até os core subirem ou estourar o timeout ---
const deadline = Date.now() + timeoutSec * 1000;
let ready = false;
while (Date.now() < deadline) {
  if (coreUp(await probe())) {
    ready = true;
    break;
  }
  if (!quiet) process.stdout.write('.');
  await sleep(INTERVAL_MS);
}

if (!quiet) {
  const results = await probe();
  console.log(ready ? `\n${render(results)}\n\n✅ stack pronta.` : '');
  if (!ready) {
    console.log(
      `\n⏱️  timeout (${timeoutSec}s) — stack não subiu. Rode \`just all\` em outro terminal.\n${render(results)}`,
    );
  }
}
process.exit(ready ? 0 : 1);
