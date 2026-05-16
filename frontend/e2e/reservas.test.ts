import { test, expect } from "./fixtures/index.ts";
import { EMULATOR_FIRESTORE, PROJECT_ID } from "./users.ts";

/**
 * Smoke E2E do happy-path de reservas (feature reservas-modos).
 *
 * Exercita: role almoco abre lista vazia de um evento → cria reserva
 * (tradicional, adulto q=2 + tradicional, infantil q=1) → asserta que aparece na lista.
 *
 * Pré-requisito: `just all` rodando (emulators + api + dev).
 *
 * Idempotência: usa SEED_EVENTO_ID fixo; limpa subcoleção `reservas` +
 * doc do evento antes/depois (emulador não faz cascade em DELETE de doc).
 */

const EVENTOS_BASE = `${EMULATOR_FIRESTORE}/v1/projects/${PROJECT_ID}/databases/(default)/documents/eventos`;
const SEED_EVENTO_ID = "e2e-reservas-smoke";
const SEED_OVERRIDE_EVENTO_ID = "e2e-reservas-override";

async function seedEvento(): Promise<void> {
  const d = new Date();
  d.setDate(d.getDate() + 200);
  const date = d.toISOString().slice(0, 10);
  const now = new Date().toISOString();

  // precoAdulto=2500, precoInfantil=1000 (≠ 2500/2=1250 — prova que não é floor) (AD-028).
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
  // Limpa subcoleção de reservas primeiro (emulador não faz cascade em DELETE de doc).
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

/**
 * Seed do 2º evento para smoke de override: veganRemaining=0.
 * Garante que o 409 vem de "capacidade de vegana insuficiente".
 */
async function seedEventoOverride(): Promise<void> {
  const d = new Date();
  d.setDate(d.getDate() + 200);
  const date = d.toISOString().slice(0, 10);
  const now = new Date().toISOString();

  await fetch(
    `${EVENTOS_BASE}/${SEED_OVERRIDE_EVENTO_ID}?updateMask.fieldPaths=date&updateMask.fieldPaths=precoAdulto&updateMask.fieldPaths=precoInfantil&updateMask.fieldPaths=precoPote&updateMask.fieldPaths=precoTakeoutCompleto&updateMask.fieldPaths=meatCapacity&updateMask.fieldPaths=veganCapacity&updateMask.fieldPaths=meatRemaining&updateMask.fieldPaths=veganRemaining&updateMask.fieldPaths=createdAt&updateMask.fieldPaths=createdBy&updateMask.fieldPaths=updatedAt`,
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
          // veganRemaining=0: esgotado → 409 de capacidade vegana ao criar item vegana
          veganRemaining: { integerValue: 0 },
          createdAt: { timestampValue: now },
          createdBy: { stringValue: "e2e-seed" },
          updatedAt: { timestampValue: now },
        },
      }),
    },
  );
}

async function clearEventoOverride(): Promise<void> {
  // Limpa subcoleção de reservas primeiro (emulador não faz cascade em DELETE de doc).
  const reservasUrl = `${EVENTOS_BASE}/${SEED_OVERRIDE_EVENTO_ID}/reservas`;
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
  await fetch(`${EVENTOS_BASE}/${SEED_OVERRIDE_EVENTO_ID}`, {
    method: "DELETE",
    headers: { Authorization: "Bearer owner" },
  });
}

