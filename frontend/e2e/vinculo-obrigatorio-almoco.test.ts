import { test, expect } from "./fixtures/index.ts";
import { EMULATOR_FIRESTORE, PROJECT_ID } from "./users.ts";
import { seedPessoa } from "./global-setup.ts";

/**
 * Smoke E2E do vínculo obrigatório do Almoço (P11) — cobre os dois
 * happy-paths que a matriz de acesso (já coberta em vinculo-editavel.test.ts,
 * P10 — não repetida aqui) não exercita:
 *
 *   1. Criação bloqueada sem vínculo: em /novo, digitar um nome sem
 *      selecioná-lo no picker mantém "Criar reserva" desabilitado; criar/
 *      selecionar a Pessoa habilita o botão; a reserva criada mostra o nome
 *      da Pessoa na listagem.
 *      ⚠️ O passo "adicionar item de prato primeiro" não é decoração —
 *      sem ele, se o gate de pessoaId algum dia sair do `disabled` (ou for
 *      reordenado por engano), a asserção "desabilitado" passaria pelo
 *      motivo errado (falta de item, não falta de vínculo) e a segunda
 *      ("habilita ao resolver o vínculo") falharia por outra causa (R1-B5,
 *      mesmo formato de achado do EvalReport da P10 para a mensagem de 409).
 *   2. Correção inline no Caixa aparece na tabela sem refresh: corrigir o
 *      nome/telefone da Pessoa vinculada a partir da linha expandida de
 *      edição reflete na própria célula "Nome" da linha, sem reload — só
 *      funciona se `onIdentidadeCorrigida` (Passo 32) regravar o cache de
 *      identidade na hora.
 *
 * Backend real via emulator — sem mock. Pré-requisito: `just all` rodando
 * (emulators + api + dev), ou `just e2e-ci` (sobe/derruba sozinho).
 *
 * ⚠️ Locators escopados ao `.picker-area` / à `tr.tr-edicao` — a página tem
 * outros `input[type="text"]` antes no DOM (armadilha documentada em
 * vinculo-editavel.test.ts:230-236, reaparece aqui na linha expandida do
 * Caixa: ReservaItemsEditor também tem um input de texto, "Cobrança extra").
 */

const EVENTOS_BASE = `${EMULATOR_FIRESTORE}/v1/projects/${PROJECT_ID}/databases/(default)/documents/eventos`;

