import { test, expect } from "./fixtures/index.ts";
import { EMULATOR_FIRESTORE, PROJECT_ID } from "./users.ts";

/**
 * Smoke E2E da gestão de produtos na cozinha (feature cozinha-produtos).
 *
 * Exercita:
 * (a) Happy-path de mutação: logado como almoco, em /almoco/cozinha →
 *     criar sobremesa → produto aparece na lista escopada em
 *     [data-testid="produtos-manager"].
 * (b) Realtime: com a cozinha aberta, mutar um produto semeado por fora
 *     via REST (Bearer owner) → lista reflete sem reload (prova a regra
 *     nova de firestore.rules + subscribeProdutos).
 *
 * Guard de acesso a /almoco/cozinha já coberto por cozinha.test.ts —
 * não duplicar aqui.
 *
 * Pré-requisito: `just all` rodando (emulators + api + dev).
 *
 * Isolação: clearAllEventos no beforeAll (L-003, padrão caixa-tabela.test.ts)
 * para garantir que o evento semeado seja o único — /almoco/cozinha seleciona
 * o evento date >= hoje mais próximo, então eventos pré-existentes podem
 * roubar a seleção. clearAllEventos adaptado de caixa.test.ts para também
 * varrer eventos/{id}/produtos antes de deletar o evento (W-B/R2 —
 * emulador não cascateia; produtos órfãos tornam o teste flaky entre runs).
 */

const EVENTOS_BASE = `${EMULATOR_FIRESTORE}/v1/projects/${PROJECT_ID}/databases/(default)/documents/eventos`;
const SEED_EVENTO_ID = "e2e-cozinha-produtos-smoke";
const SEED_PRODUTO_ID = "e2e-cozinha-produto-realtime";

// ─── Helpers de seed / limpeza ────────────────────────────────────────────────