test.describe("almoço — fluxo de reservas", () => {
  test.use({ role: "almoco" });

  test.beforeAll(async () => {
    await clearEventoSemeado();
    await seedEvento();
  });

  test.afterAll(clearEventoSemeado);

  test("almoco cria reserva e vê na lista", async ({ authedPage: page }) => {
    // Lista começa vazia.
    await page.goto(`/almoco/eventos/${SEED_EVENTO_ID}/reservas`);
    await expect(page.getByText("Nenhuma reserva ainda.")).toBeVisible();

    // Vagas restantes aparecem no header (seed: meatRemaining=90, veganRemaining=10).
    // Escopadas ao container .vagas — "Vegana" também é option do seletor de tipo no /novo.
    const vagasLista = page.locator(".vagas").first();
    await expect(vagasLista).toContainText("Carne");
    await expect(vagasLista).toContainText("90");
    await expect(vagasLista).toContainText("Vegana");
    await expect(vagasLista).toContainText("10");

    // Vai ao formulário de criação.
    await page.getByRole("button", { name: "Nova reserva" }).click();
    await expect(page).toHaveURL(/\/reservas\/novo\/?$/);

    // Vagas também aparecem no topo do form de nova reserva.
    const vagasForm = page.locator(".vagas").first();
    await expect(vagasForm).toContainText("Carne");
    await expect(vagasForm).toContainText("Vegana");

    // Preenche nome (primeiro input[type="text"] da página).
    await page.locator('input[type="text"]').first().fill("João E2E");

    // Item 1: categoria=adulto (já selecionado por default), quantidade=2.
    await page
      .locator('.item-row select[name="categoria"]')
      .first()
      .selectOption("adulto");
    await page.locator('.item-row input[name="quantidade"]').first().fill("2");

    // Adiciona segundo item: categoria=infantil, quantidade=1.
    await page.getByRole("button", { name: "+ Adicionar prato" }).click();
    await page
      .locator('.item-row select[name="categoria"]')
      .nth(1)
      .selectOption("infantil");
    await page.locator('.item-row input[name="quantidade"]').nth(1).fill("1");

    // Submete.
    await page.getByRole("button", { name: "Criar reserva" }).click();

    // Sucesso → redireciona para lista de reservas do evento.
    await expect(page).toHaveURL(/\/reservas\/?$/);

    // Reserva aparece na lista com nome e resumo dos itens (ambos os itens persistidos).
    await expect(page.getByText("João E2E")).toBeVisible();
    // Tipo default agora é "simples" (bug G2-6); o teste não seleciona tipo.
    await expect(page.getByText(/2× simples \(adulto\)/)).toBeVisible();
    await expect(page.getByText(/1× simples \(infantil\)/)).toBeVisible();
  });

  test("reserva infantil: A pagar reflete precoInfantil configurado (não floor)", async ({
    authedPage: page,
  }) => {
    // Cria reserva com 1 item infantil (qtde 1).
    // precoInfantil=1000 → A pagar = $10.00 (não $12.50 = floor antigo). AD-028.
    await page.goto(`/almoco/eventos/${SEED_EVENTO_ID}/reservas`);
    await page.getByRole("button", { name: "Nova reserva" }).click();
    await expect(page).toHaveURL(/\/reservas\/novo\/?$/);

    await page.locator('input[type="text"]').first().fill("Infantil E2E");

    // Único item: categoria=infantil, quantidade=1.
    await page
      .locator('.item-row select[name="categoria"]')
      .first()
      .selectOption("infantil");
    await page.locator('.item-row input[name="quantidade"]').first().fill("1");

    await page.getByRole("button", { name: "Criar reserva" }).click();

    // Sucesso → redireciona para lista de reservas.
    await expect(page).toHaveURL(/\/reservas\/?$/);

    // A reserva cai em estado "devendo" e a lista exibe "A pagar: $10.00".
    // $10.00 = precoInfantil 1000 centavos ≠ $12.50 = floor(precoAdulto/2). AD-028.
    await expect(page.getByText("Infantil E2E")).toBeVisible();
    await expect(page.getByText(/A pagar: \$10\.00/)).toBeVisible();
  });

  test("lista mostra Cancelar reserva e Registrar pagamento, sem Check-in nem Dividir", async ({
    authedPage: page,
  }) => {
    // Criar reserva para garantir que a lista não está vazia neste teste isolado.
    await page.goto(`/almoco/eventos/${SEED_EVENTO_ID}/reservas/novo`);
    await page.locator('input[type="text"]').first().fill("Visibilidade E2E");
    await page.getByRole("button", { name: "Criar reserva" }).click();
    await expect(page).toHaveURL(/\/reservas\/?$/);

    // Asserir que "Check-in" e "Dividir" foram removidos da lista.
    await expect(
      page.getByRole("button", { name: /Check-in/ }),
    ).not.toBeVisible();
    await expect(
      page.getByRole("button", { name: "Dividir" }),
    ).not.toBeVisible();

    // Asserir que "Cancelar reserva" e "Registrar pagamento" estão presentes.
    await expect(
      page.getByRole("button", { name: "Cancelar reserva" }).first(),
    ).toBeVisible();
    await expect(
      page.getByRole("button", { name: "Registrar pagamento" }).first(),
    ).toBeVisible();
  });

  test("cancelar reserva na lista com confirmação inline → reserva some", async ({
    authedPage: page,
  }) => {
    // Criar reserva para cancelar neste teste.
    await page.goto(`/almoco/eventos/${SEED_EVENTO_ID}/reservas/novo`);
    await page.locator('input[type="text"]').first().fill("Cancelar E2E");
    await page.getByRole("button", { name: "Criar reserva" }).click();
    await expect(page).toHaveURL(/\/reservas\/?$/);

    // Localizar o item pelo nome e acionar cancelamento.
    const item = page.locator("li.item").filter({ hasText: "Cancelar E2E" });
    await item.getByRole("button", { name: "Cancelar reserva" }).click();

    // Confirmação inline aparece dentro do mesmo item.
    await expect(
      item.getByRole("button", { name: "Confirmar cancelamento" }),
    ).toBeVisible();

    // Confirmar cancelamento.
    await item.getByRole("button", { name: "Confirmar cancelamento" }).click();

    // Reserva é removida da lista. Escopar ao <li> e usar toHaveCount(0):
    // "Cancelar E2E" casa 2 nós enquanto o card de confirmação está aberto
    // (span.item-nome + <strong> do card) → getByText global dispararia strict
    // mode violation sem retry. toHaveCount(0) no <li> espera a remoção limpa.
    await expect(item).toHaveCount(0);
  });

  test("cancelar ressincroniza os totais de Carne no topo sem reload (bug G2-1)", async ({
    authedPage: page,
  }) => {
    const carneValor = () =>
      page
        .locator(".vagas .chip")
        .filter({ hasText: "Carne" })
        .locator(".valor");

    await page.goto(`/almoco/eventos/${SEED_EVENTO_ID}/reservas`);
    await expect(carneValor()).toBeVisible();
    const carne0 = ((await carneValor().textContent()) ?? "").trim();

    // Criar reserva (1 prato adulto, tipo default) → consome capacidade de carne.
    await page.goto(`/almoco/eventos/${SEED_EVENTO_ID}/reservas/novo`);
    await page.locator('input[type="text"]').first().fill("Totais E2E");
    await page.getByRole("button", { name: "Criar reserva" }).click();
    await expect(page).toHaveURL(/\/reservas\/?$/);

    // Lista recarregada (mount) mostra o total de Carne decrementado.
    await expect(carneValor()).not.toHaveText(carne0);

    // Cancelar a reserva — os totais devem voltar SEM reload (refetch pontual).
    const item = page.locator("li.item").filter({ hasText: "Totais E2E" });
    await item.getByRole("button", { name: "Cancelar reserva" }).click();
    await item.getByRole("button", { name: "Confirmar cancelamento" }).click();
    await expect(item).toHaveCount(0);

    // Asserção do bug: total de Carne voltou ao valor original, sem refresh manual.
    await expect(carneValor()).toHaveText(carne0);
  });

  // Override smoke: evento separado com veganRemaining=0 para disparar 409 determinístico.
  test.describe("override: 409 com confirmação e forçar", () => {
    test.beforeAll(async () => {
      await clearEventoOverride();
      await seedEventoOverride();
    });

    test.afterAll(clearEventoOverride);

    test("criar reserva vegana com capacidade esgotada: 409 → confirmação → forçar → sucesso", async ({
      authedPage: page,
    }) => {
      await page.goto(
        `/almoco/eventos/${SEED_OVERRIDE_EVENTO_ID}/reservas/novo`,
      );
      await page.locator('input[type="text"]').first().fill("Override E2E");

      // Selecionar tipo vegana: primeiro select em .item-row (sem name, antes de select[name="categoria"])
      await page.locator(".item-row select").first().selectOption("vegana");

      // Submeter — backend retorna 409 "capacidade de vegana insuficiente"
      await page.getByRole("button", { name: "Criar reserva" }).click();

      // Confirmação de override aparece com o motivo exato do backend
      await expect(
        page.getByText("capacidade de vegana insuficiente"),
      ).toBeVisible();
      await expect(
        page.getByRole("button", { name: "Forçar mesmo assim" }),
      ).toBeVisible();

      // Confirmar override → re-envia com force=true
      await page.getByRole("button", { name: "Forçar mesmo assim" }).click();

      // Sucesso → redireciona para lista; reserva aparece
      await expect(page).toHaveURL(/\/reservas\/?$/);
      await expect(page.getByText("Override E2E")).toBeVisible();
    });
  });
});