async function clearCollectionAt(url: string): Promise<void> {
  const list = await fetch(url, { headers: { Authorization: "Bearer owner" } });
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

// ─── Cenário 1: criação bloqueada sem vínculo ──────────────────────────────

const SEED_EVENTO_1_ID = "e2e-vinculo-obrig-novo";

async function seedEvento1(): Promise<void> {
  const d = new Date();
  d.setDate(d.getDate() + 7);
  const date = d.toISOString().slice(0, 10);
  const now = new Date().toISOString();
  await fetch(
    `${EVENTOS_BASE}/${SEED_EVENTO_1_ID}?updateMask.fieldPaths=date&updateMask.fieldPaths=precoAdulto&updateMask.fieldPaths=precoInfantil&updateMask.fieldPaths=precoPote&updateMask.fieldPaths=precoTakeoutCompleto&updateMask.fieldPaths=meatCapacity&updateMask.fieldPaths=veganCapacity&updateMask.fieldPaths=meatRemaining&updateMask.fieldPaths=veganRemaining&updateMask.fieldPaths=createdAt&updateMask.fieldPaths=createdBy&updateMask.fieldPaths=updatedAt`,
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

async function clearEvento1(): Promise<void> {
  await clearCollectionAt(`${EVENTOS_BASE}/${SEED_EVENTO_1_ID}/reservas`);
  await fetch(`${EVENTOS_BASE}/${SEED_EVENTO_1_ID}`, {
    method: "DELETE",
    headers: { Authorization: "Bearer owner" },
  });
}

test.describe("almoço — criação de reserva bloqueada sem vínculo", () => {
  test.use({ role: "almoco" });

  test.beforeAll(async () => {
    await clearEvento1();
    await seedEvento1();
  });
  test.afterAll(clearEvento1);

  test("nome digitado sem selecionar mantém 'Criar reserva' desabilitado; resolver o vínculo habilita e a reserva nasce com o nome da Pessoa", async ({
    authedPage: page,
  }) => {
    const nomePessoa = "Vínculo Obrigatório Novo E2E";

    await page.goto(`/almoco/eventos/${SEED_EVENTO_1_ID}/reservas/novo`);

    // Adiciona um item de prato PRIMEIRO — sem isso o disabled seria
    // acionado pela falta de item, não pela falta de vínculo (R1-B5).
    await page
      .getByRole("button", { name: "Adicionar Simples Adulto" })
      .click();

    // Digita o nome SEM selecionar/criar a Pessoa — pessoaId continua "".
    await page.locator('input[type="text"]').first().fill(nomePessoa);
    await expect(
      page.getByRole("button", { name: "Criar reserva" }),
    ).toBeDisabled();

    // Cria/vincula a Pessoa pelo picker — pessoaId deixa de ser "".
    await page.getByRole("button", { name: "Criar pessoa" }).click();
    await page.getByRole("button", { name: "Criar", exact: true }).click();
    await expect(
      page.getByRole("button", { name: "Criar reserva" }),
    ).toBeEnabled();

    await page.getByRole("button", { name: "Criar reserva" }).click();
    await expect(page).toHaveURL(/\/reservas\/?$/);

    // O card na listagem mostra o nome da Pessoa (join no backend).
    await expect(page.getByText(nomePessoa, { exact: true })).toBeVisible({
      timeout: 10000,
    });
  });
});

// ─── Cenário 2: correção inline no Caixa aparece na tabela sem refresh ─────

const SEED_EVENTO_2_ID = "e2e-vinculo-obrig-caixa";
const SEED_RESERVA_2_ID = "e2e-vinculo-obrig-reserva";
const SEED_PESSOA_2_ID = "e2e-pessoa-vinculo-obrig";

async function seedEvento2(): Promise<void> {
  const d = new Date();
  d.setDate(d.getDate() + 7);
  const date = d.toISOString().slice(0, 10);
  const now = new Date().toISOString();
  await fetch(
    `${EVENTOS_BASE}/${SEED_EVENTO_2_ID}?updateMask.fieldPaths=date&updateMask.fieldPaths=precoAdulto&updateMask.fieldPaths=precoInfantil&updateMask.fieldPaths=precoPote&updateMask.fieldPaths=precoTakeoutCompleto&updateMask.fieldPaths=meatCapacity&updateMask.fieldPaths=veganCapacity&updateMask.fieldPaths=meatRemaining&updateMask.fieldPaths=veganRemaining&updateMask.fieldPaths=createdAt&updateMask.fieldPaths=createdBy&updateMask.fieldPaths=updatedAt`,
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

async function seedReserva2(nome: string): Promise<void> {
  // P11: toda reserva precisa de vínculo — semeia a Pessoa antes.
  await seedPessoa(SEED_PESSOA_2_ID, nome, "");

  const now = new Date().toISOString();
  const reservaUrl =
    `${EVENTOS_BASE}/${SEED_EVENTO_2_ID}/reservas/${SEED_RESERVA_2_ID}` +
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
        pessoaId: { stringValue: SEED_PESSOA_2_ID },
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

async function clearEvento2(): Promise<void> {
  await clearCollectionAt(`${EVENTOS_BASE}/${SEED_EVENTO_2_ID}/reservas`);
  await fetch(`${EVENTOS_BASE}/${SEED_EVENTO_2_ID}`, {
    method: "DELETE",
    headers: { Authorization: "Bearer owner" },
  });
}

test.describe("almoço — correção inline da Pessoa a partir do Caixa", () => {
  test.use({ role: "almoco" });

  const nomeOriginal = "Correção Caixa Obrigatório E2E";

  test.beforeAll(async () => {
    await clearEvento2();
    await seedEvento2();
    await seedReserva2(nomeOriginal);
  });
  test.afterAll(clearEvento2);

  test("corrigir nome/telefone na linha expandida atualiza a célula Nome da própria linha sem reload", async ({
    authedPage: page,
  }) => {
    const nomeCorrigido = "Correção Caixa Obrigatório Corrigida E2E";

    await page.goto(`/almoco/caixa?evento=${SEED_EVENTO_2_ID}`);
    await expect(page.getByText(nomeOriginal)).toBeVisible({
      timeout: 10000,
    });

    // Linha de dados (tr.tr) — só existe 1 reserva semeada neste grupo, então
    // o locator continua único mesmo depois que o nome mudar.
    const dataRow = page.locator("tr.tr");
    await dataRow.getByRole("button", { name: "Editar reserva" }).click();

    // Linha expandida (tr.tr-edicao): VinculoPessoaControl resolveu a
    // identidade (pessoaId === pessoaIdPersistido, sem troca pendente) →
    // bloco de correção inline (TextFields "Nome da pessoa"/"Telefone").
    const edicaoTr = page.locator("tr.tr-edicao");
    await expect(edicaoTr).toBeVisible();
    const campoNome = edicaoTr.getByRole("textbox", {
      name: "Nome da pessoa",
    });
    await expect(campoNome).toHaveValue(nomeOriginal, { timeout: 5000 });

    await campoNome.fill(nomeCorrigido);
    await edicaoTr
      .getByRole("button", { name: "Salvar correção da pessoa" })
      .click();
    await expect(page.getByText("Correção da pessoa salva.")).toBeVisible({
      timeout: 5000,
    });

    // O que importa: a célula Nome da PRÓPRIA linha (tr.tr, não a
    // tr-edicao) reflete o nome novo sem reload — só acontece se
    // onIdentidadeCorrigida regravar o cache de identidade na hora.
    await expect(dataRow.locator(".nome-text")).toHaveText(nomeCorrigido, {
      timeout: 5000,
    });
  });
});
