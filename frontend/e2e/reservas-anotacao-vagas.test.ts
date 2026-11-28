import type { Page } from "@playwright/test";
import { test, expect } from "./fixtures/index.ts";
import { EMULATOR_FIRESTORE, PROJECT_ID } from "./users.ts";
import { seedPessoa, clearNonFixturePessoas } from "./global-setup.ts";

/**
 * Smoke E2E — anotação da reserva, Nova reserva vazia, chips "N / M vagas",
 * busca na lista de Reservas e anotação no Caixa/Folha de takeout
 * (spec reservas-anotacao-vagas; BR-ALM-RSV-031..034, BR-ALM-CXA-027).
 *
 * Pré-requisito: `just all` rodando (emulators + api + dev). Só role "almoco":
 * a matriz de acesso das rotas tocadas já é coberta nos arquivos de cada tela.
 *
 * Seed por REST (Bearer owner), ids `e2e-anotacao-*`, idempotente: `limpar()`
 * apaga todos os eventos (o Caixa e a Folha abrem o evento ativo mais próximo,
 * então o semeado precisa ser o único — L-003) e as Pessoas não-fixture, e o
 * `beforeEach` re-semeia porque os cenários mutam o estado.
 *
 * Maria carrega um item take-out com `notes` (dado legado de observação por
 * prato) e um item dine-in: a divisão do cenário 6 leva o take-out para a
 * direita, e o lado esquerdo precisa de algum valor efetivo (RSV-020).
 * Omar tem `updatedAt` mais antigo que os outros, para "Omar primeiro" no
 * cenário 4 provar a subida ao topo.
 */

const BASE = `${EMULATOR_FIRESTORE}/v1/projects/${PROJECT_ID}/databases/(default)/documents`;
const EVENTO_ID = "e2e-anotacao-evento";
const H = { Authorization: "Bearer owner", "Content-Type": "application/json" };

const ANOT_MARIA = "chega às 13h\npaga o da mãe também";
const ANOT_JOAO = "<b>negrito</b>";

const MARIA = "Maria Souza E2E Anot";
const OMAR = "Omar Lima E2E Anot";
const JOAO = "João Neto E2E Anot";

type Item = {
  type: string;
  categoria: string;
  quantidade: number;
  notes?: string;
};

const HORA = 3600_000;
const RESERVAS: Array<{
  id: string;
  pessoa: string;
  nome: string;
  contato: string;
  anotacao: string | null;
  ago: number;
  items: Item[];
}> = [
  {
    id: "e2e-anotacao-maria",
    pessoa: "e2e-anotacao-p-maria",
    nome: MARIA,
    contato: "(416) 555-0142",
    anotacao: ANOT_MARIA,
    ago: 1,
    items: [
      {
        type: "tradicional",
        categoria: "takeout-completo",
        quantidade: 1,
        notes: "sem couve",
      },
      { type: "simples", categoria: "adulto", quantidade: 1 },
    ],
  },
  {
    id: "e2e-anotacao-joao",
    pessoa: "e2e-anotacao-p-joao",
    nome: JOAO,
    contato: "",
    anotacao: ANOT_JOAO,
    ago: 2,
    items: [{ type: "simples", categoria: "adulto", quantidade: 1 }],
  },
  {
    id: "e2e-anotacao-omar",
    pessoa: "e2e-anotacao-p-omar",
    nome: OMAR,
    contato: "647 222 3333",
    anotacao: null,
    ago: 3,
    items: [
      { type: "tradicional", categoria: "takeout-completo", quantidade: 1 },
    ],
  },
];

const mask = (campos: string[]) =>
  campos.map((c) => `updateMask.fieldPaths=${c}`).join("&");

async function apagarEventos(): Promise<void> {
  const list = await fetch(`${BASE}/eventos`, { headers: H });
  if (!list.ok) return;
  const { documents } = (await list.json()) as {
    documents?: Array<{ name: string }>;
  };
  for (const ev of documents ?? []) {
    const rs = await fetch(`${EMULATOR_FIRESTORE}/v1/${ev.name}/reservas`, {
      headers: H,
    });
    if (rs.ok) {
      const { documents: rdocs } = (await rs.json()) as {
        documents?: Array<{ name: string }>;
      };
      for (const r of rdocs ?? []) {
        await fetch(`${EMULATOR_FIRESTORE}/v1/${r.name}`, {
          method: "DELETE",
          headers: H,
        });
      }
    }
    await fetch(`${EMULATOR_FIRESTORE}/v1/${ev.name}`, {
      method: "DELETE",
      headers: H,
    });
  }
}