async function seedEvento(): Promise<void> {
  const d = new Date();
  d.setDate(d.getDate() + 7); // próxima semana — date >= hoje, dentro da janela ativa
  const date = d.toISOString().slice(0, 10);
  const now = new Date().toISOString();

  await fetch(
    `${EVENTOS_BASE}/${SEED_EVENTO_ID}` +
      `?updateMask.fieldPaths=date&updateMask.fieldPaths=precoAdulto` +
      `&updateMask.fieldPaths=precoInfantil&updateMask.fieldPaths=precoPote` +
      `&updateMask.fieldPaths=precoTakeoutCompleto&updateMask.fieldPaths=meatCapacity` +
      `&updateMask.fieldPaths=veganCapacity&updateMask.fieldPaths=meatRemaining` +
      `&updateMask.fieldPaths=veganRemaining` +
      `&updateMask.fieldPaths=createdAt&updateMask.fieldPaths=createdBy&updateMask.fieldPaths=updatedAt`,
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

async function seedProduto(
  produtoId: string,
  remaining: number,
): Promise<void> {
  const now = new Date().toISOString();
  const url =
    `${EVENTOS_BASE}/${SEED_EVENTO_ID}/produtos/${produtoId}` +
    `?updateMask.fieldPaths=name&updateMask.fieldPaths=category` +
    `&updateMask.fieldPaths=price&updateMask.fieldPaths=remaining` +
    `&updateMask.fieldPaths=createdAt&updateMask.fieldPaths=createdBy&updateMask.fieldPaths=updatedAt`;

  await fetch(url, {
    method: "PATCH",
    headers: {
      Authorization: "Bearer owner",
      "Content-Type": "application/json",
    },
    body: JSON.stringify({
      fields: {
        name: { stringValue: "Produto Realtime" },
        category: { stringValue: "bebida" },
        price: { integerValue: 300 },
        remaining: { integerValue: remaining },
        createdAt: { timestampValue: now },
        createdBy: { stringValue: "e2e-seed" },
        updatedAt: { timestampValue: now },
      },
    }),
  });
}

async function patchProdutoRemaining(
  produtoId: string,
  remaining: number,
): Promise<void> {
  const now = new Date().toISOString();
  const url =
    `${EVENTOS_BASE}/${SEED_EVENTO_ID}/produtos/${produtoId}` +
    `?updateMask.fieldPaths=remaining&updateMask.fieldPaths=updatedAt`;

  await fetch(url, {
    method: "PATCH",
    headers: {
      Authorization: "Bearer owner",
      "Content-Type": "application/json",
    },
    body: JSON.stringify({
      fields: {
        remaining: { integerValue: remaining },
        updatedAt: { timestampValue: now },
      },
    }),
  });
}

// clearAllEventos adaptado de caixa.test.ts: também varre produtos de cada evento
// antes de deletar o doc (W-B/R2 — emulador não cascateia subcoleções).
async function clearAllEventos(): Promise<void> {
  const list = await fetch(EVENTOS_BASE, {
    headers: { Authorization: "Bearer owner" },
  });
  if (!list.ok) return;
  const { documents } = (await list.json()) as {
    documents?: Array<{ name: string }>;
  };
  for (const ev of documents ?? []) {
    // Limpa subcoleção de reservas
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
    // Limpa subcoleção de produtos (W-B/R2)
    const produtos = await fetch(
      `${EMULATOR_FIRESTORE}/v1/${ev.name}/produtos`,
      {
        headers: { Authorization: "Bearer owner" },
      },
    );
    if (produtos.ok) {
      const { documents: pdocs } = (await produtos.json()) as {
        documents?: Array<{ name: string }>;
      };
      for (const p of pdocs ?? []) {
        await fetch(`${EMULATOR_FIRESTORE}/v1/${p.name}`, {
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

async function clearEventoCozinha(): Promise<void> {
  // Subcoleção produtos primeiro (emulador não cascateia)
  const produtosUrl = `${EVENTOS_BASE}/${SEED_EVENTO_ID}/produtos`;
  const list = await fetch(produtosUrl, {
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

// ─── Testes ───────────────────────────────────────────────────────────────────

test.describe("cozinha — gestão de produtos", () => {
  test.use({ role: "almoco" });

  test.beforeAll(async () => {
    // L-003: limpar todos os eventos para que o semeado seja o único ("próximo").
    await clearAllEventos();
    await seedEvento();
  });

  test.afterAll(clearEventoCozinha);

  test("(a) criar sobremesa → aparece na lista", async ({
    authedPage: page,
  }) => {
    await page.goto("/almoco/cozinha");

    // Aguarda a página carregar com o evento semeado (ProdutosManager visível)
    const mgr = page.getByTestId("produtos-manager");
    await expect(mgr).toBeVisible({ timeout: 10000 });

    // Seleciona categoria sobremesa
    await mgr.locator("select").selectOption("sobremesa");

    // Preenche nome — inputs são type="text" (N1/R1)
    await mgr.locator('input[type="text"]').first().fill("Torta E2E");

    // Preenche preço via inputmode="decimal"
    await mgr.locator('input[inputmode="decimal"]').fill("4.50");

    // "Ilimitado" já marcado — remaining = -1 (não preenche quantidade)

    // Submete
    await mgr.getByRole("button", { name: "Adicionar" }).click();

    // Produto deve aparecer na lista dentro do manager
    await expect(mgr.getByText("Torta E2E")).toBeVisible({ timeout: 8000 });
  });

  test("(b) realtime — mutação externa reflete na lista sem reload", async ({
    authedPage: page,
  }) => {
    // Semeia produto com remaining=5
    await seedProduto(SEED_PRODUTO_ID, 5);

    await page.goto("/almoco/cozinha");

    const mgr = page.getByTestId("produtos-manager");
    await expect(mgr).toBeVisible({ timeout: 10000 });

    // Aguarda o produto semeado aparecer (onSnapshot ativo — W4/CriticReview)
    // "5 restantes" é o label para remaining=5 (N2/R1)
    await expect(mgr.getByText("5 restantes")).toBeVisible({ timeout: 10000 });

    // Muta por fora via REST (bypassa firestore.rules — intencional, Bearer owner)
    // Altera remaining de 5 → 0 → label deve mudar para "Esgotado" sem reload
    await patchProdutoRemaining(SEED_PRODUTO_ID, 0);

    // O onSnapshot deve propagar a mudança: "Esgotado" (N2/R1 — não "FECHADO")
    await expect(mgr.getByText("Esgotado")).toBeVisible({ timeout: 8000 });
    // "5 restantes" deve ter desaparecido
    await expect(mgr.getByText("5 restantes")).toBeHidden({ timeout: 5000 });
  });
});
