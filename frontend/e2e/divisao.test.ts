import { test, expect } from "./fixtures/index.ts";
import { EMULATOR_FIRESTORE, PROJECT_ID } from "./users.ts";
import { seedPessoa } from "./global-setup.ts";

/**
 * Smoke E2E do happy-path de divisão de reserva (feature caixa-divisao).
 *
 * Exercita: role almoco abre a tabela do Caixa → clica "Dividir reserva" → aloca
 * 1 unidade para a direita → aPagar atualiza em tempo real → confirma →
 * duas reservas aparecem na tabela do Caixa (assert pós-mutação).
 *
 * Nota: a divisão é operação do Caixa. O botão "Dividir" saiu da lista do
 * Reservador no commit 31d3445 (realinhamento ao papel); o ponto de entrada
 * vive em /almoco/caixa, e a confirmação com `de=caixa` retorna ao Caixa.
 *
 * Pré-requisito: `just all` rodando (emulators + api + dev).
 *
 * Seed: evento + Pessoa + reserva (2 unidades + 1 pagamento) via REST Bearer owner.
 * P11: pessoaId é obrigatório — a reserva aponta para a Pessoa semeada, e os
 * dois lados da divisão herdam esse pessoaId por padrão (dividir/+page.svelte
 * pré-preenche os dois com o da original), sem precisar do PessoaPicker.
 * A reserva semeada tem 1 item "tradicional adulto qty=2" — isDivisible=true
 * (units=2 ≥ 2). Pagamento: dinheiro=1000 (aPagar original = 2×2500−1000=4000).
 *
 * R2-W-C: o smoke aceita a sugestão de pagamento default sem editar —
 * rightPayAmt inicia como {dinheiro:0} (suggestPaymentSplit com target=0),
 * portanto a conservação de pagamentos funciona:
 *   left.payments  = [{dinheiro, 1000}] (original fica com tudo)
 *   right.payments = []                 (nova não recebe nada)
 *   Σ aPagar pós = ($15,00 + $25,00) = $40,00 = aPagar original pré-divisão.
 *
 * Idempotência: clearAllEventos no beforeAll garante estado limpo independente
 * de execuções anteriores; afterAll limpa o evento semeado (L-003).
 */

const EVENTOS_BASE = `${EMULATOR_FIRESTORE}/v1/projects/${PROJECT_ID}/databases/(default)/documents/eventos`;
const SEED_EVENTO_ID = "e2e-divisao-smoke";
const SEED_RESERVA_ID = "e2e-divisao-reserva";
const SEED_PESSOA_ID = "e2e-pessoa-divisao";

async function seedDivisao(): Promise<void> {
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
          precoAdulto: { integerValue: 2500 }, // $25.00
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

  // P11: toda reserva precisa de vínculo — semeia a Pessoa antes. Os dois
  // lados da divisão herdam este pessoaId por padrão (dividir/+page.svelte
  // pré-preenche os dois com o da original), então o teste não precisa
  // interagir com o PessoaPicker.
  await seedPessoa(SEED_PESSOA_ID, "Divisão E2E", "");

  // Reserva: 1 item "tradicional adulto qty=2" + payment dinheiro=1000
  // isDivisible=true (units=2≥2); aPagar=2×2500−1000=4000 ($40.00)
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
        payments: {
          arrayValue: {
            values: [
              {
                mapValue: {
                  fields: {
                    method: { stringValue: "dinheiro" },
                    amount: { integerValue: 1000 },
                  },
                },
              },
            ],
          },
        },
        checkedInAt: { nullValue: null },
        createdAt: { timestampValue: now },
        createdBy: { stringValue: "e2e-seed" },
        updatedAt: { timestampValue: now },
      },
    }),
  });
}