async function limpar(): Promise<void> {
  await apagarEventos();
  await clearNonFixturePessoas(`${BASE}/pessoas`);
}

function itemFields(i: Item) {
  const fields: Record<string, unknown> = {
    type: { stringValue: i.type },
    categoria: { stringValue: i.categoria },
    quantidade: { integerValue: i.quantidade },
  };
  if (i.notes !== undefined) fields.notes = { stringValue: i.notes };
  return { mapValue: { fields } };
}

async function seed(): Promise<void> {
  await limpar();
  const d = new Date();
  d.setDate(d.getDate() + 7); // dentro da janela ativa
  const date = d.toISOString().slice(0, 10);
  const now = new Date().toISOString();

  await fetch(
    `${BASE}/eventos/${EVENTO_ID}?${mask([
      "date",
      "precoAdulto",
      "precoInfantil",
      "precoPote",
      "precoTakeoutCompleto",
      "meatCapacity",
      "veganCapacity",
      "meatRemaining",
      "veganRemaining",
      "createdAt",
      "createdBy",
      "updatedAt",
    ])}`,
    {
      method: "PATCH",
      headers: H,
      body: JSON.stringify({
        fields: {
          date: { stringValue: date },
          precoAdulto: { integerValue: 2500 },
          precoInfantil: { integerValue: 1000 },
          precoPote: { integerValue: 1500 },
          precoTakeoutCompleto: { integerValue: 2300 },
          meatCapacity: { integerValue: 90 },
          veganCapacity: { integerValue: 10 },
          meatRemaining: { integerValue: 9 },
          veganRemaining: { integerValue: 0 },
          createdAt: { timestampValue: now },
          createdBy: { stringValue: "e2e-seed" },
          updatedAt: { timestampValue: now },
        },
      }),
    },
  );

  for (const r of RESERVAS) {
    await seedPessoa(r.pessoa, r.nome, r.contato);
    const ts = new Date(Date.now() - r.ago * HORA).toISOString();
    const campos = [
      "pessoaId",
      "items",
      "productItems",
      "extraCharge",
      "payments",
      "checkedInAt",
      "createdAt",
      "createdBy",
      "updatedAt",
      ...(r.anotacao !== null ? ["anotacao"] : []),
    ];
    await fetch(
      `${BASE}/eventos/${EVENTO_ID}/reservas/${r.id}?${mask(campos)}`,
      {
        method: "PATCH",
        headers: H,
        body: JSON.stringify({
          fields: {
            pessoaId: { stringValue: r.pessoa },
            items: { arrayValue: { values: r.items.map(itemFields) } },
            productItems: { arrayValue: { values: [] } },
            extraCharge: { integerValue: 0 },
            payments: { arrayValue: { values: [] } },
            checkedInAt: { nullValue: null },
            createdAt: { timestampValue: ts },
            createdBy: { stringValue: "e2e-seed" },
            updatedAt: { timestampValue: ts },
            ...(r.anotacao !== null
              ? { anotacao: { stringValue: r.anotacao } }
              : {}),
          },
        }),
      },
    );
  }
}

const LISTA = `/almoco/eventos/${EVENTO_ID}/reservas`;

const nomesNaLista = (page: Page) =>
  page.locator("button.item-btn .nome").allTextContents();

const card = (page: Page, nome: string) =>
  page.locator("button.item-btn", { hasText: nome });

const topo = (page: Page, nome: string) =>
  page
    .locator("header.page-header")
    .getByRole("button", { name: nome, exact: true });

