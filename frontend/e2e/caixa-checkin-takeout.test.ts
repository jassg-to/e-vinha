import { test, expect } from "./fixtures/index.ts";
import { EMULATOR_FIRESTORE, PROJECT_ID } from "./users.ts";
import { seedPessoa } from "./global-setup.ts";

/**
 * Smoke E2E de check-in para reservas take-out na tabela do Caixa
 * (feature caixa-checkin-takeout, AD-050).
 *
 * Contexto: até 2026-09-04, reservas 100% take-out não tinham controle de
 * check-in na tela do caixa — a célula da coluna "Chegou?" exibia um traço
 * (`—`). Esta feature reverte essa exclusão: toda reserva, dine-in ou
 * take-out, passa a exibir o mesmo controle acionável.
 *
 * Exercita: check-in e desfazer numa reserva 100% take-out (HP1) → filtro
 * "Não chegaram" passa a incluir take-out pendente (HP2) → reserva
 * só-take-out semeada já com checkedInAt não-nulo exibe estado "retirado"
 * em vez do traço escondido (HP3, D5 — inconsistência da divisão pelo caixa).
 *
 * Pré-requisito: `just all` rodando (emulators + api + dev).
 *
 * Seed: clearAllEventos no beforeAll (L-003 — garante que o evento semeado
 * seja o único, tornando o "próximo evento" determinístico). `clearAllEventos`
 * é helper LOCAL (não importável — Architect.md §Smoke; oito cópias no
 * diretório, zero exports) copiado de caixa-tabela.test.ts:128.
 *
 * Nota de idempotência (W4): aguardar a linha semeada ficar visível
 * (snapshot vivo) ANTES de clicar ou mutar.
 *
 * Uma reserva distinta por happy-path (R2-W6): evita acoplamento por ordem
 * de execução entre um HP que muta estado e outro que só lê.
 */

const EVENTOS_BASE = `${EMULATOR_FIRESTORE}/v1/projects/${PROJECT_ID}/databases/(default)/documents/eventos`;
const SEED_EVENTO_ID = "e2e-caixa-checkin-takeout-smoke";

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

/**
 * seedReserva — parametrizado por categoria de item e checkedInAt (R1-W5):
 * o happy-path 3 precisa semear checkedInAt JÁ não-nulo (estado equivalente
 * ao produzido pela divisão pelo caixa, D5) em vez de criar a reserva e
 * chamar POST /checkin — isso testaria outro caminho.
 */
