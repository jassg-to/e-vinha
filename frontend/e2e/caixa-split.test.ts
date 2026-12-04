import { test, expect } from "./fixtures/index.ts";
import { EMULATOR_FIRESTORE, PROJECT_ID } from "./users.ts";
import { seedPessoa } from "./global-setup.ts";

/**
 * Smoke E2E do happy-path de divisão de reserva pelo caixa (feature caixa-split).
 *
 * Exercita: role almoco acessa /almoco/caixa → clica "Dividir reserva" na linha
 * semeada → navega para /dividir?de=caixa → aloca 1 unidade para a direita →
 * confirma → redireciona para /almoco/caixa → duas linhas "Split Caixa E2E"
 * na tabela (pós-mutação via onSnapshot).
 *
 * Pré-requisito: `just all` rodando (emulators + api + dev).
 *
 * Seed: evento + reserva via REST Bearer owner.
 * Reserva: 1 item "tradicional adulto qty=2", name="Split Caixa E2E",
 * checkedInAt=null, payments=[].
 *
 * Idempotência: clearAllEventos no beforeAll garante que o evento semeado
 * seja o ÚNICO — e portanto o evento padrão determinístico que /almoco/caixa
 * escolhe (L-003). afterAll limpa só o evento semeado.
 *
 * Risco herdado (Round 2): divisao.test.ts:188 tem falha pré-existente conhecida
 * (STATE.md:465). Este smoke copia o mesmo padrão (seed +7, qty-input+Tab,
 * toHaveCount(2)) e pode herdar a mesma flakiness. Se o toHaveCount(2) final
 * falhar de forma idêntica, não assumir bug do código novo — investigar a root
 * cause compartilhada (timing de onSnapshot pós-mutação) antes de tocar produção.
 * Anti-Loop: 2 falhas no mesmo ponto → parar e diagnosticar, não re-tentar.
 */

const EVENTOS_BASE = `${EMULATOR_FIRESTORE}/v1/projects/${PROJECT_ID}/databases/(default)/documents/eventos`;
const SEED_EVENTO_ID = "e2e-caixa-split-smoke";
const SEED_RESERVA_ID = "e2e-caixa-split-reserva";
const SEED_PESSOA_ID = "e2e-pessoa-caixa-split";

async function seedCaixaSplit(): Promise<void> {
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
  await seedPessoa(SEED_PESSOA_ID, "Split Caixa E2E", "");

  // Reserva: 1 item "tradicional adulto qty=2", checkedInAt=null,
  // payments=[] — isDivisible=true (units=2≥2)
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
        payments: { arrayValue: { values: [] } },
        checkedInAt: { nullValue: null },
        createdAt: { timestampValue: now },
        createdBy: { stringValue: "e2e-seed" },
        updatedAt: { timestampValue: now },
      },
    }),
  });
}

async function clearEventoCaixaSplit(): Promise<void> {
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

test.describe("almoço — divisão de reserva pelo caixa", () => {
  test.use({ role: "almoco" });

  test.beforeAll(async () => {
    await clearAllEventos();
    await seedCaixaSplit();
  });

  test.afterAll(clearEventoCaixaSplit);

  test("guard/UI: linha 'Split Caixa E2E' aparece no caixa e botão Dividir reserva está visível", async ({
    authedPage: page,
  }) => {
    await page.goto("/almoco/caixa");

    // Linha com a reserva semeada deve aparecer via onSnapshot (realtime)
    const linhaTexto = page.getByText("Split Caixa E2E");
    await expect(linhaTexto).toBeVisible({ timeout: 8000 });

    // Botão "Dividir reserva" (aria-label exata do Passo 6 — não "Dividir",
    // que é o botão da tela de reservas)
    const btnDividir = page.getByLabel("Dividir reserva");
    await expect(btnDividir).toBeVisible();
  });

  test("happy-path: Dividir reserva → /dividir?de=caixa → confirma → redirect /almoco/caixa?evento=… → duas linhas", async ({
    authedPage: page,
  }) => {
    await page.goto("/almoco/caixa");

    // Aguardar a linha aparecer antes de interagir
    await expect(page.getByText("Split Caixa E2E")).toBeVisible({
      timeout: 8000,
    });

    // Clica no botão "Dividir reserva" da linha semeada
    await page.getByLabel("Dividir reserva").click();

    // Deve navegar para /dividir com o parâmetro de contexto ?de=caixa
    await expect(page).toHaveURL(/de=caixa/, { timeout: 10000 });

    // A tela de divisão carrega
    await expect(
      page.getByRole("heading", { name: "Dividir Reserva" }),
    ).toBeVisible();

    // Move 1 unidade do item "tradicional adulto" para o lado direito
    const qtyInput = page.getByLabel(
      "Quantidade de tradicional adulto para a reserva de agora",
    );
    await qtyInput.fill("1");
    await qtyInput.press("Tab");

    // Confirmar divisão
    const btnConfirmar = page.getByRole("button", {
      name: "Confirmar divisão",
    });
    await expect(btnConfirmar).toBeEnabled();
    await btnConfirmar.click();

    // Deve redirecionar para /almoco/caixa?evento=<id> (não para /reservas — contexto de caixa; a volta leva o evento)
    await expect(page).toHaveURL(
      new RegExp(`/almoco/caixa\\?evento=${SEED_EVENTO_ID}$`),
      { timeout: 10000 },
    );

    // Pós-mutação via onSnapshot: DUAS linhas "Split Caixa E2E" na tabela
    // (Risco herdado: se este toHaveCount(2) falhar como divisao.test.ts:188,
    // investigar root cause de timing de onSnapshot antes de tocar produção)
    await expect(page.getByText("Split Caixa E2E")).toHaveCount(2, {
      timeout: 8000,
    });
  });
});