test.describe("almoço — anotação da reserva, vagas e busca", () => {
  test.use({ role: "almoco" });

  test.beforeEach(seed);
  test.afterAll(limpar);

  test("1. chips mostram 'N / M vagas' com acabando e esgotada", async ({
    authedPage: page,
  }) => {
    await page.goto(LISTA);
    const vagas = page.locator(".vagas").first();
    const carne = vagas.locator(".chip", { hasText: "Carne" });
    const vegana = vagas.locator(".chip", { hasText: "Vegana" });
    await expect(carne).toContainText("9 / 90 vagas");
    await expect(carne).toContainText("acabando");
    await expect(vegana).toContainText("0 / 10 vagas");
    await expect(vegana).toContainText("esgotada");

    await page.getByRole("button", { name: "Nova reserva" }).click();
    await expect(page).toHaveURL(/\/reservas\/novo\/?$/);
    const vagasNovo = page.locator(".vagas").first();
    await expect(vagasNovo).toContainText("9 / 90 vagas");
    await expect(vagasNovo).toContainText("0 / 10 vagas");
  });

  test("2. Nova reserva nasce vazia; criar com anotação mostra no card", async ({
    authedPage: page,
  }) => {
    await page.goto(`${LISTA}/novo`);
    await expect(page.getByText(/Nenhum item ainda/)).toBeVisible();

    await page.locator('input[type="text"]').first().fill("Nova Anot E2E");
    await page.getByRole("button", { name: 'Criar "Nova Anot E2E"' }).click();
    await page.getByLabel("Anotação").fill("traz a cadeira de rodas");

    // Pessoa + anotação sozinhas não habilitam: falta prato ou produto.
    const criar = page.getByRole("button", { name: "Criar reserva" });
    await expect(criar).toBeDisabled();

    await page
      .getByRole("button", { name: "Adicionar Simples Adulto" })
      .click();
    await expect(criar).toBeEnabled();
    await criar.click();

    await expect(page).toHaveURL(/\/reservas\/?$/);
    // Asserção sobre o card, não sobre o snackbar (testing.md §7).
    await expect(card(page, "Nova Anot E2E")).toContainText(
      "traz a cadeira de rodas",
    );
  });

  test("3. card mostra a anotação como texto puro; sem Obs. na edição", async ({
    authedPage: page,
  }) => {
    await page.goto(LISTA);
    const maria = card(page, MARIA).locator(".anotacao");
    await expect(maria).toContainText("chega às 13h");
    await expect(maria).toContainText("paga o da mãe também");

    const joao = card(page, JOAO).locator(".anotacao");
    await expect(joao).toContainText("<b>negrito</b>");
    await expect(joao.locator("b")).toHaveCount(0);

    // Omar não tem anotação: o card não ganha o bloco.
    await expect(card(page, OMAR).locator(".anotacao")).toHaveCount(0);

    await card(page, MARIA).click();
    await expect(page).toHaveURL(/\/reservas\/e2e-anotacao-maria/);
    await expect(page.getByLabel("Anotação")).toHaveValue(ANOT_MARIA);
    await expect(page.getByRole("button", { name: /^Obs\./ })).toHaveCount(0);
  });

  test("4. edição suja pela anotação, salvar sobe ao topo, voltar ao original limpa", async ({
    authedPage: page,
  }) => {
    await page.goto(LISTA);
    await card(page, OMAR).click();
    await expect(page).toHaveURL(/\/reservas\/e2e-anotacao-omar/);
    const campo = page.getByLabel("Anotação");
    await campo.fill("levar troco");

    await topo(page, "Descartar").click();
    const dialogo = page.getByRole("alertdialog");
    await expect(dialogo).toContainText("Descartar alterações?");
    await dialogo.getByRole("button", { name: "Continuar editando" }).click();
    await expect(dialogo).toBeHidden();
    await expect(campo).toHaveValue("levar troco");

    await topo(page, "Salvar").click();
    await expect(page).toHaveURL(/\/reservas\/?$/);
    await expect.poll(async () => (await nomesNaLista(page))[0]).toBe(OMAR);
    await expect(card(page, OMAR)).toContainText("levar troco");

    // Apagar e redigitar o mesmo texto = voltou ao original = limpo.
    await card(page, OMAR).click();
    await expect(page).toHaveURL(/\/reservas\/e2e-anotacao-omar/);
    const campo2 = page.getByLabel("Anotação");
    await campo2.fill("");
    await campo2.fill("levar troco");
    await topo(page, "Descartar").click();
    await expect(page).toHaveURL(/\/reservas\/?$/);
    await expect(page.getByRole("alertdialog")).toHaveCount(0);
  });

  test("5. busca por nome, dígitos, acento; estado vazio; limpar; zera ao sair", async ({
    authedPage: page,
  }) => {
    await page.goto(LISTA);
    await expect(card(page, MARIA)).toBeVisible();
    const busca = page.getByLabel("Buscar reservas por nome ou contato");

    await busca.fill("mar");
    await expect
      .poll(async () => (await nomesNaLista(page)).sort())
      .toEqual([MARIA, OMAR]);

    await busca.fill("5550142");
    await expect.poll(() => nomesNaLista(page)).toEqual([MARIA]);

    await busca.fill("joao");
    await expect.poll(() => nomesNaLista(page)).toEqual([JOAO]);

    // Estado vazio: o "x" da barra e o botão do estado vazio têm o mesmo
    // nome acessível, então o locator do estado vazio é escopado ao status.
    await busca.fill("xyz");
    const vazio = page.getByRole("status", {
      name: /Nenhuma reserva encontrada/,
    });
    await expect(vazio).toContainText("Nenhuma reserva encontrada para “xyz”.");
    await vazio.getByRole("button", { name: "Limpar busca" }).click();
    await expect.poll(async () => (await nomesNaLista(page)).length).toBe(3);

    // Limpar pelo "x" da barra.
    await busca.fill("joao");
    await expect.poll(() => nomesNaLista(page)).toEqual([JOAO]);
    await page
      .locator(".busca")
      .getByRole("button", { name: "Limpar busca" })
      .click();
    await expect.poll(async () => (await nomesNaLista(page)).length).toBe(3);

    // Zera ao sair: abrir uma reserva e voltar sem mudanças.
    await busca.fill("maria");
    await expect.poll(() => nomesNaLista(page)).toEqual([MARIA]);
    await card(page, MARIA).click();
    await expect(page).toHaveURL(/\/reservas\/e2e-anotacao-maria/);
    await page.goBack();
    await expect(page).toHaveURL(/\/reservas\/?$/);
    await expect(
      page.getByLabel("Buscar reservas por nome ou contato"),
    ).toHaveValue("");
    await expect.poll(async () => (await nomesNaLista(page)).length).toBe(3);
  });

  test("6. divisão: os dois lados nascem com a anotação e cada um é editável", async ({
    authedPage: page,
  }) => {
    await page.goto(`${LISTA}/e2e-anotacao-maria/dividir`);
    const esq = page.getByLabel("Anotação (original)");
    const dir = page.getByLabel("Anotação (nova)");
    await expect(esq).toHaveValue(ANOT_MARIA);
    await expect(dir).toHaveValue(ANOT_MARIA);

    await dir.fill("só a mãe");
    const qtd = page.getByLabel(
      "Quantidade de tradicional takeout-completo para a nova reserva",
    );
    await qtd.fill("1");
    await qtd.press("Tab");
    await page.getByRole("button", { name: "Confirmar divisão" }).click();

    await expect(page).toHaveURL(/\/reservas\/?$/);
    const cards = card(page, MARIA);
    await expect(cards).toHaveCount(2);
    await expect(
      cards.locator(".anotacao", { hasText: "só a mãe" }),
    ).toHaveCount(1);
    await expect(
      cards.locator(".anotacao", { hasText: "paga o da mãe também" }),
    ).toHaveCount(1);
  });

  test("7. Caixa: linha com title; rascunho sujo recusa trocar; salvar atualiza a linha", async ({
    authedPage: page,
  }) => {
    await page.goto("/almoco/caixa");
    const linhaMaria = page.getByRole("row", { name: new RegExp(MARIA) });
    await expect(linhaMaria).toBeVisible({ timeout: 10000 });
    await expect(linhaMaria.locator(".anotacao-linha")).toHaveAttribute(
      "title",
      ANOT_MARIA,
    );

    const linhaOmar = page.getByRole("row", { name: new RegExp(OMAR) });
    await linhaOmar.getByRole("button", { name: "Editar reserva" }).click();
    const expansao = page.locator(".tr-edicao");
    const campo = expansao.getByLabel("Anotação");
    await campo.fill("troco de vinte");

    // Rascunho sujo: abrir a edição de Maria é recusado e a de Omar continua
    // aberta com o texto digitado (asserção no estado, não no snackbar).
    await linhaMaria.getByRole("button", { name: "Editar reserva" }).click();
    await expect(expansao).toHaveCount(1);
    await expect(expansao.getByLabel("Anotação")).toHaveValue("troco de vinte");

    await expansao.getByRole("button", { name: "Salvar", exact: true }).click();
    await expect(page.locator(".tr-edicao")).toHaveCount(0, { timeout: 10000 });
    await expect(linhaOmar.locator(".anotacao-linha")).toHaveText(
      "troco de vinte",
      { timeout: 10000 },
    );
  });

  test("8. Folha de takeout: anotação sob o nome; célula só 'N completa'", async ({
    authedPage: page,
  }) => {
    await page.goto("/almoco/folha-takeout");
    const linhaMaria = page.getByRole("row", { name: new RegExp(MARIA) });
    await expect(linhaMaria).toBeVisible({ timeout: 10000 });
    await expect(linhaMaria.locator("td.col-nome .anotacao")).toContainText(
      "chega às 13h",
    );
    await expect(linhaMaria).toContainText("1 completa");
    await expect(linhaMaria).not.toContainText("sem couve");
    await expect(linhaMaria).not.toContainText("[");

    // João é só dine-in: a anotação dele não o faz entrar na folha.
    await expect(page.getByRole("row", { name: new RegExp(JOAO) })).toHaveCount(
      0,
    );
  });
});
