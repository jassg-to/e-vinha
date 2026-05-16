import { test, expect } from "./fixtures/index.ts";
import { EMULATOR_FIRESTORE, PROJECT_ID } from "./users.ts";

/**
 * Smoke E2E de edição inline + menu de produtos 1-clique (feature caixa-produtos-inline).
 *
 * Exercita: (1) editar reserva inline via botão "Editar" → menu 1-clique de produto
 * → Salvar → snapshot reflete; (2) exclusividade dirty: edição suja recusa abrir
 * outra linha; (3) menu 1-clique na criação de reserva no Reservador.
 *
 * Pré-requisito: `just all` rodando (emulators + api + dev).
 *
 * Seed: clearAllEventos (L-003, determinismo do próximo evento) + clearProdutos do
 * eventoId semeado (R2-B4 — clearAllEventos não faz cascade em subcoleção produtos).
 */

const EVENTOS_BASE = `${EMULATOR_FIRESTORE}/v1/projects/${PROJECT_ID}/databases/(default)/documents/eventos`;
const SEED_EVENTO_ID = "e2e-caixa-inline-smoke";
const SEED_RESERVA_ID = "e2e-caixa-inline-reserva";
const SEED_RESERVA_2_ID = "e2e-caixa-inline-reserva-2";
const SEED_PRODUTO_ID = "e2e-caixa-inline-produto";

const PRODUTO_PRICE = 500; // $5.00 CAD

