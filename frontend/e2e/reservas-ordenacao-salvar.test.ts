import { test, expect } from "./fixtures/index.ts";
import { EMULATOR_FIRESTORE, PROJECT_ID } from "./users.ts";
import { seedPessoa } from "./global-setup.ts";

/**
 * Smoke E2E — ordenação da lista de reservas e Salvar/Descartar na edição
 * (spec reservas-ordenacao-salvar; BR-ALM-RSV-029/030).
 *
 * Pré-requisito: `just all` rodando (emulators + api + dev).
 * Seed (REST Bearer owner, ids `e2e-ordenacao-*`) refeito em beforeEach: os
 * cenários 3–6 mutam/dependem do estado. Sem addInitScript para limpar o
 * localStorage (apagaria a escolha no reload do cenário 2); cada teste ganha
 * um contexto novo da fixture authedPage.
 */

const BASE = `${EMULATOR_FIRESTORE}/v1/projects/${PROJECT_ID}/databases/(default)/documents`;
const EVENTO_ID = "e2e-ordenacao-evento";
const H = { Authorization: "Bearer owner", "Content-Type": "application/json" };

// updatedAt sempre no passado (agora −3h/−2h/−1h): o PATCH do cenário 6 grava
// "agora", que tem de ser mais novo que o da Carla.
const HORA = 3600_000;
const RESERVAS = [
  {
    id: "e2e-ordenacao-carla",
    pessoa: "e2e-ordenacao-p-carla",
    nome: "Carla E2E Ord",
    ago: 1,
  },
  {
    id: "e2e-ordenacao-ana",
    pessoa: "e2e-ordenacao-p-ana",
    nome: "Ana E2E Ord",
    ago: 2,
  },
  {
    id: "e2e-ordenacao-bruno",
    pessoa: "e2e-ordenacao-p-bruno",
    nome: "Bruno E2E Ord",
    ago: 3,
  },
];

async function limpar(): Promise<void> {
  for (const r of RESERVAS) {
    await fetch(`${BASE}/eventos/${EVENTO_ID}/reservas/${r.id}`, {
      method: "DELETE",
      headers: H,
    });
    await fetch(`${BASE}/pessoas/${r.pessoa}`, {
      method: "DELETE",
      headers: H,
    });
  }
  await fetch(`${BASE}/eventos/${EVENTO_ID}`, { method: "DELETE", headers: H });
}

