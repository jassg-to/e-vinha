import { test as base, expect } from "@playwright/test";
import { test } from "./fixtures/index.ts";
import { EMULATOR_FIRESTORE, PROJECT_ID } from "./users.ts";
import { seedPessoa } from "./global-setup.ts";

/**
 * Smoke E2E da folha de preparo de takeout (feature folha-takeout).
 *
 * Cobre:
 *  - Matriz de acesso do route group (print): a folha não vaza para quem não
 *    tem roles.almoco (guard de (print)/almoco/+layout.svelte).
 *  - Happy-path: logado como almoco, a folha renderiza cabeçalho + botão
 *    Imprimir e NÃO tem AppBar (página standalone print-focused).
 *  - P11: a folha passou a ler `api.listReservas` (backend), não mais o
 *    Firestore direto — a linha impressa mostra o name/contact do JOIN com
 *    `pessoas/{id}` (nunca persistidos no documento da reserva). O smoke
 *    semeia uma Pessoa + reserva com 1 item takeout e assere que a linha
 *    mostra o nome/telefone da Pessoa; se o passo 33 (troca de fonte de
 *    dados) for revertido, a leitura via Firestore cru não teria como
 *    resolver esse nome e o teste cai.
 *
 * Pré-requisito: `just all` rodando (emulators + api + dev).
 *
 * Seed: o happy-path exige um evento com date ≥ hoje, senão a folha cai em
 * o estado vazio ("Nenhum evento cadastrado.") e o cabeçalho não renderiza. Padrão de
 * caixa.test.ts: beforeAll limpa TODOS os eventos (determinismo do evento
 * padrão, o "mais próximo de hoje") + semeia um evento via REST (Bearer owner); afterAll limpa o
 * semeado. Também semeia 1 Pessoa + 1 reserva com item takeout (categoria
 * "pote") — a folha vazia (cabeçalho zerado + 5 linhas) já era estado válido
 * antes do P11, mas sem nenhuma reserva o teste não cobre a resolução de
 * identidade via join.
 */

const EVENTOS_BASE = `${EMULATOR_FIRESTORE}/v1/projects/${PROJECT_ID}/databases/(default)/documents/eventos`;
const SEED_EVENTO_ID = "e2e-folha-smoke";
const SEED_RESERVA_ID = "e2e-folha-reserva";
const SEED_PESSOA_ID = "e2e-pessoa-folha";
const SEED_PESSOA_NOME = "Folha Takeout E2E";
const SEED_PESSOA_TELEFONE = "+15145550199";

async function seedEvento(): Promise<void> {
  const d = new Date();
  d.setDate(d.getDate() + 7); // próxima semana — dentro da janela ativa
  const date = d.toISOString().slice(0, 10);
  const now = new Date().toISOString();

  await fetch(
    `${EVENTOS_BASE}/${SEED_EVENTO_ID}?updateMask.fieldPaths=date&updateMask.fieldPaths=precoAdulto&updateMask.fieldPaths=precoInfantil&updateMask.fieldPaths=precoPote&updateMask.fieldPaths=precoTakeoutCompleto&updateMask.fieldPaths=meatCapacity&updateMask.fieldPaths=veganCapacity&updateMask.fieldPaths=meatRemaining&updateMask.fieldPaths=veganRemaining&updateMask.fieldPaths=createdAt&updateMask.fieldPaths=createdBy&updateMask.fieldPaths=updatedAt`,
    {
      method: "PATCH",
      headers: {
        Authorization: "Bearer owner",
        "Content-Type": "application/json",
      },
      body: JSON.stringify({
        fields: {
          date: { stringValue: date },
          precoAdulto: { integerValue: 2500 },
          precoInfantil: { integerValue: 1000 },
          precoPote: { integerValue: 1500 },
          precoTakeoutCompleto: { integerValue: 2300 },
          meatCapacity: { integerValue: 90 },
          veganCapacity: { integerValue: 10 },
          meatRemaining: { integerValue: 90 },
          veganRemaining: { integerValue: 10 },
          createdAt: { timestampValue: now },
          createdBy: { stringValue: "e2e-seed" },
          updatedAt: { timestampValue: now },
        },
      }),
    },
  );
}

// Reserva com 1 item takeout (categoria "pote" — isTakeoutItem) vinculada à
// Pessoa semeada. name/contact NÃO fazem parte do documento (P11): a folha só
// consegue mostrá-los via join no backend.
async function seedReserva(): Promise<void> {
  await seedPessoa(SEED_PESSOA_ID, SEED_PESSOA_NOME, SEED_PESSOA_TELEFONE);

  const now = new Date().toISOString();
  const reservaUrl =
    `${EVENTOS_BASE}/${SEED_EVENTO_ID}/reservas/${SEED_RESERVA_ID}` +
    `?updateMask.fieldPaths=pessoaId&updateMask.fieldPaths=items` +
    `&updateMask.fieldPaths=productItems&updateMask.fieldPaths=extraCharge` +
    `&updateMask.fieldPaths=payments&updateMask.fieldPaths=checkedInAt` +
    `&updateMask.fieldPaths=createdAt&updateMask.fieldPaths=createdBy&updateMask.fieldPaths=updatedAt`;
  await fetch(reservaUrl, {
    method: "PATCH",
    headers: {
      Authorization: "Bearer owner",
      "Content-Type": "application/json",
    },
    body: JSON.stringify({
      fields: {
        pessoaId: { stringValue: SEED_PESSOA_ID },
        items: {
          arrayValue: {
            values: [
              {
                mapValue: {
                  fields: {
                    type: { stringValue: "tradicional" },
                    categoria: { stringValue: "pote" },
                    quantidade: { integerValue: 2 },
                    notes: { stringValue: "" },
                  },
                },
              },
            ],
          },
        },
        productItems: { arrayValue: { values: [] } },
        extraCharge: { integerValue: 0 },
        payments: { arrayValue: { values: [] } },
        checkedInAt: { nullValue: null },
        createdAt: { timestampValue: now },
        createdBy: { stringValue: "e2e-seed" },
        updatedAt: { timestampValue: now },
      },
    }),
  });
}

