import { test, expect } from "./fixtures/index.ts";
import { EMULATOR_FIRESTORE, PROJECT_ID } from "./users.ts";
import { seedPessoa } from "./global-setup.ts";

/**
 * Smoke E2E da tabela do Caixa (feature caixa-tabela / mordida #5).
 *
 * Exercita: role almoco acessa /almoco/caixa → renderiza tabela (não redireciona)
 * → A pagar inicial correto (via computeAPagarReserva) → check-in inline
 * (snapshot propaga sem reload) → pagamento inline (aPagar desce ao vivo) →
 * realtime externo (REST Bearer owner muta reserva, tabela reflete sem reload)
 * → busca filtra linhas por nome.
 *
 * Pré-requisito: `just all` rodando (emulators + api + dev).
 *
 * Seed: clearAllEventos no beforeAll (L-003 — garante que o evento semeado seja o
 * único, tornando o "próximo evento" determinístico). O seed REST usa Bearer owner
 * e bypassa firestore.rules (intencional). O onSnapshot do app roda como o usuário
 * almoco e exercita a regra de leitura adicionada no Passo 1 (AD-030).
 *
 * Nota de idempotência (W4 / CriticReview Passo 9d): aguardar a linha semeada
 * ficar visível (snapshot vivo) ANTES de mutar via REST, para evitar race condition
 * em que a mutação ocorre antes do onSnapshot estar ativo.
 */

const EVENTOS_BASE = `${EMULATOR_FIRESTORE}/v1/projects/${PROJECT_ID}/databases/(default)/documents/eventos`;
const SEED_EVENTO_ID = "e2e-caixa-tabela-smoke";
const SEED_RESERVA_ID = "e2e-caixa-tabela-reserva";
const SEED_RESERVA_2_ID = "e2e-caixa-tabela-reserva-2";

async function seedEvento(): Promise<void> {
  const d = new Date();
  d.setDate(d.getDate() + 7); // próxima semana — dentro da janela ativa
  const date = d.toISOString().slice(0, 10);
  const now = new Date().toISOString();

  // Semeia o evento (upsert via PATCH com updateMask)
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

  // Reserva principal: 1 adulto → aPagar = $25.00
  await seedReserva(SEED_RESERVA_ID, "Tabela E2E", now);
}

