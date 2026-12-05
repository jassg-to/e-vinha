import { test, expect } from "./fixtures/index.ts";
import { EMULATOR_FIRESTORE, PROJECT_ID } from "./users.ts";
import { seedPessoa } from "./global-setup.ts";

/**
 * Smoke E2E do happy-path do Caixa (feature caixa-checkin-pagamentos).
 *
 * Exercita: role almoco acessa /almoco/caixa → redireciona para a lista de
 * reservas do evento semeado → registra pagamento parcial (aPagar diminui) →
 * faz check-in (cancelar some) → desfaz check-in (volta ao estado normal).
 *
 * Pré-requisito: `just all` rodando (emulators + api + dev).
 *
 * Seed: evento semeado via REST + reserva semeada via REST na subcoleção
 * (não há padrão pré-existente para subcoleções — documentado aqui como
 * escolha canônica para o Caixa; reservas.test.ts semeia só o evento e
 * cria a reserva pela UI). O seed REST garante que a reserva tenha payments
 * vazio e checkedInAt null para que os testes sejam idempotentes.
 *
 * Idempotência + isolação: o beforeAll chama clearAllEventos (limpa TODOS os
 * eventos do emulador + suas subcoleções de reservas) antes de semear, para
 * garantir que o evento semeado seja o ÚNICO — e portanto o "próximo evento"
 * determinístico que /almoco/caixa escolhe. Sem isso, um evento pré-existente
 * com data mais próxima vence o redirect e o teste fica não-determinístico
 * (a lista de eventos do emulador não é um slate limpo entre execuções).
 * O afterAll usa clearEventoCaixa (limpa só o semeado).
 */

const EVENTOS_BASE = `${EMULATOR_FIRESTORE}/v1/projects/${PROJECT_ID}/databases/(default)/documents/eventos`;
const SEED_EVENTO_ID = "e2e-caixa-smoke";
const SEED_RESERVA_ID = "e2e-caixa-reserva";
const SEED_PESSOA_ID = "e2e-pessoa-caixa-smoke";