async function seedReserva(
  reservaId: string,
  name: string,
  categoria: "adulto" | "pote",
  checkedInAt: string | null,
): Promise<void> {
  // P11: toda reserva precisa de vínculo — semeia a Pessoa antes.
  const pessoaId = `e2e-pessoa-${reservaId}`;
  await seedPessoa(pessoaId, name, "");

  const now = new Date().toISOString();
  const url =
    `${EVENTOS_BASE}/${SEED_EVENTO_ID}/reservas/${reservaId}` +
    `?updateMask.fieldPaths=pessoaId` +
    `&updateMask.fieldPaths=items&updateMask.fieldPaths=productItems` +
    `&updateMask.fieldPaths=extraCharge&updateMask.fieldPaths=payments` +
    `&updateMask.fieldPaths=checkedInAt&updateMask.fieldPaths=createdAt` +
    `&updateMask.fieldPaths=createdBy&updateMask.fieldPaths=updatedAt`;

  const tipo = categoria === "pote" ? "vegana" : "tradicional";

  await fetch(url, {
    method: "PATCH",
    headers: {
      Authorization: "Bearer owner",
      "Content-Type": "application/json",
    },
    body: JSON.stringify({
      fields: {
        pessoaId: { stringValue: pessoaId },
        items: {
          arrayValue: {
            values: [
              {
                mapValue: {
                  fields: {
                    type: { stringValue: tipo },
                    categoria: { stringValue: categoria },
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
        checkedInAt: checkedInAt
          ? { timestampValue: checkedInAt }
          : { nullValue: null },
        createdAt: { timestampValue: now },
        createdBy: { stringValue: "e2e-seed" },
        updatedAt: { timestampValue: now },
      },
    }),
  });
}

// Helper local — não importável (R1-W4/Architect.md §Smoke): clearAllEventos
// não é exportado de global-setup.ts, ao contrário de seedPessoa. Cópia de
// caixa-tabela.test.ts:128.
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

async function clearEventoTakeout(): Promise<void> {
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

test.describe("almoço — check-in de take-out na tabela do Caixa", () => {
  test.use({ role: "almoco" });

  test.beforeAll(async () => {
    // L-003: clearAllEventos garante que o evento semeado seja o único.
    // Sem risco de corrida com outros arquivos e2e do caixa — playwright.config.ts
    // fixa workers: 1 e fullyParallel: false (Architect.md §Smoke, verificado).
    await clearAllEventos();
    await seedEvento();
  });

  test.afterAll(clearEventoTakeout);

  test("HP1 — check-in e desfazer em reserva 100% take-out", async ({
    authedPage: page,
  }) => {
    const nome = "Takeout HP1";
    await seedReserva("e2e-cktko-hp1", nome, "pote", null);

    await page.goto("/almoco/caixa");
    const row = page.getByRole("row").filter({ hasText: nome });
    await expect(row).toBeVisible({ timeout: 10000 });

    // Asserção que só faz sentido escrever agora: ANTES do primeiro clique,
    // a linha só-take-out NÃO exibe o traço "—" — prova que a exclusão morreu.
    await expect(row.getByText("—", { exact: true })).toHaveCount(0);

    const checkinBtn = row.getByRole("button", { name: "Registrar check-in" });
    await expect(checkinBtn).toBeVisible({ timeout: 5000 });
    await checkinBtn.click();

    const desfazerBtn = row.getByRole("button", { name: "Desfazer check-in" });
    await expect(desfazerBtn).toBeVisible({ timeout: 8000 });

    // Reversibilidade (BR-ALM-RSV-014 aplicada ao take-out).
    await desfazerBtn.click();
    await expect(
      row.getByRole("button", { name: "Registrar check-in" }),
    ).toBeVisible({ timeout: 8000 });
  });

  test("HP2 — filtro Não chegaram inclui take-out pendente", async ({
    authedPage: page,
  }) => {
    const nomeDineIn = "Dinein HP2";
    const nomeTakeout = "Takeout HP2";
    await seedReserva("e2e-cktko-hp2-dinein", nomeDineIn, "adulto", null);
    await seedReserva("e2e-cktko-hp2-takeout", nomeTakeout, "pote", null);

    await page.goto("/almoco/caixa");
    await expect(
      page.getByRole("row").filter({ hasText: nomeDineIn }),
    ).toBeVisible({ timeout: 10000 });
    await expect(
      page.getByRole("row").filter({ hasText: nomeTakeout }),
    ).toBeVisible({ timeout: 10000 });

    await page.getByRole("button", { name: "Não chegaram" }).click();

    // Ambas permanecem visíveis — o chip passou a significar "tudo que
    // ainda não fez check-in", dine-in ou take-out.
    await expect(
      page.getByRole("row").filter({ hasText: nomeDineIn }),
    ).toBeVisible({ timeout: 5000 });
    await expect(
      page.getByRole("row").filter({ hasText: nomeTakeout }),
    ).toBeVisible({ timeout: 5000 });
  });

  test("HP3 — take-out semeado com checkedInAt exibe estado retirado (D5)", async ({
    authedPage: page,
  }) => {
    const nome = "Takeout HP3";
    // Reproduz o estado que a divisão pelo caixa produz (checkInNova: true) —
    // checkedInAt JÁ gravado no seed, sem passar pelo endpoint de check-in.
    await seedReserva("e2e-cktko-hp3", nome, "pote", new Date().toISOString());

    await page.goto("/almoco/caixa");
    const row = page.getByRole("row").filter({ hasText: nome });
    await expect(row).toBeVisible({ timeout: 10000 });

    // Antes desta feature: traço "—" escondendo o dado gravado. Depois:
    // estado visível e reversível.
    await expect(
      row.getByRole("button", { name: "Desfazer check-in" }),
    ).toBeVisible({ timeout: 8000 });
  });
});
