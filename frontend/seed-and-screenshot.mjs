import { chromium } from "@playwright/test";
import path from "node:path";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const OUT = path.join(
  __dirname,
  "../specs/ux-ui-mobile-first/screenshots/baseline",
);
const BASE_URL = "http://localhost:5173";
const EMULATOR_AUTH = "http://localhost:9099";
const EMULATOR_FIRESTORE = "http://localhost:8080";
const PROJECT_ID = "test-evinha";
const API_KEY = "emulator-api-key";
const EVENTOS_BASE = `${EMULATOR_FIRESTORE}/v1/projects/${PROJECT_ID}/databases/(default)/documents/eventos`;
const AUDIT_BASE = `${EMULATOR_FIRESTORE}/v1/projects/${PROJECT_ID}/databases/(default)/documents/audit`;

const MOBILE = { width: 390, height: 844 };
const DESKTOP = { width: 1440, height: 900 };

// ── helpers Firestore ────────────────────────────────────────────────────────

async function fs(path, body) {
  const method = body ? "PATCH" : "GET";
  const r = await fetch(
    `${EMULATOR_FIRESTORE}/v1/projects/${PROJECT_ID}/databases/(default)/documents/${path}`,
    {
      method,
      headers: {
        "Content-Type": "application/json",
        Authorization: "Bearer owner",
      },
      ...(body ? { body: JSON.stringify(body) } : {}),
    },
  );
  return r.json();
}

async function clearColecao(colecao) {
  const res = await fs(colecao);
  for (const doc of res.documents || []) {
    const name = doc.name.split("/documents/")[1];
    await fetch(
      `${EMULATOR_FIRESTORE}/v1/projects/${PROJECT_ID}/databases/(default)/documents/${name}`,
      {
        method: "DELETE",
        headers: { Authorization: "Bearer owner" },
      },
    );
  }
}

// ── seed ────────────────────────────────────────────────────────────────────

