import { test, expect } from "./fixtures/index.ts";
import { EMULATOR_FIRESTORE, PROJECT_ID } from "./users.ts";
import { seedPessoa } from "./global-setup.ts";

/**
 * Smoke E2E de edição inline + menu de produtos 1-clique (feature caixa-produtos-inline).
 *
 * Exercita: (1) editar reserva inline via botão "Editar" → menu 1-clique de produto
 * → Salvar → snapshot reflete; (2) exclusividade dirty: edição suja recusa abrir
 * outra linha; (3) menu 1-clique na criação de reserva no Reservador.
 *
 * Pré-requisito: `just all` rodando (emulators + api + dev).
 *
 * Seed: clearAllEventos (L-003, determinismo do próximo evento) + clearProdutos do
 * eventoId semeado (R2-B4 — clearAllEventos não faz cascade em subcoleção produtos).
 */

const EVENTOS_BASE = `${EMULATOR_FIRESTORE}/v1/projects/${PROJECT_ID}/databases/(default)/documents/eventos`;
const SEED_EVENTO_ID = "e2e-caixa-inline-smoke";
const SEED_RESERVA_ID = "e2e-caixa-inline-reserva";
const SEED_RESERVA_2_ID = "e2e-caixa-inline-reserva-2";
const SEED_PRODUTO_ID = "e2e-caixa-inline-produto";

const PRODUTO_PRICE = 500; // $5.00 CAD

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
          precoAdulto: { integerValue: 2500 }, // $25.00 — 1 adulto → aPagar = $25.00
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

