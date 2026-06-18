/**
 * Tira screenshots de baseline de todas as telas do app.
 * Pré-requisito: `just all` rodando (emulators + api + dev).
 * Uso: node specs/ux-ui-mobile-first/screenshots/take-baseline.mjs
 */

import { chromium } from "@playwright/test";
import path from "node:path";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const OUT = path.join(__dirname, "baseline");
const BASE_URL = "http://localhost:5173";

const EMULATOR_AUTH = "http://localhost:9099";
const EMULATOR_FIRESTORE = "http://localhost:8080";
const PROJECT_ID = "test-evinha";
const API_KEY = "emulator-api-key";

const MOBILE = { width: 390, height: 844 };   // iPhone 14
const DESKTOP = { width: 1440, height: 900 };

// ── seed ────────────────────────────────────────────────────────────────────

async function signUp(email, password) {
  const r = await fetch(
    `${EMULATOR_AUTH}/identitytoolkit.googleapis.com/v1/accounts:signUp?key=${API_KEY}`,
    { method: "POST", headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ email, password, returnSecureToken: true }) }
  );
  const d = await r.json();
  if (d.localId) return d.localId;

  const r2 = await fetch(
    `${EMULATOR_AUTH}/identitytoolkit.googleapis.com/v1/accounts:signInWithPassword?key=${API_KEY}`,
    { method: "POST", headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ email, password, returnSecureToken: true }) }
  );
  return (await r2.json()).localId;
}

async function seedDoc(uid, email, displayName, roles) {
  const now = new Date().toISOString();
  await fetch(
    `${EMULATOR_FIRESTORE}/v1/projects/${PROJECT_ID}/databases/(default)/documents/users/${uid}`,
    {
      method: "PATCH",
      headers: { "Content-Type": "application/json", Authorization: "Bearer owner" },
      body: JSON.stringify({
        fields: {
          uid: { stringValue: uid },
          displayName: { stringValue: displayName },
          email: { stringValue: email },
          photoURL: { stringValue: "" },
          roles: { mapValue: { fields: Object.fromEntries(
            Object.entries(roles).map(([k, v]) => [k, { stringValue: v }])
          ) } },
          createdAt: { timestampValue: now },
          lastLoginAt: { timestampValue: now },
        },
      }),
    }
  );
}

async function seedUsers() {
  const users = [
    { email: "sem-role@e2e.test",  password: "e2e-password-123", displayName: "Teste Sem Role",  roles: {} },
    { email: "almoco@e2e.test",    password: "e2e-password-123", displayName: "Teste Almoço",    roles: { almoco: "membro" } },
    { email: "gestao@e2e.test",    password: "e2e-password-123", displayName: "Teste Gestão",    roles: { gestao: "admin", almoco: "membro", atendimento: "atendente" } },
    { email: "atendimento@e2e.test", password: "e2e-password-123", displayName: "Teste Atendimento", roles: { atendimento: "atendente" } },
  ];
  for (const u of users) {
    const uid = await signUp(u.email, u.password);
    await seedDoc(uid, u.email, u.displayName, u.roles);
    console.log(`  seeded: ${u.email} (${uid})`);
  }
}

// ── auth helper ─────────────────────────────────────────────────────────────

async function newAuthedPage(browser, email, password) {
  const ctx = await browser.newContext();
  const page = await ctx.newPage();
  await page.goto(`${BASE_URL}/login`);
  await page.waitForFunction(
    () => typeof window.__testSignIn === "function",
    { timeout: 15_000 }
  );
  await page.evaluate(
    ({ email, password }) => window.__testSignIn(email, password),
    { email, password }
  );
  await page.goto(`${BASE_URL}/`);
  await page.waitForFunction(
    () => !window.location.pathname.startsWith("/login"),
    { timeout: 10_000 }
  );
  return { ctx, page };
}

// ── screenshot helper ────────────────────────────────────────────────────────

