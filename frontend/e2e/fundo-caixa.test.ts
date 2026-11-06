import { test, expect } from "./fixtures/index.ts";
import { EMULATOR_FIRESTORE, PROJECT_ID } from "./users.ts";
import { seedPessoa } from "./global-setup.ts";

/**
 * Smoke E2E do happy-path de Fundo de Caixa (BR-CXA-012..017 / AD-035).
 *
 * Exercita: login roles.almoco → /almoco/caixa → preenche contagens inicial
 * e final → salva → recarrega → assere persistência + Diferença bate com os
 * pagamentos em dinheiro semeados na reserva.
 *
 * Também testa:
 *   - Flag "O fundo final inclui o fundo inicial" (AD-035):
 *     default "não inclui" → Diferença = final − Σ dinheiro;
 *     marcar a flag → Diferença = (final−inicial) − Σ dinheiro;
 *     reload → flag persiste.
 *   - Acordeon: recolhe/expande o corpo do painel.
 *
 * Pré-requisito: `just all` rodando (emulators + api + dev).
 *
 * Seed: mesmo padrão de caixa.test.ts — clearAllEventos() antes de semear,
 * garantindo que o evento semeado seja o único "próximo" detectado pela page.
 * A reserva é semeada COM um pagamento em dinheiro de $25.00 (2500 cents)
 * para que a Diferença não seja trivialmente a variação pura.
 *
 * Contagens semeadas pela UI (não pelo seed REST — conforme nota Architect):
 *   - Inicial:  5×$20         = $100.00 (10000 cents)
 *   - Final:    5×$20 + 3×$10 = $130.00 (13000 cents)
 *
 * Diferenças esperadas:
 *   Modo "não inclui" (default):
 *     esperado = $130 (só final); Σ dinheiro = $25; Diferença = $130−$25 = $105 (sobra)
 *   Modo "inclui":
 *     esperado = $130−$100 = $30 (variação); Σ dinheiro = $25; Diferença = $30−$25 = $5 (sobra)
 *
 * Idempotência: clearAllEventos antes do seed (L-003).
 */

const EVENTOS_BASE = `${EMULATOR_FIRESTORE}/v1/projects/${PROJECT_ID}/databases/(default)/documents/eventos`;
const SEED_EVENTO_ID = "e2e-fundo-caixa-smoke";
const SEED_RESERVA_ID = "e2e-fundo-caixa-reserva";
const SEED_PESSOA_ID = "e2e-pessoa-fundo-caixa";