async function seedAll() {
  const now = new Date().toISOString();
  const nextSun = new Date();
  nextSun.setDate(nextSun.getDate() + (7 - nextSun.getDay()));
  const eventDate = nextSun.toISOString().slice(0, 10);
  const EVENTO_ID = "ux-audit-evento";

  console.log("  limpando eventos anteriores...");
  await clearColecao("eventos");
  await clearColecao("audit");

  console.log("  semeando evento...");
  await fetch(`${EVENTOS_BASE}/${EVENTO_ID}`, {
    method: "PATCH",
    headers: {
      "Content-Type": "application/json",
      Authorization: "Bearer owner",
    },
    body: JSON.stringify({
      fields: {
        date: { stringValue: eventDate },
        precoAdulto: { integerValue: 2500 },
        precoInfantil: { integerValue: 1000 },
        precoPote: { integerValue: 1500 },
        precoTakeoutCompleto: { integerValue: 2300 },
        meatCapacity: { integerValue: 90 },
        veganCapacity: { integerValue: 10 },
        meatRemaining: { doubleValue: 73.5 },
        veganRemaining: { doubleValue: 7 },
        tradicionalWalkinRemaining: { doubleValue: 8 },
        simplesWalkinRemaining: { doubleValue: 5 },
        veganWalkinRemaining: { doubleValue: 2 },
        createdAt: { timestampValue: now },
        createdBy: { stringValue: "ux-audit" },
        updatedAt: { timestampValue: now },
      },
    }),
  });

  // Reservas
  const reservas = [
    {
      id: "r1",
      name: "Maria Silva",
      contact: "4161234567",
      checkedIn: true,
      items: [
        { type: "tradicional", categoria: "adulto", quantidade: 2, notes: "" },
        {
          type: "tradicional",
          categoria: "infantil",
          quantidade: 1,
          notes: "",
        },
      ],
      payments: [{ method: "square", amountCents: 6000, paidAt: now }],
      extraCharge: 0,
    },
    {
      id: "r2",
      name: "João Pereira",
      contact: "4169876543",
      checkedIn: false,
      items: [
        {
          type: "vegan",
          categoria: "adulto",
          quantidade: 1,
          notes: "sem feijão",
        },
      ],
      payments: [],
      extraCharge: 0,
    },
    {
      id: "r3",
      name: "Ana Souza",
      contact: "4165551234",
      checkedIn: false,
      items: [
        { type: "simples", categoria: "adulto", quantidade: 1, notes: "" },
        { type: "tradicional", categoria: "adulto", quantidade: 1, notes: "" },
      ],
      payments: [{ method: "dinheiro", amountCents: 2500, paidAt: now }],
      extraCharge: 0,
    },
    {
      id: "r4",
      name: "Carlos Oliveira",
      contact: "",
      checkedIn: true,
      items: [
        { type: "tradicional", categoria: "adulto", quantidade: 3, notes: "" },
      ],
      payments: [{ method: "etransfer", amountCents: 7500, paidAt: now }],
      extraCharge: 500,
    },
    {
      id: "r5",
      name: "Lucia Ferreira",
      contact: "4167778888",
      checkedIn: false,
      items: [{ type: "vegan", categoria: "adulto", quantidade: 2, notes: "" }],
      payments: [],
      extraCharge: 0,
    },
    {
      id: "r6",
      name: "Pedro Santos",
      contact: "4163334444",
      checkedIn: false,
      items: [
        { type: "tradicional", categoria: "adulto", quantidade: 1, notes: "" },
      ],
      payments: [{ method: "dinheiro", amountCents: 1000, paidAt: now }],
      extraCharge: 0,
    },
    {
      id: "r7",
      name: "Fatima Costa",
      contact: "4162223333",
      checkedIn: true,
      items: [
        { type: "simples", categoria: "adulto", quantidade: 2, notes: "" },
        { type: "simples", categoria: "infantil", quantidade: 2, notes: "" },
      ],
      payments: [{ method: "square", amountCents: 5000, paidAt: now }],
      extraCharge: 0,
    },
    {
      id: "r8",
      name: "Roberto Lima (takeout)",
      contact: "4161112222",
      checkedIn: false,
      items: [
        {
          type: "tradicional",
          categoria: "adulto",
          quantidade: 2,
          notes: "extra molho",
        },
      ],
      payments: [],
      extraCharge: 0,
    },
  ];

  console.log("  semeando reservas...");
  for (const r of reservas) {
    const fields = {
      name: { stringValue: r.name },
      contact: { stringValue: r.contact },
      extraCharge: { integerValue: r.extraCharge },
      checkedInAt: r.checkedIn ? { timestampValue: now } : { nullValue: null },
      createdAt: { timestampValue: now },
      createdBy: { stringValue: "ux-audit" },
      updatedAt: { timestampValue: now },
      items: {
        arrayValue: {
          values: r.items.map((i) => ({
            mapValue: {
              fields: {
                type: { stringValue: i.type },
                categoria: { stringValue: i.categoria },
                quantidade: { integerValue: i.quantidade },
                notes: { stringValue: i.notes },
              },
            },
          })),
        },
      },
      productItems: { arrayValue: { values: [] } },
      payments: {
        arrayValue: {
          values: r.payments.map((p) => ({
            mapValue: {
              fields: {
                method: { stringValue: p.method },
                amountCents: { integerValue: p.amountCents },
                paidAt: { timestampValue: p.paidAt },
              },
            },
          })),
        },
      },
    };
    await fetch(`${EVENTOS_BASE}/${EVENTO_ID}/reservas/${r.id}`, {
      method: "PATCH",
      headers: {
        "Content-Type": "application/json",
        Authorization: "Bearer owner",
      },
      body: JSON.stringify({ fields }),
    });
  }

  // Produtos
  console.log("  semeando produtos...");
  const produtos = [
    {
      id: "p1",
      nome: "Pudim",
      categoria: "sobremesa",
      priceCents: 500,
      remaining: 12,
      unlimited: false,
    },
    {
      id: "p2",
      nome: "Brigadeiro",
      categoria: "sobremesa",
      priceCents: 200,
      remaining: 30,
      unlimited: false,
    },
    {
      id: "p3",
      nome: "Guaraná",
      categoria: "bebida",
      priceCents: 250,
      remaining: -1,
      unlimited: true,
    },
    {
      id: "p4",
      nome: "Água",
      categoria: "bebida",
      priceCents: 0,
      remaining: -1,
      unlimited: true,
    },
  ];
  for (const p of produtos) {
    await fetch(`${EVENTOS_BASE}/${EVENTO_ID}/produtos/${p.id}`, {
      method: "PATCH",
      headers: {
        "Content-Type": "application/json",
        Authorization: "Bearer owner",
      },
      body: JSON.stringify({
        fields: {
          nome: { stringValue: p.nome },
          categoria: { stringValue: p.categoria },
          priceCents: { integerValue: p.priceCents },
          remaining: { integerValue: p.remaining },
          unlimited: { booleanValue: p.unlimited },
          createdAt: { timestampValue: now },
        },
      }),
    });
  }

  // Audit entries
  console.log("  semeando audit log...");
  const auditEntries = [
    {
      id: "a1",
      actorUid: "admin-uid-001",
      targetUid: "user-uid-002",
      entityType: "user",
      action: "roles.almoco: null → membro",
      timestamp: new Date(Date.now() - 3600000).toISOString(),
    },
    {
      id: "a2",
      actorUid: "admin-uid-001",
      targetUid: "user-uid-003",
      entityType: "user",
      action: "roles.atendimento: null → atendente",
      timestamp: new Date(Date.now() - 7200000).toISOString(),
    },
    {
      id: "a3",
      actorUid: "admin-uid-001",
      targetUid: "user-uid-004",
      entityType: "user",
      action: "roles.gestao: null → delegador",
      timestamp: new Date(Date.now() - 86400000).toISOString(),
    },
    {
      id: "a4",
      actorUid: "admin-uid-001",
      targetUid: "user-uid-002",
      entityType: "user",
      action: "roles.almoco: membro → null",
      timestamp: new Date(Date.now() - 172800000).toISOString(),
    },
  ];
  for (const a of auditEntries) {
    await fetch(`${AUDIT_BASE}/${a.id}`, {
      method: "PATCH",
      headers: {
        "Content-Type": "application/json",
        Authorization: "Bearer owner",
      },
      body: JSON.stringify({
        fields: {
          actorUid: { stringValue: a.actorUid },
          targetUid: { stringValue: a.targetUid },
          entityType: { stringValue: a.entityType },
          action: { stringValue: a.action },
          timestamp: { timestampValue: a.timestamp },
        },
      }),
    });
  }

  console.log("  seed completo.");
  return { EVENTO_ID };
}