async function shot(page, slug, viewport) {
  await page.setViewportSize(viewport);
  await page.waitForTimeout(600); // deixa render estabilizar
  const file = path.join(OUT, `${slug}.png`);
  await page.screenshot({ path: file, fullPage: true });
  console.log(`  ✔ ${slug}.png`);
}

// ── main ────────────────────────────────────────────────────────────────────

async function main() {
  console.log("Seeding emulator users...");
  await seedUsers();

  const browser = await chromium.launch();

  // ── Login (sem auth) ──────────────────────────────────────────────────────
  console.log("\nLogin screen...");
  {
    const ctx = await browser.newContext({ viewport: MOBILE });
    const page = await ctx.newPage();
    await page.goto(`${BASE_URL}/login`);
    await page.waitForLoadState("networkidle");
    await shot(page, "login--mobile", MOBILE);
    await ctx.close();
  }

  // ── Tela de espera (sem role) ─────────────────────────────────────────────
  console.log("\nTela de espera (sem role)...");
  {
    const { ctx, page } = await newAuthedPage(browser, "sem-role@e2e.test", "e2e-password-123");
    await page.goto(`${BASE_URL}/espera`);
    await page.waitForLoadState("networkidle");
    await shot(page, "espera--mobile", MOBILE);
    await ctx.close();
  }

  // ── Módulo Almoço (mobile — Reservador / Cozinha) ─────────────────────────
  console.log("\nMódulo Almoço — mobile...");
  {
    const { ctx, page } = await newAuthedPage(browser, "almoco@e2e.test", "e2e-password-123");

    await page.goto(`${BASE_URL}/almoco`);
    await page.waitForLoadState("networkidle");
    await shot(page, "almoco-home--mobile", MOBILE);

    await page.goto(`${BASE_URL}/almoco/eventos`);
    await page.waitForLoadState("networkidle");
    await shot(page, "almoco-eventos--mobile", MOBILE);

    await page.goto(`${BASE_URL}/almoco/reservas`);
    await page.waitForLoadState("networkidle");
    await shot(page, "almoco-reservas--mobile", MOBILE);

    await page.goto(`${BASE_URL}/almoco/cozinha`);
    await page.waitForLoadState("networkidle");
    await shot(page, "almoco-cozinha--mobile", MOBILE);

    // Caixa também em desktop
    await page.goto(`${BASE_URL}/almoco/caixa`);
    await page.waitForLoadState("networkidle");
    await shot(page, "almoco-caixa--mobile", MOBILE);
    await shot(page, "almoco-caixa--desktop", DESKTOP);

    await ctx.close();
  }

  // ── Módulo Atendimento ────────────────────────────────────────────────────
  console.log("\nMódulo Atendimento...");
  {
    const { ctx, page } = await newAuthedPage(browser, "atendimento@e2e.test", "e2e-password-123");

    await page.goto(`${BASE_URL}/atendimento`);
    await page.waitForLoadState("networkidle");
    await shot(page, "atendimento-home--mobile", MOBILE);
    await shot(page, "atendimento-home--desktop", DESKTOP);

    await ctx.close();
  }

  // ── Admin ─────────────────────────────────────────────────────────────────
  console.log("\nAdmin...");
  {
    const { ctx, page } = await newAuthedPage(browser, "gestao@e2e.test", "e2e-password-123");

    await page.goto(`${BASE_URL}/admin`);
    await page.waitForLoadState("networkidle");
    await shot(page, "admin-home--mobile", MOBILE);
    await shot(page, "admin-home--desktop", DESKTOP);

    await page.goto(`${BASE_URL}/admin/auditoria`);
    await page.waitForLoadState("networkidle");
    await shot(page, "admin-auditoria--mobile", MOBILE);
    await shot(page, "admin-auditoria--desktop", DESKTOP);

    await ctx.close();
  }

  await browser.close();
  console.log(`\nDone. Screenshots em: ${OUT}`);
}

main().catch((e) => { console.error(e); process.exit(1); });