async function clearEventoDivisao(): Promise<void> {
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

test.describe("almoço — divisão de reserva", () => {
  test.use({ role: "almoco" });

  test.beforeAll(async () => {
    await clearAllEventos();
    await seedDivisao();
  });

  test.afterAll(clearEventoDivisao);

  // Bug G2-7: o botão Voltar/Cancelar da tela de divisão respeita a origem.
  // Estes testes não mutam o seed (só navegam), então rodam antes do happy-path.
  test("de=caixa: Voltar retorna ao Caixa (bug G2-7)", async ({
    authedPage: page,
  }) => {
    await page.goto("/almoco/caixa");
    await expect(page.getByRole("row", { name: /Divisão E2E/ })).toBeVisible({
      timeout: 10000,
    });

    await page.getByRole("button", { name: "Dividir reserva" }).click();
    await expect(page).toHaveURL(
      new RegExp(`/reservas/${SEED_RESERVA_ID}/dividir`),
      { timeout: 10000 },
    );

    // Rótulo reflete a origem (Caixa) e o clique retorna ao Caixa.
    // PageHeader renderiza <a aria-label="Voltar — Caixa">, não <button>.
    const voltar = page.getByRole("link", { name: "Voltar — Caixa" });
    await expect(voltar).toBeVisible();
    await voltar.click();
    await expect(page).toHaveURL(
      new RegExp(`/almoco/caixa\\?evento=${SEED_EVENTO_ID}$`),
      { timeout: 10000 },
    );
  });

  test("sem de=caixa: Cancelar retorna a Reservas (bug G2-7)", async ({
    authedPage: page,
  }) => {
    await page.goto(
      `/almoco/eventos/${SEED_EVENTO_ID}/reservas/${SEED_RESERVA_ID}/dividir`,
    );
    await expect(
      page.getByRole("heading", { name: "Dividir Reserva" }),
    ).toBeVisible({ timeout: 10000 });

    // Sem o param, o rótulo é "← Reservas" e Cancelar volta à lista de reservas.
    // PageHeader renderiza <a aria-label="Voltar — Reservas">, não <button>.
    await expect(
      page.getByRole("link", { name: "Voltar — Reservas" }),
    ).toBeVisible();
    await page.getByRole("button", { name: "Cancelar" }).click();
    await expect(page).toHaveURL(
      new RegExp(`/almoco/eventos/${SEED_EVENTO_ID}/reservas/?$`),
      { timeout: 10000 },
    );
  });

  test("happy-path: Dividir → aloca 1 unidade → confirma → duas reservas na lista", async ({
    authedPage: page,
  }) => {
    // A divisão é operação do Caixa (o botão "Dividir" saiu da lista do Reservador
    // em 31d3445 — realinhamento ao papel). Entra pela tabela do Caixa.
    await page.goto("/almoco/caixa");

    // Reserva semeada aparece na tabela do Caixa
    const linha = page.getByRole("row", { name: /Divisão E2E/ });
    await expect(linha).toBeVisible({ timeout: 10000 });

    // aPagar original na linha: 2×2500−1000 = $40.00 (estado "devendo")
    await expect(linha).toContainText("$40.00");

    // Clica "Dividir reserva" para a reserva semeada (botão-ícone da linha do Caixa)
    await page.getByRole("button", { name: "Dividir reserva" }).click();

    // Deve navegar para a tela de divisão (de=caixa)
    await expect(page).toHaveURL(
      new RegExp(`/reservas/${SEED_RESERVA_ID}/dividir`),
      { timeout: 10000 },
    );

    // A tela carrega os dados da reserva (título visível)
    await expect(
      page.getByRole("heading", { name: "Dividir Reserva" }),
    ).toBeVisible();

    // Move 1 unidade do item "tradicional adulto" para o lado direito (nova reserva).
    // O input está na coluna esquerda (controls allocation for the right side).
    // R2-N-B: valueAsNumber coerção correta — fill + Tab dispara onchange.
    // Entrada pelo Caixa (de=caixa): o rótulo é "para a reserva de agora" (lancamento-almoco D8).
    const qtyInput = page.getByLabel(
      "Quantidade de tradicional adulto para a reserva de agora",
    );
    await qtyInput.fill("1");
    await qtyInput.press("Tab");

    // aPagar lado esquerdo (original): 1×2500 − 1000 = $15.00
    await expect(page.getByText(/A pagar: \$15\.00/)).toBeVisible({
      timeout: 3000,
    });

    // aPagar lado direito (nova): 1×2500 − 0 = $25.00
    // (R2-W-C: pagamentos default = 0 para o lado direito; não clicamos "Aplicar sugestão")
    await expect(page.getByText(/A pagar: \$25\.00/)).toBeVisible();

    // Σ aPagar pós = $15.00 + $25.00 = $40.00 = aPagar original pré-divisão (R2-W-C)

    // Botão "Confirmar divisão" deve estar habilitado (ambos os lados efetivos)
    const btnConfirmar = page.getByRole("button", {
      name: "Confirmar divisão",
    });
    await expect(btnConfirmar).toBeEnabled();

    // Confirma a divisão
    await btnConfirmar.click();

    // Divisão pelo caixa (de=caixa) redireciona de volta para /almoco/caixa
    await expect(page).toHaveURL(
      new RegExp(`/almoco/caixa\\?evento=${SEED_EVENTO_ID}$`),
      { timeout: 10000 },
    );

    // Pós-mutação: DUAS linhas "Divisão E2E" na tabela do Caixa (original + nova)
    await expect(page.getByRole("row", { name: /Divisão E2E/ })).toHaveCount(
      2,
      { timeout: 5000 },
    );
  });
});