async function seedProduto(): Promise<void> {
  const now = new Date().toISOString();
  await fetch(
    `${EVENTOS_BASE}/${SEED_EVENTO_ID}/produtos/${SEED_PRODUTO_ID}` +
      `?updateMask.fieldPaths=name&updateMask.fieldPaths=category` +
      `&updateMask.fieldPaths=price&updateMask.fieldPaths=remaining` +
      `&updateMask.fieldPaths=createdAt&updateMask.fieldPaths=createdBy` +
      `&updateMask.fieldPaths=updatedAt`,
    {
      method: "PATCH",
      headers: {
        Authorization: "Bearer owner",
        "Content-Type": "application/json",
      },
      body: JSON.stringify({
        fields: {
          name: { stringValue: "Pudim E2E" },
          category: { stringValue: "sobremesa" },
          price: { integerValue: PRODUTO_PRICE },
          remaining: { integerValue: -1 }, // ilimitado
          createdAt: { timestampValue: now },
          createdBy: { stringValue: "e2e-seed" },
          updatedAt: { timestampValue: now },
        },
      }),
    },
  );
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

// R2-B4: clearAllEventos não faz cascade em subcoleção produtos — limpar explicitamente.
async function clearProdutos(eventoId: string): Promise<void> {
  const list = await fetch(`${EVENTOS_BASE}/${eventoId}/produtos`, {
    headers: { Authorization: "Bearer owner" },
  });
  if (!list.ok) return;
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

async function clearEventoSemeado(): Promise<void> {
  await clearProdutos(SEED_EVENTO_ID);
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

test.describe("almoço — edição inline e menu de produtos", () => {
  test.use({ role: "almoco" });

  test.beforeAll(async () => {
    const now = new Date().toISOString();
    // L-003: clearAllEventos garante que o evento semeado seja o único
    // ("próximo evento" determinístico — Caixa usa o mais próximo da data atual).
    await clearAllEventos();
    // R2-B4: clearAllEventos não faz cascade em produtos — limpar explicitamente.
    await clearProdutos(SEED_EVENTO_ID);
    await seedEvento();
    await seedReserva(SEED_RESERVA_ID, "Inline E2E", now);
    await seedReserva(SEED_RESERVA_2_ID, "Exclusividade E2E", now);
    await seedProduto();
  });

  test.afterAll(clearEventoSemeado);

  test("edição inline + menu 1-clique + Salvar reflete no snapshot", async ({
    authedPage: page,
  }) => {
    await page.goto("/almoco/caixa");
    // Aguarda snapshot vivo antes de interagir (W4 / CriticReview caixa-tabela)
    await expect(page.getByText("Inline E2E")).toBeVisible({ timeout: 10000 });

    // Abre editor inline da reserva semeada
    const row1 = page.getByRole("row").filter({ hasText: "Inline E2E" });
    await row1.getByRole("button", { name: "Editar reserva" }).click();

    // Botão do produto aparece no menu 1-clique
    const produtoBtn = page.getByRole("button", {
      name: "Adicionar Pudim E2E",
    });
    await expect(produtoBtn).toBeVisible({ timeout: 5000 });

    // 1º clique → badge ×1; preview A pagar: $25.00 + $5.00 = $30.00
    // Escopado ao .edicao-apagar: o valor também aparece no "Total dos itens"
    // do resumo unificado do editor (mesma soma sem pagamentos).
    await produtoBtn.click();
    await expect(page.getByText("×1")).toBeVisible({ timeout: 3000 });
    const edicaoTr = page.locator("tr.tr-edicao");
    const apagarPreview = edicaoTr.locator(".edicao-apagar");
    await expect(apagarPreview).toContainText("$30.00", { timeout: 3000 });

    // 2º clique → badge ×2; preview: $25.00 + $10.00 = $35.00
    await produtoBtn.click();
    await expect(page.getByText("×2")).toBeVisible({ timeout: 3000 });
    await expect(apagarPreview).toContainText("$35.00", { timeout: 3000 });

    // Salvar
    await page.getByRole("button", { name: "Salvar", exact: true }).click();

    // Aguarda o editor fechar ANTES de checar a linha colapsada: sem isso,
    // row1 (filtro por texto) pode ambiguar entre a linha colapsada e o
    // tr-edicao ainda fechando — que agora carrega mais conteúdo (bloco de
    // correção inline do VinculoPessoaControl, P11) e pode levar um instante
    // a mais para desmontar do que antes.
    await expect(page.locator("tr.tr-edicao")).toHaveCount(0, {
      timeout: 5000,
    });

    // Snapshot reflete: linha da tabela mostra $35.00 (sem reload)
    await expect(row1.getByText("$35.00")).toBeVisible({ timeout: 8000 });
  });

  test("exclusividade dirty: edição suja recusa abrir outra linha", async ({
    authedPage: page,
  }) => {
    await page.goto("/almoco/caixa");
    await expect(page.getByText("Inline E2E")).toBeVisible({ timeout: 10000 });
    await expect(page.getByText("Exclusividade E2E")).toBeVisible({
      timeout: 5000,
    });

    // Abre editor da primeira reserva
    const row1 = page.getByRole("row").filter({ hasText: "Inline E2E" });
    await row1.getByRole("button", { name: "Editar reserva" }).click();

    // Torna sujo: nome/contato saíram do editor inline (P11 — identidade vem
    // da Pessoa vinculada, correção mora em VinculoPessoaControl e não conta
    // pra reservaDraftDirty). Adicionar um produto via menu 1-clique muda
    // productItems, que reservaDraftDirty rastreia.
    const produtoBtn = page.getByRole("button", {
      name: "Adicionar Pudim E2E",
    });
    await expect(produtoBtn).toBeVisible({ timeout: 5000 });
    // Badge ×N: não fixar N — a reserva é compartilhada com o teste anterior
    // ("edição inline + Salvar") na mesma suíte, então a quantidade
    // já-persistida do produto pode ser > 0 antes deste clique.
    const badge = page.getByText(/×\d+/);
    await produtoBtn.click();
    await expect(badge).toBeVisible({ timeout: 3000 });
    const badgeTextAntes = await badge.textContent();

    // Tenta abrir editor de outra linha
    const row2 = page.getByRole("row").filter({ hasText: "Exclusividade E2E" });
    await row2.getByRole("button", { name: "Editar reserva" }).click();

    // Abertura recusada: o editor da primeira linha continua aberto (mesmo
    // badge de antes persiste); a segunda linha nunca chegou a abrir.
    await expect(produtoBtn).toBeVisible({ timeout: 3000 });
    await expect(badge).toHaveText(badgeTextAntes ?? "");
    await expect(
      row1.getByRole("button", { name: "Fechar edição" }),
    ).toBeVisible();
    await expect(
      row2.getByRole("button", { name: "Editar reserva" }),
    ).toBeVisible();
  });

  test("menu 1-clique na criação de reserva (Reservador)", async ({
    authedPage: page,
  }) => {
    await page.goto(`/almoco/eventos/${SEED_EVENTO_ID}/reservas/novo`);

    // Preenche o nome (primeiro input texto da página) e resolve o vínculo —
    // P11: pessoaId passou a ser obrigatório na criação, "Criar reserva"
    // fica desabilitado até uma Pessoa ser selecionada/criada no picker.
    await page.locator('input[type="text"]').first().fill("Novo E2E Produto");
    await page
      .getByRole("button", { name: 'Criar "Novo E2E Produto"' })
      .click();

    // Menu 1-clique do produto — mesmo componente ReservaItemsEditor refatorado
    const produtoBtn = page.getByRole("button", {
      name: "Adicionar Pudim E2E",
    });
    await expect(produtoBtn).toBeVisible({ timeout: 5000 });
    await produtoBtn.click();
    await expect(page.getByText("×1")).toBeVisible({ timeout: 3000 });

    // Submete
    await page.getByRole("button", { name: "Criar reserva" }).click();

    // Redireciona para lista de reservas; reserva persiste com o produto.
    // exact:true: o snackbar "Pessoa "Novo E2E Produto" criada e vinculada."
    // (disparado ao criar a Pessoa no picker) pode continuar visível por
    // alguns segundos (AUTO_CLOSE_MS) e contém o nome como substring — sem
    // exact, ambiguaria com o card da reserva na lista.
    await expect(page).toHaveURL(/\/reservas\/?$/, { timeout: 8000 });
    await expect(
      page.getByText("Novo E2E Produto", { exact: true }),
    ).toBeVisible({
      timeout: 8000,
    });
  });
});
