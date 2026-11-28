import { test, expect } from "./fixtures/index.ts";
import { EMULATOR_FIRESTORE, PROJECT_ID } from "./users.ts";
import { clearNonFixturePessoas } from "./global-setup.ts";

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
    await expect(page.getByText("Nenhuma reserva")).toBeVisible();

    // Vagas restantes aparecem no header (seed: meatRemaining=90, veganRemaining=10).
    // Escopadas ao container .vagas — "Vegana" também é linha da grade de pratos no /novo.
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

    // Preenche nome (primeiro input[type="text"] da página) e resolve o
    // vínculo — P11: pessoaId passou a ser obrigatório na criação.
    await page.locator('input[type="text"]').first().fill("João E2E");
    await page.getByRole("button", { name: 'Criar "João E2E"' }).click();

    // Item 1: o form nasce vazio (reservas-anotacao-vagas) — dois toques na
    // célula Simples Adulto da grade dão quantidade 2.
    await page
      .getByRole("button", { name: "Adicionar Simples Adulto" })
      .click();
    await page
      .getByRole("button", { name: "Adicionar Simples Adulto" })
      .click();

    // Item 2: 1 Simples Infantil (um toque na célula correspondente).
    await page
      .getByRole("button", { name: "Adicionar Simples Infantil" })
      .click();

    // Submete.
    await page.getByRole("button", { name: "Criar reserva" }).click();

    // Sucesso → redireciona para lista de reservas do evento.
    await expect(page).toHaveURL(/\/reservas\/?$/);

    // Reserva aparece na lista com nome e resumo (ReservaCard: "N itens · $X.XX").
    // 2 adultos ($25) + 1 infantil ($10) = 3 itens, $60.00 total.
    await expect(page.getByText("João E2E", { exact: true })).toBeVisible();
    // ReservaCard mostra "N itens" (não breakdown por tipo); G2-6 coberto por ReservaItemsEditor.test.ts.
    await expect(page.getByText("3 itens")).toBeVisible();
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
    await page.getByRole("button", { name: 'Criar "Infantil E2E"' }).click();

    // Único item infantil: o form nasce vazio, então basta adicionar 1 Simples Infantil.
    await page
      .getByRole("button", { name: "Adicionar Simples Infantil" })
      .click();

    await page.getByRole("button", { name: "Criar reserva" }).click();

    // Sucesso → redireciona para lista de reservas.
    await expect(page).toHaveURL(/\/reservas\/?$/);

    // A reserva cai em estado "devendo" e a lista exibe "A pagar: $10.00".
    // $10.00 = precoInfantil 1000 centavos ≠ $12.50 = floor(precoAdulto/2). AD-028.
    await expect(page.getByText("Infantil E2E", { exact: true })).toBeVisible();
    await expect(page.getByText(/A pagar: \$10\.00/)).toBeVisible();
  });

  test("lista mostra Cancelar reserva e Registrar pagamento, sem Check-in nem Dividir", async ({
    authedPage: page,
  }) => {
    // Criar reserva para garantir que a lista não está vazia neste teste isolado.
    await page.goto(`/almoco/eventos/${SEED_EVENTO_ID}/reservas/novo`);
    await page.locator('input[type="text"]').first().fill("Visibilidade E2E");
    await page
      .getByRole("button", { name: 'Criar "Visibilidade E2E"' })
      .click();
    await page
      .getByRole("button", { name: "Adicionar Simples Adulto" })
      .click();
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
    await page.getByRole("button", { name: 'Criar "Cancelar E2E"' }).click();
    await page
      .getByRole("button", { name: "Adicionar Simples Adulto" })
      .click();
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
    await page.getByRole("button", { name: 'Criar "Totais E2E"' }).click();
    await page
      .getByRole("button", { name: "Adicionar Simples Adulto" })
      .click();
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
      await page.getByRole("button", { name: 'Criar "Override E2E"' }).click();

      // Vegana: o form nasce vazio, então basta tocar na célula Vegana Adulto.
      await page
        .getByRole("button", { name: "Adicionar Vegana Adulto" })
        .click();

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
      await expect(
        page.getByText("Override E2E", { exact: true }),
      ).toBeVisible();
    });
  });

  // Smoke do vínculo com o catálogo de Pessoas (catalogo-pessoas-almoco):
  // criar reserva selecionando/criando uma Pessoa no PessoaPicker → submit ok.
  // Exercita o gate requireCatalogo ampliado (Step 5) com o role "almoco".
  test.describe("catalogo-pessoas-almoco: vínculo via PessoaPicker", () => {
    const PESSOAS_URL = `${EMULATOR_FIRESTORE}/v1/projects/${PROJECT_ID}/databases/(default)/documents/pessoas`;

    // clearNonFixturePessoas (não um clear cego): este describe herda
    // `role: "almoco"` do describe pai (linha 141) — apagar a coleção
    // inteira orfanizaria `users/{uid}.pessoaId` do próprio fixture user
    // "almoco" usado nos testes abaixo (P5/D1).
    async function clearPessoas(): Promise<void> {
      await clearNonFixturePessoas(PESSOAS_URL);
    }

    test.beforeAll(clearPessoas);
    test.afterAll(clearPessoas);

    test("cria Pessoa nova via PessoaPicker e vincula à reserva", async ({
      authedPage: page,
    }) => {
      await page.goto(`/almoco/eventos/${SEED_EVENTO_ID}/reservas/novo`);

      // 1º/2º inputs de texto do form são nome/telefone do PessoaPicker
      // (a substituição do TextField livre pelo picker é o que esta feature muda).
      await page.locator('input[type="text"]').first().fill("Catálogo E2E");

      // Sem match no catálogo (coleção limpa) → aparece "Criar" do picker.
      // Nome exato (não /^Criar/): a página também tem o botão "Criar reserva".
      const criar = page.getByRole("button", { name: 'Criar "Catálogo E2E"' });
      await expect(criar).toBeVisible();
      await criar.click();
      await expect(page.getByText("Vinculado ao catálogo")).toBeVisible();

      // Submete com 1 Simples Adulto (o form nasce vazio).
      await page
        .getByRole("button", { name: "Adicionar Simples Adulto" })
        .click();
      await page.getByRole("button", { name: "Criar reserva" }).click();

      // Sucesso → lista de reservas; reserva com vínculo aparece normalmente.
      // Escopar ao ReservaCard (role button) — o snackbar "Pessoa […] criada"
      // também contém o texto e ainda pode estar visível nesse instante.
      await expect(page).toHaveURL(/\/reservas\/?$/);
      await expect(
        page.getByRole("button", { name: /Catálogo E2E/ }),
      ).toBeVisible();
    });
  });
});