async function seedReserva(
  reservaId: string,
  name: string,
  now: string,
): Promise<void> {
  // P11: toda reserva precisa de vínculo — semeia a Pessoa antes.
  const pessoaId = `e2e-pessoa-${reservaId}`;
  await seedPessoa(pessoaId, name, "");

  const url =
    `${EVENTOS_BASE}/${SEED_EVENTO_ID}/reservas/${reservaId}` +
    `?updateMask.fieldPaths=pessoaId` +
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
        pessoaId: { stringValue: pessoaId },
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

async function clearEventoTabela(): Promise<void> {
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

test.describe("almoço — tabela do Caixa", () => {
  test.use({ role: "almoco" });

  test.beforeAll(async () => {
    // L-003: clearAllEventos garante que o evento semeado seja o único (próximo
    // determinístico). Sem isso, evento pré-existente com data mais próxima vence.
    await clearAllEventos();
    await seedEvento();
  });

  test.afterAll(clearEventoTabela);

  test("/almoco/caixa permanece em /almoco/caixa e renderiza tabela", async ({
    authedPage: page,
  }) => {
    await page.goto("/almoco/caixa");
    // Não deve redirecionar — a rota agora renderiza a tabela
    await expect(page).toHaveURL(/\/almoco\/caixa/, { timeout: 10000 });
    // A reserva semeada aparece como linha da tabela
    await expect(page.getByText("Tabela E2E")).toBeVisible({ timeout: 10000 });
    // A pagar inicial: 1 adulto × $25.00 = $25.00 (devendo). Escopar à linha
    // semeada por robustez (a linha walk-in nasce vazia — preview $0.00 — após bug G2-5).
    const seededRow = page.getByRole("row").filter({ hasText: "Tabela E2E" });
    await expect(seededRow.getByText("$25.00")).toBeVisible({ timeout: 5000 });
  });

  test("check-in inline reflete via snapshot sem reload", async ({
    authedPage: page,
  }) => {
    await page.goto("/almoco/caixa");
    // Aguarda a reserva aparecer (snapshot vivo — W4/CriticReview)
    await expect(page.getByText("Tabela E2E")).toBeVisible({ timeout: 10000 });

    // Clica no botão de check-in (radio_button_unchecked → check_circle)
    const checkinBtn = page.getByRole("button", { name: "Registrar check-in" });
    await expect(checkinBtn).toBeVisible({ timeout: 5000 });
    await checkinBtn.click();

    // Snapshot deve propagar o check-in — botão muda para "Desfazer check-in"
    await expect(
      page.getByRole("button", { name: "Desfazer check-in" }),
    ).toBeVisible({ timeout: 8000 });
  });

  test("pagamento inline derruba A pagar ao vivo", async ({
    authedPage: page,
  }) => {
    await page.goto("/almoco/caixa");
    await expect(page.getByText("Tabela E2E")).toBeVisible({ timeout: 10000 });

    // Abre PaymentForm via botão "Pagamento"
    await page.getByRole("button", { name: "Pagamento" }).click();
    // Preenche $10.00 em dinheiro
    await page.locator('input[inputmode="decimal"]').first().fill("10.00");
    await page.getByRole("button", { name: "Registrar pagamento" }).click();

    // A pagar desce: 2500 - 1000 = $15.00 (via snapshot, sem reload)
    await expect(page.getByText("$15.00")).toBeVisible({ timeout: 8000 });
  });

  test("realtime externo: mutação via REST reflete na tabela sem reload", async ({
    authedPage: page,
  }) => {
    await page.goto("/almoco/caixa");

    // W4/CriticReview: aguarda o snapshot vivo antes de mutar por fora.
    // Confirma que onSnapshot está ativo com a linha semeada.
    await expect(page.getByText("Tabela E2E")).toBeVisible({ timeout: 10000 });

    // Muta a reserva por fora (REST Bearer owner — bypassa rules, intencional).
    // Adiciona uma 2ª reserva na subcoleção para confirmar que aparece ao vivo.
    await seedReserva(
      SEED_RESERVA_2_ID,
      "Tabela E2E Nova",
      new Date().toISOString(),
    );

    // Snapshot deve propagar a nova reserva sem reload
    await expect(page.getByText("Tabela E2E Nova")).toBeVisible({
      timeout: 8000,
    });
  });

  test("busca filtra linhas por nome", async ({ authedPage: page }) => {
    // Neste ponto do suite (1 worker, ordem fixa) existem 2 linhas: a reserva
    // principal "Tabela E2E" e a 2ª "Tabela E2E Nova" criada no teste de realtime.
    // exact:true evita strict-mode violation (uma é substring da outra).
    await page.goto("/almoco/caixa");
    const linhaPrincipal = page.getByText("Tabela E2E", { exact: true });
    const linhaNova = page.getByText("Tabela E2E Nova");
    await expect(linhaPrincipal).toBeVisible({ timeout: 10000 });
    await expect(linhaNova).toBeVisible({ timeout: 10000 });

    // Busca por "Nova" → só a linha "Tabela E2E Nova" permanece; a principal some.
    const buscaInput = page.getByPlaceholder("Buscar por nome ou contato…");
    await buscaInput.fill("Nova");
    await expect(linhaNova).toBeVisible();
    await expect(linhaPrincipal).toBeHidden();
  });

  test("walk-in: linha permanente cria reserva já presente (checkedInAt)", async ({
    authedPage: page,
  }) => {
    await page.goto("/almoco/caixa");
    // Aguarda a tabela viva (snapshot ativo) antes de adicionar.
    await expect(page.getByText("Tabela E2E", { exact: true })).toBeVisible({
      timeout: 10000,
    });

    // Walk-in nasce sem pratos (bug G2-5): o nome agora é preenchido no
    // PessoaPicker da expansão (D3/catalogo-pessoas-almoco) — o input inline
    // "+ Novo pedido (nome)" saiu da linha permanente. Clicar no botão/rótulo
    // de Nome abre a MESMA expansão onde vivem o PessoaPicker e o
    // ReservaItemsEditor — não é mais preciso clicar no botão de itens
    // ("Sem itens") depois, pois ele alterna (toggle) a mesma expansão e
    // fecharia o painel já aberto. O campo Nome é o 1º input[type="text"]
    // dentro da expansão (precedente AD-039/testing.md §7 — getByLabel não é
    // confiável no m3-svelte).
    await page
      .getByRole("button", { name: "+ Novo pedido", exact: true })
      .click();
    const expansaoWalkin = page.locator("tr.tr-walkin + tr");
    await expansaoWalkin
      .locator('input[type="text"]')
      .first()
      .fill("Walk-in E2E");
    // P11: walk-in exige vínculo resolvido — cria a Pessoa a partir do nome
    // digitado no PessoaPicker (sem isso wiPessoaId fica vazio e o botão
    // "Adicionar" permanece desabilitado).
    await expansaoWalkin
      .getByRole("button", { name: 'Criar "Walk-in E2E"' })
      .click();
    await page
      .getByRole("button", { name: "Adicionar Simples Adulto" })
      .click();
    // exact:true: distingue das células "Adicionar <tipo> <categoria>" da grade.
    await page.getByRole("button", { name: "Adicionar", exact: true }).click();

    // A nova reserva aparece via snapshot (sem reload). Escopar às linhas de
    // dados reais (class="tr", sem "tr-walkin") — getByRole("row") sozinho
    // também casa a linha permanente de walk-in e sua expansão, que ainda
    // podem conter o texto "Walk-in E2E" por um instante até o reset local
    // (resetWalkIn) propagar, causando strict-mode violation intermitente.
    const walkInRow = page
      .locator("tr.tr:not(.tr-walkin)")
      .filter({ hasText: "Walk-in E2E" });
    await expect(walkInRow).toBeVisible({ timeout: 8000 });

    // Nasce presente: o toggle da linha já está em "Desfazer check-in"
    // (prova que o backend setou checkedInAt = agora na criação walk-in).
    await expect(
      walkInRow.getByRole("button", { name: "Desfazer check-in" }),
    ).toBeVisible({ timeout: 8000 });

    // A pagar: 1 adulto × $25.00 = $25.00 (devendo).
    await expect(walkInRow.getByText("$25.00")).toBeVisible({ timeout: 5000 });
  });
});