async function seed(): Promise<void> {
  await limpar();
  const d = new Date();
  d.setDate(d.getDate() + 7);
  const date = d.toISOString().slice(0, 10);
  const now = new Date().toISOString();
  const mask = (campos: string[]) =>
    campos.map((c) => `updateMask.fieldPaths=${c}`).join("&");

  await fetch(
    `${BASE}/eventos/${EVENTO_ID}?${mask([
      "date",
      "precoAdulto",
      "precoInfantil",
      "precoPote",
      "precoTakeoutCompleto",
      "meatCapacity",
      "veganCapacity",
      "meatRemaining",
      "veganRemaining",
      "createdAt",
      "createdBy",
      "updatedAt",
    ])}`,
    {
      method: "PATCH",
      headers: H,
      body: JSON.stringify({
        fields: {
          date: { stringValue: date },
          precoAdulto: { integerValue: 2500 },
          precoInfantil: { integerValue: 1000 },
          precoPote: { integerValue: 1500 },
          precoTakeoutCompleto: { integerValue: 2300 },
          meatCapacity: { integerValue: 90 },
          veganCapacity: { integerValue: 10 },
          meatRemaining: { integerValue: 80 },
          veganRemaining: { integerValue: 10 },
          createdAt: { timestampValue: now },
          createdBy: { stringValue: "e2e-seed" },
          updatedAt: { timestampValue: now },
        },
      }),
    },
  );

  for (const r of RESERVAS) {
    await seedPessoa(r.pessoa, r.nome, "");
    const ts = new Date(Date.now() - r.ago * HORA).toISOString();
    await fetch(
      `${BASE}/eventos/${EVENTO_ID}/reservas/${r.id}?${mask([
        "pessoaId",
        "items",
        "productItems",
        "extraCharge",
        "payments",
        "checkedInAt",
        "createdAt",
        "createdBy",
        "updatedAt",
      ])}`,
      {
        method: "PATCH",
        headers: H,
        body: JSON.stringify({
          fields: {
            pessoaId: { stringValue: r.pessoa },
            items: {
              arrayValue: {
                values: [
                  {
                    mapValue: {
                      fields: {
                        type: { stringValue: "tradicional" },
                        categoria: { stringValue: "adulto" },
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
            createdAt: { timestampValue: ts },
            createdBy: { stringValue: "e2e-seed" },
            updatedAt: { timestampValue: ts },
          },
        }),
      },
    );
  }
}

const LISTA = `/almoco/eventos/${EVENTO_ID}/reservas`;

async function nomesNaLista(page: import("@playwright/test").Page) {
  return page.locator("button.item-btn .nome").allTextContents();
}

test.describe("almoço — ordenação e Salvar/Descartar das reservas", () => {
  test.use({ role: "almoco" });

  test.beforeEach(seed);
  test.afterAll(limpar);

  const topo = (page: import("@playwright/test").Page, nome: string) =>
    page
      .locator("header.page-header")
      .getByRole("button", { name: nome, exact: true });
  const pe = (page: import("@playwright/test").Page, nome: string) =>
    page.locator("form").getByRole("button", { name: nome, exact: true });

  async function abrirPeloCard(
    page: import("@playwright/test").Page,
    nome: string,
  ) {
    await page.goto(LISTA);
    await page.locator("button.item-btn", { hasText: nome }).click();
    await expect(page).toHaveURL(/\/reservas\/e2e-ordenacao-/);
    await expect(pe(page, "Salvar")).toBeVisible();
  }

  test("1. padrão: Última atualização e carimbo", async ({
    authedPage: page,
  }) => {
    await page.goto(LISTA);
    await expect(page.locator("button.item-btn").first()).toBeVisible();
    await expect
      .poll(() => nomesNaLista(page))
      .toEqual(["Carla E2E Ord", "Ana E2E Ord", "Bruno E2E Ord"]);
    await expect(
      page.getByRole("button", { name: "Última atualização" }),
    ).toHaveAttribute("aria-pressed", "true");
    await expect(page.getByText(/Atualizada \d\d\/\d\d \d\d:\d\d/)).toHaveCount(
      3,
    );
  });

  test("2. Nome (A–Z) e persistência após reload", async ({
    authedPage: page,
  }) => {
    await page.goto(LISTA);
    await page.getByRole("button", { name: "Nome (A–Z)" }).click();
    await expect
      .poll(() => nomesNaLista(page))
      .toEqual(["Ana E2E Ord", "Bruno E2E Ord", "Carla E2E Ord"]);
    await expect(page.getByText(/Atualizada /)).toHaveCount(0);

    await page.reload();
    await expect(
      page.getByRole("button", { name: "Nome (A–Z)" }),
    ).toHaveAttribute("aria-pressed", "true");
    await expect
      .poll(() => nomesNaLista(page))
      .toEqual(["Ana E2E Ord", "Bruno E2E Ord", "Carla E2E Ord"]);
  });

  test("3. Descartar sujo: confirma, continua editando, descarta", async ({
    authedPage: page,
  }) => {
    await abrirPeloCard(page, "Bruno");
    await page
      .getByRole("button", { name: /^Adicionar um/ })
      .first()
      .click();
    const qtd = page.locator(".step-n").first();
    await expect(qtd).toHaveText("3");

    // Alvo de toque ≥44px nas ações do topo (Analyst §Regras, E1 da eval).
    for (const nome of ["Salvar", "Descartar"]) {
      const caixa = await topo(page, nome).boundingBox();
      expect(caixa?.height ?? 0).toBeGreaterThanOrEqual(44);
    }

    await topo(page, "Descartar").click();
    const dialogo = page.getByRole("alertdialog");
    await expect(dialogo).toContainText("Descartar alterações?");
    await dialogo.getByRole("button", { name: "Continuar editando" }).click();
    await expect(dialogo).toBeHidden();
    await expect(page).toHaveURL(/\/reservas\/e2e-ordenacao-bruno/);
    await expect(qtd).toHaveText("3");

    await topo(page, "Descartar").click();
    await page
      .getByRole("alertdialog")
      .getByRole("button", { name: "Descartar", exact: true })
      .click();
    await expect(page).toHaveURL(/\/reservas\/?$/);

    await page.locator("button.item-btn", { hasText: "Bruno" }).click();
    await expect(page.locator(".step-n").first()).toHaveText("2");
  });

  test("4. voltar do navegador sujo pergunta e descarta", async ({
    authedPage: page,
  }) => {
    await abrirPeloCard(page, "Ana");
    await page
      .getByRole("button", { name: /^Adicionar um/ })
      .first()
      .click();
    await page.goBack();
    const dialogo = page.getByRole("alertdialog");
    await expect(dialogo).toContainText("Descartar alterações?");
    await expect(page).toHaveURL(/\/reservas\/e2e-ordenacao-ana/);
    await dialogo
      .getByRole("button", { name: "Descartar", exact: true })
      .click();
    await expect(page).toHaveURL(/\/reservas\/?$/);
  });

  test("5. Descartar e Salvar sem mudança não gravam", async ({
    authedPage: page,
  }) => {
    await abrirPeloCard(page, "Bruno");
    await pe(page, "Descartar").click();
    await expect(page).toHaveURL(/\/reservas\/?$/);
    await expect(page.getByRole("alertdialog")).toHaveCount(0);

    await page.locator("button.item-btn", { hasText: "Bruno" }).click();
    await expect(pe(page, "Salvar")).toBeVisible();
    await topo(page, "Salvar").click();
    await expect(page).toHaveURL(/\/reservas\/?$/);
    await expect
      .poll(() => nomesNaLista(page))
      .toEqual(["Carla E2E Ord", "Ana E2E Ord", "Bruno E2E Ord"]);
  });

  test("6. Salvar com mudança sobe a reserva ao topo", async ({
    authedPage: page,
  }) => {
    await abrirPeloCard(page, "Bruno");
    await page
      .getByRole("button", { name: /^Adicionar um/ })
      .first()
      .click();
    await topo(page, "Salvar").click();
    await expect(page).toHaveURL(/\/reservas\/?$/);
    await expect
      .poll(() => nomesNaLista(page))
      .toEqual(["Bruno E2E Ord", "Carla E2E Ord", "Ana E2E Ord"]);
  });
});