async function seedEventoCaixa(): Promise<void> {
  const d = new Date();
  d.setDate(d.getDate() + 7); // próxima semana — dentro da janela ativa
  const date = d.toISOString().slice(0, 10);
  const now = new Date().toISOString();

  // Semeia o evento (upsert via PATCH com updateMask)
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

  // P11: toda reserva precisa de vínculo — semeia a Pessoa antes.
  await seedPessoa(SEED_PESSOA_ID, "Caixa E2E", "");

  // Semeia a reserva na subcoleção via REST (upsert via PATCH com updateMask).
  // Formato Firestore REST typed fields. precoAdulto=2500; 1 adulto → aPagar=2500.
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

async function clearEventoCaixa(): Promise<void> {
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

// Limpa TODOS os eventos do emulador (+ subcoleção reservas de cada). Garante
// que o evento semeado seja o único, tornando o redirect de /almoco/caixa para
// o "próximo evento" determinístico independente do estado prévio do emulador.
async function clearAllEventos(): Promise<void> {
  const list = await fetch(EVENTOS_BASE, {
    headers: { Authorization: "Bearer owner" },
  });
  if (!list.ok) return;
  const { documents } = (await list.json()) as {
    documents?: Array<{ name: string }>;
  };
  for (const ev of documents ?? []) {
    // Subcoleção de reservas primeiro (emulador não faz cascade em DELETE).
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

test.describe("almoço — fluxo de caixa", () => {
  test.use({ role: "almoco" });

  test.beforeAll(async () => {
    await clearAllEventos();
    await seedEventoCaixa();
  });

  test.afterAll(clearEventoCaixa);

  test("/almoco/caixa renderiza a tabela do Caixa (sem redirecionar)", async ({
    authedPage: page,
  }) => {
    // A rota não redireciona mais para a lista do Reservador desde caixa-tabela (#5).
    // Deve permanecer em /almoco/caixa e exibir a tabela com a reserva semeada.
    await page.goto("/almoco/caixa");
    await expect(page).toHaveURL(/\/almoco\/caixa/, { timeout: 10000 });
    // Reserva semeada aparece na tabela (cabeçalho "Nome" é o título da coluna)
    await expect(page.getByText("Caixa E2E")).toBeVisible({ timeout: 10000 });
  });

  test("happy-path: pagamentos múltiplos → check-in → desfazer check-in", async ({
    authedPage: page,
  }) => {
    await page.goto(`/almoco/eventos/${SEED_EVENTO_ID}/reservas`);

    // Reserva semeada aparece na lista
    await expect(page.getByText("Caixa E2E")).toBeVisible();

    // aPagar inicial: 1×2500 = $25.00 (devendo)
    await expect(page.getByText(/A pagar: \$25\.00/)).toBeVisible();

    // 1º pagamento: $10.00. Ao abrir o form, o botão toggle vira "Fechar
    // pagamento" — sobra exatamente um "Registrar pagamento" (o submit do
    // PaymentForm), então o seletor é inequívoco (sem .last() frágil).
    await page.getByRole("button", { name: "Registrar pagamento" }).click();
    await page.locator('input[inputmode="decimal"]').first().fill("10.00");
    await page.getByRole("button", { name: "Registrar pagamento" }).click();

    // aPagar após 1º pagamento: 2500 - 1000 = $15.00 (parcial → badge mostra "deve $15.00")
    await expect(page.getByText(/deve \$15\.00/)).toBeVisible({
      timeout: 5000,
    });

    // 2º pagamento: $5.00 (square) — demonstra acúmulo de múltiplos eventos
    // de pagamento (cada evento preservado, BR-ALM-CXA / edge case do Analyst).
    // Pós-1º pagamento, o toggle mostra "Pagamentos" (r.payments.length > 0).
    await page.getByRole("button", { name: "Pagamentos" }).click();
    await page.locator('input[inputmode="decimal"]').nth(1).fill("5.00");
    await page.getByRole("button", { name: "Registrar pagamento" }).click();

    // aPagar após 2º pagamento: 1500 - 500 = $10.00 (parcial → badge mostra "deve $10.00")
    await expect(page.getByText(/deve \$10\.00/)).toBeVisible({
      timeout: 5000,
    });

    // Faz check-in via Caixa (check-in foi movido para /almoco/caixa em
    // almoco-reservas: realinha tela ao papel do reservador)
    await page.goto("/almoco/caixa");
    await expect(page.getByText("Caixa E2E")).toBeVisible({ timeout: 10000 });
    await page
      .getByRole("button", { name: "Registrar check-in" })
      .first()
      .click();
    // Botão deve mudar para "Desfazer check-in" (check-in confirmado)
    await expect(
      page.getByRole("button", { name: "Desfazer check-in" }),
    ).toBeVisible({ timeout: 5000 });

    // RSV-015 REVOGADA (lancamento-almoco D4): "Remover reserva" continua visível na lista do
    // reservador mesmo com check-in (os avisos aparecem na confirmação)
    await page.goto(`/almoco/eventos/${SEED_EVENTO_ID}/reservas`);
    await expect(
      page.getByRole("button", { name: "Remover reserva" }).first(),
    ).toBeVisible();

    // Volta ao caixa e desfaz check-in (com pagamentos previamente registrados —
    // demonstra independência check-in × pagamento, F5)
    await page.goto("/almoco/caixa");
    await page
      .getByRole("button", { name: "Desfazer check-in" })
      .first()
      .click();
    // Botão volta para "Registrar check-in" (check-in desfeito)
    await expect(
      page.getByRole("button", { name: "Registrar check-in" }),
    ).toBeVisible({ timeout: 5000 });

    // Pagamentos preservados após o undo: verificar no reservador
    await page.goto(`/almoco/eventos/${SEED_EVENTO_ID}/reservas`);
    // Pagamentos preservados após o undo: aPagar continua $10.00 (parcial → badge "deve $10.00")
    await expect(page.getByText(/deve \$10\.00/)).toBeVisible();
  });

  test("happy-path caixa: registrar pagamento → aparece na lista → revogar → A pagar volta", async ({
    authedPage: page,
  }) => {
    // Reset idempotente: semeia 1 pagamento de $10 diretamente no Firestore
    // (isolação do state herdado de testes anteriores).
    const reservaUrl =
      `${EVENTOS_BASE}/${SEED_EVENTO_ID}/reservas/${SEED_RESERVA_ID}` +
      `?updateMask.fieldPaths=payments&updateMask.fieldPaths=updatedAt`;
    await fetch(reservaUrl, {
      method: "PATCH",
      headers: {
        Authorization: "Bearer owner",
        "Content-Type": "application/json",
      },
      body: JSON.stringify({
        fields: {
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
          updatedAt: { timestampValue: new Date().toISOString() },
        },
      }),
    });

    // Estado semeado: 1 pagamento Dinheiro $10 → aPagar = $2500 - $1000 = $15.00
    await page.goto("/almoco/caixa");
    await expect(page.getByText("Caixa E2E")).toBeVisible({ timeout: 10000 });

    // Abre a área de pagamento (icon button: aria-label="Registrar pagamento" quando fechado)
    await page.getByRole("button", { name: "Registrar pagamento" }).click();

    // PaymentList mostra 1 entrada existente (Dinheiro $10)
    const revogarBtns = page.getByRole("button", { name: "Revogar pagamento" });
    await expect(revogarBtns).toHaveCount(1, { timeout: 5000 });

    // Registra $15.00 Square (nth(1) = campo Square do PaymentForm)
    // → total pago $10 + $15 = $25 = aPagar $0 = Quitado
    await page.locator('input[inputmode="decimal"]').nth(1).fill("15.00");
    await page.getByRole("button", { name: "Registrar pagamento" }).click();

    // Área fecha automaticamente (onRegisterPayment seta expansao=null)
    // `exact`: sem ele "Pago" casa também com o filtro "Não pagos" (sempre visível) —
    // a asserção passava sem conferir o selo, ou quebrava no modo estrito quando o selo
    // já estava na tela (run 42553295393, tentativa 2).
    await expect(page.getByText("Pago", { exact: true })).toBeVisible({
      timeout: 5000,
    });

    // Reabre a área de pagamento para ver o PaymentList atualizado
    await page.getByRole("button", { name: "Registrar pagamento" }).click();

    // Pagamento aparece na lista: 2 entradas (Square $15 adicionado)
    await expect(revogarBtns).toHaveCount(2, { timeout: 5000 });

    // Revoga o último pagamento registrado (Square $15.00)
    await revogarBtns.last().click();
    await expect(page.getByText(/Revogar Square \$15\.00\?/)).toBeVisible();
    await page.getByRole("button", { name: "Confirmar" }).click();

    // Lista perde a entrada: volta a 1
    await expect(revogarBtns).toHaveCount(1, { timeout: 5000 });

    // Fecha a área e verifica que A pagar voltou a $15.00
    await page.getByRole("button", { name: "Fechar pagamento" }).click();
    await expect(page.getByText("$15.00")).toBeVisible({ timeout: 5000 });
  });

  test("happy-path caixa: editar pagamento → A pagar recalculado", async ({
    authedPage: page,
  }) => {
    // Reset idempotente: semeia 1 pagamento Dinheiro $10
    const reservaUrl =
      `${EVENTOS_BASE}/${SEED_EVENTO_ID}/reservas/${SEED_RESERVA_ID}` +
      `?updateMask.fieldPaths=payments&updateMask.fieldPaths=updatedAt`;
    await fetch(reservaUrl, {
      method: "PATCH",
      headers: {
        Authorization: "Bearer owner",
        "Content-Type": "application/json",
      },
      body: JSON.stringify({
        fields: {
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
          updatedAt: { timestampValue: new Date().toISOString() },
        },
      }),
    });

    // Estado semeado: Dinheiro $10 → aPagar = $15.00
    await page.goto("/almoco/caixa");
    await expect(page.getByText("Caixa E2E")).toBeVisible({ timeout: 10000 });

    // Abre área de pagamento
    await page.getByRole("button", { name: "Registrar pagamento" }).click();

    // PaymentList mostra 1 entrada (Dinheiro $10): abre modo de edição inline
    await page.getByRole("button", { name: "Editar pagamento" }).click();

    // Edita: Square, $20.00 (aPagar = 2500 - 2000 = $5.00)
    await page
      .locator('select[aria-label="Método de pagamento"]')
      .selectOption("square");
    await page.locator('input[aria-label="Valor do pagamento"]').fill("20.00");
    await page.getByRole("button", { name: "Salvar", exact: true }).click();

    // Aguarda onSnapshot refletir a edição: $20.00 visível na lista
    // exact: a coluna A pagar agora também mostra "Pago $20.00" (lancamento-almoco D7).
    await expect(page.getByText("$20.00", { exact: true })).toBeVisible({
      timeout: 5000,
    });

    // Fecha a área e confirma A pagar = $5.00
    await page.getByRole("button", { name: "Fechar pagamento" }).click();
    await expect(page.getByText("$5.00")).toBeVisible({ timeout: 5000 });
  });
});