async function seedEvento(): Promise<void> {
  const d = new Date();
  d.setDate(d.getDate() + 7); // próxima semana — dentro da janela ativa
  const date = d.toISOString().slice(0, 10);
  const now = new Date().toISOString();

  await fetch(
    `${EVENTOS_BASE}/${SEED_EVENTO_ID}?updateMask.fieldPaths=date` +
      `&updateMask.fieldPaths=precoAdulto&updateMask.fieldPaths=precoInfantil` +
      `&updateMask.fieldPaths=precoPote&updateMask.fieldPaths=precoTakeoutCompleto` +
      `&updateMask.fieldPaths=meatCapacity&updateMask.fieldPaths=veganCapacity` +
      `&updateMask.fieldPaths=meatRemaining&updateMask.fieldPaths=veganRemaining` +
      `&updateMask.fieldPaths=createdAt` +
      `&updateMask.fieldPaths=createdBy&updateMask.fieldPaths=updatedAt`,
    {
      method: "PATCH",
      headers: {
        Authorization: "Bearer owner",
        "Content-Type": "application/json",
      },
      body: JSON.stringify({
        fields: {
          date: { stringValue: date },
          precoAdulto: { integerValue: 2500 }, // $25.00 — 1 adulto → aPagar = $25.00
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

async function seedReserva(
  reservaId: string,
  name: string,
  now: string,
): Promise<void> {
  const url =
    `${EVENTOS_BASE}/${SEED_EVENTO_ID}/reservas/${reservaId}` +
    `?updateMask.fieldPaths=name&updateMask.fieldPaths=contact` +
    `&updateMask.fieldPaths=items&updateMask.fieldPaths=productItems` +
    `&updateMask.fieldPaths=extraCharge&updateMask.fieldPaths=payments` +
    `&updateMask.fieldPaths=checkedInAt&updateMask.fieldPaths=createdAt` +
    `&updateMask.fieldPaths=createdBy&updateMask.fieldPaths=updatedAt`;
  await fetch(url, {
    method: "PATCH",
    headers: {
      Authorization: "Bearer owner",
      "Content-Type": "application/json",
    },
    body: JSON.stringify({
      fields: {
        name: { stringValue: name },
        contact: { stringValue: "" },
        items: {
          arrayValue: {
            values: [
              {
                mapValue: {
                  fields: {
                    type: { stringValue: "tradicional" },
                    categoria: { stringValue: "adulto" },
                    quantidade: { integerValue: 1 },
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

async function seedProduto(): Promise<void> {
  const now = new Date().toISOString();
  await fetch(
    `${EVENTOS_BASE}/${SEED_EVENTO_ID}/produtos/${SEED_PRODUTO_ID}` +
      `?updateMask.fieldPaths=name&updateMask.fieldPaths=category` +
      `&updateMask.fieldPaths=price&updateMask.fieldPaths=remaining` +
      `&updateMask.fieldPaths=createdAt&updateMask.fieldPaths=createdBy` +
      `&updateMask.fieldPaths=updatedAt`,
    {
      method: "PATCH",
      headers: {
        Authorization: "Bearer owner",
        "Content-Type": "application/json",
      },
      body: JSON.stringify({
        fields: {
          name: { stringValue: "Pudim E2E" },
          category: { stringValue: "sobremesa" },
          price: { integerValue: PRODUTO_PRICE },
          remaining: { integerValue: -1 }, // ilimitado
          createdAt: { timestampValue: now },
          createdBy: { stringValue: "e2e-seed" },
          updatedAt: { timestampValue: now },
        },
      }),
    },
  );
}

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
      { headers: { Authorization: "Bearer owner" } },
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

// R2-B4: clearAllEventos não faz cascade em subcoleção produtos — limpar explicitamente.
async function clearProdutos(eventoId: string): Promise<void> {
  const list = await fetch(`${EVENTOS_BASE}/${eventoId}/produtos`, {
    headers: { Authorization: "Bearer owner" },
  });
  if (!list.ok) return;
  const { documents } = (await list.json()) as {
    documents?: Array<{ name: string }>;
  };
  for (const doc of documents ?? []) {
    await fetch(`${EMULATOR_FIRESTORE}/v1/${doc.name}`, {
      method: "DELETE",
      headers: { Authorization: "Bearer owner" },
    });
  }
}

async function clearEventoSemeado(): Promise<void> {
  await clearProdutos(SEED_EVENTO_ID);
  const reservasUrl = `${EVENTOS_BASE}/${SEED_EVENTO_ID}/reservas`;
  const list = await fetch(reservasUrl, {
    headers: { Authorization: "Bearer owner" },
  });
  if (list.ok) {
    const { documents } = (await list.json()) as {
      documents?: Array<{ name: string }>;
    };
    for (const doc of documents ?? []) {
      await fetch(`${EMULATOR_FIRESTORE}/v1/${doc.name}`, {
        method: "DELETE",
        headers: { Authorization: "Bearer owner" },
      });
    }
  }
  await fetch(`${EVENTOS_BASE}/${SEED_EVENTO_ID}`, {
    method: "DELETE",
    headers: { Authorization: "Bearer owner" },
  });
}

test.describe("almoço — edição inline e menu de produtos", () => {
  test.use({ role: "almoco" });

  test.beforeAll(async () => {
    const now = new Date().toISOString();
    // L-003: clearAllEventos garante que o evento semeado seja o único
    // ("próximo evento" determinístico — Caixa usa o mais próximo da data atual).
    await clearAllEventos();
    // R2-B4: clearAllEventos não faz cascade em produtos — limpar explicitamente.
    await clearProdutos(SEED_EVENTO_ID);
    await seedEvento();
    await seedReserva(SEED_RESERVA_ID, "Inline E2E", now);
    await seedReserva(SEED_RESERVA_2_ID, "Exclusividade E2E", now);
    await seedProduto();
  });

  test.afterAll(clearEventoSemeado);

  test("edição inline + menu 1-clique + Salvar reflete no snapshot", async ({
    authedPage: page,
  }) => {
    await page.goto("/almoco/caixa");
    // Aguarda snapshot vivo antes de interagir (W4 / CriticReview caixa-tabela)
    await expect(page.getByText("Inline E2E")).toBeVisible({ timeout: 10000 });

    // Abre editor inline da reserva semeada
    const row1 = page.getByRole("row").filter({ hasText: "Inline E2E" });
    await row1.getByRole("button", { name: "Editar reserva" }).click();

    // Botão do produto aparece no menu 1-clique
    const produtoBtn = page.getByRole("button", {
      name: "Adicionar Pudim E2E",
    });
    await expect(produtoBtn).toBeVisible({ timeout: 5000 });

    // 1º clique → badge ×1; preview A pagar: $25.00 + $5.00 = $30.00
    await produtoBtn.click();
    await expect(page.getByText("×1")).toBeVisible({ timeout: 3000 });
    const edicaoTr = page.locator("tr.tr-edicao");
    await expect(edicaoTr.getByText("$30.00")).toBeVisible({ timeout: 3000 });

    // 2º clique → badge ×2; preview: $25.00 + $10.00 = $35.00
    await produtoBtn.click();
    await expect(page.getByText("×2")).toBeVisible({ timeout: 3000 });
    await expect(edicaoTr.getByText("$35.00")).toBeVisible({ timeout: 3000 });

    // Salvar
    await page.getByRole("button", { name: "Salvar", exact: true }).click();

    // Snapshot reflete: linha da tabela mostra $35.00 (sem reload)
    await expect(row1.getByText("$35.00")).toBeVisible({ timeout: 8000 });
  });

  test("exclusividade dirty: edição suja recusa abrir outra linha", async ({
    authedPage: page,
  }) => {
    await page.goto("/almoco/caixa");
    await expect(page.getByText("Inline E2E")).toBeVisible({ timeout: 10000 });
    await expect(page.getByText("Exclusividade E2E")).toBeVisible({
      timeout: 5000,
    });

    // Abre editor da primeira reserva
    const row1 = page.getByRole("row").filter({ hasText: "Inline E2E" });
    await row1.getByRole("button", { name: "Editar reserva" }).click();

    // Torna sujo: edita o nome (diff de valor = dirty independente de estado anterior)
    const nomeInput = page.locator("tr.tr-edicao input[type='text']").first();
    await expect(nomeInput).toBeVisible({ timeout: 5000 });
    await nomeInput.fill("Inline E2E Editado");

    // Tenta abrir editor de outra linha
    const row2 = page.getByRole("row").filter({ hasText: "Exclusividade E2E" });
    await row2.getByRole("button", { name: "Editar reserva" }).click();

    // Abertura recusada: o editor da primeira linha continua visível
    await expect(nomeInput).toBeVisible({ timeout: 3000 });
    await expect(nomeInput).toHaveValue("Inline E2E Editado");
  });

  test("menu 1-clique na criação de reserva (Reservador)", async ({
    authedPage: page,
  }) => {
    await page.goto(`/almoco/eventos/${SEED_EVENTO_ID}/reservas/novo`);

    // Preenche o nome (primeiro input texto da página)
    await page.locator('input[type="text"]').first().fill("Novo E2E Produto");

    // Menu 1-clique do produto — mesmo componente ReservaItemsEditor refatorado
    const produtoBtn = page.getByRole("button", {
      name: "Adicionar Pudim E2E",
    });
    await expect(produtoBtn).toBeVisible({ timeout: 5000 });
    await produtoBtn.click();
    await expect(page.getByText("×1")).toBeVisible({ timeout: 3000 });

    // Submete
    await page.getByRole("button", { name: "Criar reserva" }).click();

    // Redireciona para lista de reservas; reserva persiste com o produto
    await expect(page).toHaveURL(/\/reservas\/?$/, { timeout: 8000 });
    await expect(page.getByText("Novo E2E Produto")).toBeVisible({
      timeout: 8000,
    });
  });
});