// ── auth ─────────────────────────────────────────────────────────────────────

// eslint-disable-next-line @typescript-eslint/no-unused-vars
async function signUp(email, password) {
  const r = await fetch(
    `${EMULATOR_AUTH}/identitytoolkit.googleapis.com/v1/accounts:signUp?key=${API_KEY}`,
    {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ email, password, returnSecureToken: true }),
    },
  );
  const d = await r.json();
  if (d.localId) return d.localId;
  const r2 = await fetch(
    `${EMULATOR_AUTH}/identitytoolkit.googleapis.com/v1/accounts:signInWithPassword?key=${API_KEY}`,
    {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ email, password, returnSecureToken: true }),
    },
  );
  return (await r2.json()).localId;
}

async function newAuthedPage(browser, email, password) {
  const ctx = await browser.newContext();
  const page = await ctx.newPage();
  await page.goto(`${BASE_URL}/login`);
  await page.waitForFunction(() => typeof window.__testSignIn === "function", {
    timeout: 15_000,
  });
  await page.evaluate(
    ({ email, password }) => window.__testSignIn(email, password),
    { email, password },
  );
  await page.goto(`${BASE_URL}/`);
  await page.waitForFunction(
    () => !window.location.pathname.startsWith("/login"),
    { timeout: 15_000 },
  );
  await page.waitForTimeout(1200);
  return { ctx, page };
}

async function shot(page, slug, viewport) {
  await page.setViewportSize(viewport);
  await page.waitForTimeout(1000);
  await page.screenshot({
    path: path.join(OUT, `${slug}.png`),
    fullPage: true,
  });
  console.log(`  ✔ ${slug}.png`);
}

async function goto(page, url) {
  await page.goto(url);
  await page.waitForLoadState("domcontentloaded");
  await page.waitForTimeout(1500);
}

// ── main ────────────────────────────────────────────────────────────────────

async function main() {
  console.log("\nSemeando dados...");
  const { EVENTO_ID } = await seedAll();

  const browser = await chromium.launch();

  // Almoço com dados — usuário almoco
  console.log("\nAlmoço com dados...");
  {
    const { ctx, page } = await newAuthedPage(
      browser,
      "almoco@e2e.test",
      "e2e-password-123",
    );

    await goto(page, `${BASE_URL}/almoco/eventos`);
    await shot(page, "almoco-eventos-com-dados--mobile", MOBILE);

    await goto(page, `${BASE_URL}/almoco/eventos/${EVENTO_ID}`);
    await shot(page, "almoco-evento-detalhe--mobile", MOBILE);
    await shot(page, "almoco-evento-detalhe--desktop", DESKTOP);

    await goto(page, `${BASE_URL}/almoco/eventos/${EVENTO_ID}/reservas`);
    await shot(page, "almoco-reservas-com-dados--mobile", MOBILE);

    await goto(page, `${BASE_URL}/almoco/cozinha`);
    await shot(page, "almoco-cozinha-com-dados--mobile", MOBILE);

    // Caixa — mobile e desktop
    await goto(page, `${BASE_URL}/almoco/caixa`);
    await shot(page, "almoco-caixa-com-dados--mobile", MOBILE);
    await shot(page, "almoco-caixa-com-dados--desktop", DESKTOP);

    await ctx.close();
  }

  // Admin auditoria com dados
  console.log("\nAdmin com dados...");
  {
    const { ctx, page } = await newAuthedPage(
      browser,
      "gestao@e2e.test",
      "e2e-password-123",
    );

    await goto(page, `${BASE_URL}/admin/auditoria`);
    await shot(page, "admin-auditoria-com-dados--mobile", MOBILE);
    await shot(page, "admin-auditoria-com-dados--desktop", DESKTOP);

    await ctx.close();
  }

  await browser.close();
  console.log(`\nDone. ${OUT}`);
}

main().catch((e) => {
  console.error(e);
  process.exit(1);
});