async function seedEventoFundoCaixa(): Promise<void> {
  const d = new Date();
  d.setDate(d.getDate() + 7);
  const date = d.toISOString().slice(0, 10);
  const now = new Date().toISOString();

  // Evento: campos canônicos sem fundoCaixaInicial/fundoCaixaFinal
  // (contagem nasce pela UI — nota Architect §Smoke/seed).
  await fetch(
    `${EVENTOS_BASE}/${SEED_EVENTO_ID}` +
      `?updateMask.fieldPaths=date` +
      `&updateMask.fieldPaths=precoAdulto&updateMask.fieldPaths=precoInfantil` +
      `&updateMask.fieldPaths=precoPote&updateMask.fieldPaths=precoTakeoutCompleto` +
      `&updateMask.fieldPaths=meatCapacity&updateMask.fieldPaths=veganCapacity` +
      `&updateMask.fieldPaths=meatRemaining&updateMask.fieldPaths=veganRemaining` +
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

  // P11: pessoaId é obrigatório — semeia a Pessoa antes.
  await seedPessoa(SEED_PESSOA_ID, "FundoCaixa E2E", "");

  // Reserva com um pagamento em dinheiro de $25.00 (2500 cents).
  // Necessário para que a Diferença não seja trivialmente a variação pura.
  const reservaUrl =
    `${EVENTOS_BASE}/${SEED_EVENTO_ID}/reservas/${SEED_RESERVA_ID}` +
    `?updateMask.fieldPaths=pessoaId` +
    `&updateMask.fieldPaths=items&updateMask.fieldPaths=productItems` +
    `&updateMask.fieldPaths=extraCharge&updateMask.fieldPaths=payments` +
    `&updateMask.fieldPaths=checkedInAt` +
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
        payments: {
          arrayValue: {
            values: [
              {
                mapValue: {
                  fields: {
                    method: { stringValue: "dinheiro" },
                    amount: { integerValue: 2500 }, // $25.00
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

// clearAllEventos: mesmo helper de caixa.test.ts — limpa todos os eventos do emulador.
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

test.describe("almoço — fundo de caixa", () => {
  test.use({ role: "almoco" });

  test.beforeAll(async () => {
    await clearAllEventos();
    await seedEventoFundoCaixa();
  });

  test.afterAll(clearAllEventos);

  test("happy-path: contar inicial+final → salvar → reload → persistência + Diferença", async ({
    authedPage: page,
  }) => {
    await page.goto("/almoco/caixa");
    await expect(page).toHaveURL(/\/almoco\/caixa/, { timeout: 10000 });

    // Aguardar o painel de fundo de caixa aparecer
    await expect(
      page.getByRole("heading", { name: "Fundo de Caixa" }),
    ).toBeVisible({ timeout: 10000 });

    // ── Preencher Fundo Inicial: 5×$20 = $100.00 ──────────────────────────────
    await page.getByRole("spinbutton", { name: "$20 fundo inicial" }).fill("5");

    // ── Salvar Fundo Inicial ───────────────────────────────────────────────────
    await page.getByRole("button", { name: "Salvar inicial" }).click();
    await expect(page.getByText("Fundo inicial salvo.")).toBeVisible({
      timeout: 5000,
    });

    // ── Preencher Fundo Final: 5×$20 + 3×$10 = $130.00 ───────────────────────
    await page.getByRole("spinbutton", { name: "$20 fundo final" }).fill("5");
    await page.getByRole("spinbutton", { name: "$10 fundo final" }).fill("3");

    // ── Salvar Fundo Final ─────────────────────────────────────────────────────
    await page.getByRole("button", { name: "Salvar final" }).click();
    // Aguardar persistência via "Salvo: $130.00" (mais robusto que snackbar).
    await expect(page.getByText("Salvo: $130.00")).toBeVisible({
      timeout: 8000,
    });

    // ── Verificar totais persistidos ──────────────────────────────────────────
    await expect(page.getByText("Salvo: $100.00")).toBeVisible({
      timeout: 5000,
    });
    await expect(page.getByText("Salvo: $130.00")).toBeVisible({
      timeout: 5000,
    });

    // ── Verificar Diferença no modo "não inclui" (default, AD-035) ────────────
    // Fórmula: final − Σ dinheiro = $130 − $25 = $105 (sobra)
    await expect(page.getByText(/Sobra/i)).toBeVisible({ timeout: 5000 });
    // $105.00 (Diferença líquida — exact: true apanha só o <strong>) confirma a fórmula
    await expect(page.getByText("$105.00", { exact: true })).toBeVisible({
      timeout: 5000,
    });
    // Rótulo do componente "Fundo final" — alvo específico é a célula da tabela
    await expect(
      page.getByRole("cell", { name: "Fundo final", exact: true }),
    ).toBeVisible({ timeout: 5000 });
    await expect(page.getByText("Pagamentos em dinheiro")).toBeVisible();

    // ── Marcar a flag "inclui o fundo inicial" → recalc sem reload ───────────
    const flagCheckbox = page.getByRole("checkbox", {
      name: "O fundo final inclui o fundo inicial",
    });
    await flagCheckbox.check();

    // Aguardar recalc: modo "inclui" → fórmula (final−inicial) − Σ dinheiro
    // = ($130 − $100) − $25 = $30 − $25 = $5.00 (sobra)
    // Rótulo do componente deve mudar para "Variação física (final − inicial)".
    // Timeout generoso: PATCH → Firestore emulator → realtime snapshot → re-render.
    await expect(
      page.getByText("Variação física (final − inicial)"),
    ).toBeVisible({ timeout: 10000 });
    // exact: true — linha "▲ Sobra $5.00" contém "$5.00", causando strict mode violation;
    // <strong>$5.00</strong> (Diferença líquida) é o único elemento com texto exato "$5.00".
    await expect(page.getByText("$5.00", { exact: true })).toBeVisible({
      timeout: 8000,
    });

    // ── Reload: flag persiste + fórmula "inclui" mantida ─────────────────────
    await page.reload();
    await expect(
      page.getByRole("heading", { name: "Fundo de Caixa" }),
    ).toBeVisible({ timeout: 10000 });

    // Flag deve estar marcada após reload
    const flagAposReload = page.getByRole("checkbox", {
      name: "O fundo final inclui o fundo inicial",
    });
    await expect(flagAposReload).toBeChecked({ timeout: 5000 });

    // Diferença permanece na fórmula "inclui": $5.00
    await expect(
      page.getByText("Variação física (final − inicial)"),
    ).toBeVisible({ timeout: 5000 });
    await expect(page.getByText("$5.00", { exact: true })).toBeVisible({
      timeout: 5000,
    });

    // Totais persistidos também presentes após reload
    await expect(page.getByText("Salvo: $100.00")).toBeVisible({
      timeout: 5000,
    });
    await expect(page.getByText("Salvo: $130.00")).toBeVisible({
      timeout: 5000,
    });
  });

  test("acordeon: recolhe e expande o corpo do painel", async ({
    authedPage: page,
  }) => {
    await page.goto("/almoco/caixa");
    await expect(page).toHaveURL(/\/almoco\/caixa/, { timeout: 10000 });

    // Painel expandido por default
    await expect(
      page.getByRole("heading", { name: "Fundo de Caixa" }),
    ).toBeVisible({ timeout: 10000 });

    // Inputs de contagem visíveis (painel expandido)
    await expect(
      page.getByRole("spinbutton", { name: "$20 fundo inicial" }),
    ).toBeVisible({ timeout: 5000 });

    // Clicar no cabeçalho → recolhe
    await page.getByRole("button", { name: /Fundo de Caixa/i }).click();

    // Inputs somem (painel recolhido)
    await expect(
      page.getByRole("spinbutton", { name: "$20 fundo inicial" }),
    ).not.toBeVisible({ timeout: 3000 });

    // Clicar novamente → expande
    await page.getByRole("button", { name: /Fundo de Caixa/i }).click();

    // Inputs voltam a aparecer
    await expect(
      page.getByRole("spinbutton", { name: "$20 fundo inicial" }),
    ).toBeVisible({ timeout: 3000 });
  });
});
