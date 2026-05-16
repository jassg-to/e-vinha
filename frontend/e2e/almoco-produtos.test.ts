import { test, expect } from "./fixtures/index.ts";
import { EMULATOR_FIRESTORE, PROJECT_ID } from "./users.ts";

/**
 * Smoke E2E do happy-path de gestão de produtos (feature almoco-produtos).
 *
 * Exercita: admin abre evento editável → adiciona bebida → produto aparece na lista.
 * Seletores escopad os dentro do container `[data-testid="produtos-manager"]`
 * para evitar colisão com os 3 inputs `inputmode="decimal"` da página do evento.
 *
 * Pré-requisito: `just all` rodando (emulators + api + dev).
 *
 * Idempotência: limpa subcoleção de produtos + doc do evento semeado antes/depois.
 * Subcoleções não são removidas em cascade pela REST do emulador — limpamos
 * produtos explicitamente antes de deletar o evento.
 */

const EVENTOS_BASE = `${EMULATOR_FIRESTORE}/v1/projects/${PROJECT_ID}/databases/(default)/documents/eventos`;
const SEED_EVENTO_ID = "e2e-produtos-smoke";

async function seedEvento(): Promise<void> {
  // Data 200 dias no futuro — sempre editável.
  const d = new Date();
  d.setDate(d.getDate() + 200);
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

async function clearEventoSemeado(): Promise<void> {
  // Limpa produtos da subcoleção primeiro (emulador não faz cascade).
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
  // Depois deleta o doc do evento.
  await fetch(`${EVENTOS_BASE}/${SEED_EVENTO_ID}`, {
    method: "DELETE",
    headers: { Authorization: "Bearer owner" },
  });
}

test.describe("almoço — gestão de produtos", () => {
  test.use({ role: "gestao" }); // gestao tem almoco:admin → pode criar produtos

  test.beforeAll(async () => {
    await clearEventoSemeado();
    await seedEvento();
  });

  test.afterAll(clearEventoSemeado);

  test("gestao adiciona bebida e vê na lista de produtos", async ({
    authedPage: page,
  }) => {
    // Abre a página de edição do evento semeado.
    await page.goto(`/almoco/eventos/${SEED_EVENTO_ID}`);

    // Aguarda o componente ProdutosManager carregar.
    const mgr = page.getByTestId("produtos-manager");
    await expect(mgr).toBeVisible();

    // Seleciona a categoria bebida (já é o default).
    await mgr.locator("select").selectOption("bebida");

    // Preenche nome.
    await mgr.locator('input[type="text"]').first().fill("Guaraná");

    // Preenche preço via inputmode="decimal" (dentro do manager).
    await mgr.locator('input[inputmode="decimal"]').fill("2.50");

    // "Ilimitado" já está marcado — remaining = -1 (não preenche quantidade).

    // Submete.
    await mgr.getByRole("button", { name: "Adicionar" }).click();

    // Produto deve aparecer na lista com o nome.
    await expect(mgr.getByText("Guaraná")).toBeVisible();
  });
});