// Limpa TODOS os eventos do emulador (+ subcoleção reservas de cada), para que
// o evento semeado seja o único evento — logo o padrão — determinístico.
async function clearAllEventos(): Promise<void> {
  const list = await fetch(EVENTOS_BASE, {
    headers: { Authorization: "Bearer owner" },
  });
  if (!list.ok) return;
  const { documents } = (await list.json()) as {
    documents?: Array<{ name: string }>;
  };
  for (const ev of documents ?? []) {
    const reservas = await fetch(
      `${EMULATOR_FIRESTORE}/v1/${ev.name}/reservas`,
      {
        headers: { Authorization: "Bearer owner" },
      },
    );
    if (reservas.ok) {
      const { documents: rdocs } = (await reservas.json()) as {
        documents?: Array<{ name: string }>;
      };
      for (const r of rdocs ?? []) {
        await fetch(`${EMULATOR_FIRESTORE}/v1/${r.name}`, {
          method: "DELETE",
          headers: { Authorization: "Bearer owner" },
        });
      }
    }
    await fetch(`${EMULATOR_FIRESTORE}/v1/${ev.name}`, {
      method: "DELETE",
      headers: { Authorization: "Bearer owner" },
    });
  }
}

// ─── Matriz de acesso ──────────────────────────────────────────────────────────

base.describe("folha-takeout — sem autenticação", () => {
  base.test("redireciona para /login", async ({ page }) => {
    await page.goto("/almoco/folha-takeout");
    await expect(page).toHaveURL(/\/login/);
  });
});

test.describe("folha-takeout — usuário sem role", () => {
  test.use({ role: "sem-role" });

  test("não acessa a folha — redireciona fora", async ({
    authedPage: page,
  }) => {
    await page.goto("/almoco/folha-takeout");
    await expect(page).not.toHaveURL(/\/almoco\/folha-takeout/);
  });
});

test.describe("folha-takeout — usuário gestao (admin)", () => {
  test.use({ role: "gestao" });

  test("acessa a folha", async ({ authedPage: page }) => {
    await page.goto("/almoco/folha-takeout");
    await expect(page).toHaveURL(/\/almoco\/folha-takeout/);
  });
});

// ─── Happy-path (almoco, com evento semeado) ────────────────────────────────────

test.describe("folha-takeout — fluxo almoco", () => {
  test.use({ role: "almoco" });

  test.beforeAll(async () => {
    await clearAllEventos();
    await seedEvento();
    await seedReserva();
  });

  test.afterAll(clearAllEventos);

  test("renderiza a folha (cabeçalho + Imprimir) sem AppBar", async ({
    authedPage: page,
  }) => {
    await page.goto("/almoco/folha-takeout");
    await expect(page).toHaveURL(/\/almoco\/folha-takeout/, { timeout: 10000 });

    // Cabeçalho da folha e colunas por tipo de prato.
    await expect(
      page.getByRole("heading", { name: "Folha de preparo de takeout" }),
    ).toBeVisible({ timeout: 10000 });
    await expect(
      page.getByRole("columnheader", { name: "Tradicional" }),
    ).toBeVisible();
    await expect(
      page.getByRole("columnheader", { name: "Simples" }),
    ).toBeVisible();
    await expect(
      page.getByRole("columnheader", { name: "Vegana" }),
    ).toBeVisible();

    // Totais por tipo inline no cabeçalho da coluna (2 potes de tradicional).
    await expect(
      page.getByRole("columnheader", { name: "Tradicional ×2" }),
    ).toBeVisible();

    // Botão Imprimir presente.
    await expect(page.getByRole("button", { name: "Imprimir" })).toBeVisible();

    // Sem AppBar: o botão "Sair" do AppBar não existe nesta página standalone.
    await expect(page.getByRole("button", { name: "Sair" })).toHaveCount(0);

    // A linha impressa mostra o nome/telefone da Pessoa vinculada (join no
    // backend via api.listReservas) — nunca o que estaria no documento cru
    // da reserva, já que name/contact não são persistidos ali (P11).
    const linha = page.getByRole("row", { name: new RegExp(SEED_PESSOA_NOME) });
    await expect(linha).toBeVisible({ timeout: 10000 });
    // A folha mostra o contato formatado (telefone-padrao-busca-final).
    await expect(linha).toContainText("+1 (514) 555-0199");
    // 2 potes de tradicional (categoria "pote", quantidade 2) → célula "2 só pote".
    await expect(linha).toContainText("2 só pote");
  });
});
