import { test, expect } from "./fixtures/index.ts";
import { EMULATOR_FIRESTORE, PROJECT_ID } from "./users.ts";
import { clearNonFixturePessoas, seedPessoa } from "./global-setup.ts";
import {
  buscarNoPicker,
  criarPessoaNoPicker,
  picker,
  ROTULO_CONTATO_CRIACAO,
  seedPessoaBuscavel,
  selecionarSugestao,
  sugestao,
} from "./picker.ts";

/**
 * Smoke E2E do telefone-padrao-busca-final: telefone padronizado (E.164 no
 * banco, formatado na tela) e busca pelos últimos dígitos.
 *
 * Happy-paths (Architect §Smoke):
 *  1. Final do telefone no PessoaPicker (atendimento): digitar `7391` acha a
 *     Pessoa semeada e mostra o contato formatado; `739` não busca.
 *  2. Criar pela omnibar + normalização: "Criar pessoa" → Nome/Contato
 *     pré-preenchidos, o blur formata, a Pessoa nasce normalizada e é achada
 *     pelo final `7392` (prova gravação E.164 + phoneKeyRev).
 *  3. Caixa e folha de take-out (almoco): contato formatado, filtro por
 *     dígitos independente da formatação.
 *  4. Membros — visibilidade por papel: o secretário filtra pelos dígitos do
 *     telefone de filiação; o voluntário NÃO acha por ele, mas acha pelo
 *     contato da Pessoa.
 *  5. Recepção (atendimento): o filtro acha o item pelos dígitos do contato.
 *
 * Pré-requisito: `just all` rodando (emulators + api + dev).
 *
 * Números distintivos: nenhum outro smoke usa os finais 7391/7392/7393 nem
 * os E.164 abaixo (membros.test.ts usa +14165559876 — R2-W6).
 */

const DB = `${EMULATOR_FIRESTORE}/v1/projects/${PROJECT_ID}/databases/(default)/documents`;
const PESSOAS_URL = `${DB}/pessoas`;
const AGENDAMENTOS_URL = `${DB}/agendamentos`;
const MEMBROS_URL = `${DB}/membros`;
const AUDIT_URL = `${DB}/audit`;
const EVENTOS_BASE = `${DB}/eventos`;

async function limparColecao(url: string): Promise<void> {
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

// Apaga TODOS os eventos (+ subcoleção reservas) — o evento semeado fica sendo
// o padrão do Caixa/folha (mesmo padrão de folha-takeout.test.ts).
async function limparEventos(): Promise<void> {
  const list = await fetch(EVENTOS_BASE, {
    headers: { Authorization: "Bearer owner" },
  });
  if (!list.ok) return;
  const { documents } = (await list.json()) as {
    documents?: Array<{ name: string }>;
  };
  for (const ev of documents ?? []) {
    await limparColecao(`${EMULATOR_FIRESTORE}/v1/${ev.name}/reservas`);
    await fetch(`${EMULATOR_FIRESTORE}/v1/${ev.name}`, {
      method: "DELETE",
      headers: { Authorization: "Bearer owner" },
    });
  }
}

async function limparTudo(): Promise<void> {
  await limparEventos();
  await limparColecao(AGENDAMENTOS_URL);
  await limparColecao(MEMBROS_URL);
  await clearNonFixturePessoas(PESSOAS_URL);
  await limparColecao(AUDIT_URL);
}

test.beforeAll(limparTudo);
test.afterAll(limparTudo);

// ─── 1 e 2 · PessoaPicker (atendimento, tela de agendamentos) ────────────────

const FINAL_ID = "e2e-pessoa-final-7391";
const FINAL_NOME = "Final Sete Tres Nove Um";
const FINAL_E164 = "+14165557391";

const CRIADA_NOME = "Criada Pela Omnibar E2E";

test.describe("PessoaPicker — busca pelo final e criação (atendimento)", () => {
  test.use({ role: "atendimento" });

  test("1 · final do telefone acha a Pessoa e mostra o contato formatado", async ({
    authedPage: page,
  }) => {
    // Semeada COM as chaves derivadas (seedPessoa grava só name/contact e a
    // Pessoa ficaria invisível à busca — R1-B3).
    await seedPessoaBuscavel(FINAL_ID, FINAL_NOME, FINAL_E164);

    await page.goto("/atendimento/agendamentos");
    await page
      .getByRole("button", { name: "Novo agendamento", exact: true })
      .click();

    // Os 4 últimos dígitos acham a Pessoa; a sugestão mostra o contato FORMATADO.
    await buscarNoPicker(page, "7391");
    const opcao = sugestao(page, FINAL_NOME);
    await expect(opcao).toBeVisible({ timeout: 10_000 });
    await expect(opcao).toContainText("+1 (416) 555-7391");

    await opcao.click();
    await expect(page.getByText("Vinculado ao catálogo")).toBeVisible();

    // 3 dígitos não viram busca: sem sugestões, com a dica.
    await buscarNoPicker(page, "739");
    await expect(picker(page).getByRole("option")).toHaveCount(0);
    await expect(
      page.getByText(/Digite ao menos 2 letras do nome ou 4 dígitos/),
    ).toBeVisible();
  });

  test("2 · criar pela omnibar normaliza o telefone e a Pessoa é achada pelo final", async ({
    authedPage: page,
  }) => {
    await page.goto("/atendimento/agendamentos");
    await page
      .getByRole("button", { name: "Novo agendamento", exact: true })
      .click();

    await buscarNoPicker(page, CRIADA_NOME);
    await picker(page).getByRole("button", { name: "Criar pessoa" }).click();

    // Nome pré-preenchido; Contato vazio.
    await expect(picker(page).getByLabel("Nome")).toHaveValue(CRIADA_NOME);

    // Digita o contato em formato livre; ao sair do campo mostra o formatado.
    const contato = picker(page).getByLabel(ROTULO_CONTATO_CRIACAO);
    await contato.fill("416 555 7392");
    await contato.blur();
    await expect(contato).toHaveValue("+1 (416) 555-7392");

    await picker(page)
      .getByRole("button", { name: "Criar", exact: true })
      .click();
    await expect(page.getByText("Vinculado ao catálogo")).toBeVisible();

    // Buscar pelo final acha a Pessoa criada — prova que o backend gravou o
    // E.164 e o phoneKeyRev (conferida pelo NOME, não só pelo número).
    await buscarNoPicker(page, "7392");
    const opcao = sugestao(page, CRIADA_NOME);
    await expect(opcao).toBeVisible({ timeout: 10_000 });
    await expect(opcao).toContainText("+1 (416) 555-7392");
    await selecionarSugestao(page, CRIADA_NOME);
  });
});

// ─── 3 · Caixa e folha de take-out (almoco) ──────────────────────────────────

const EVENTO_ID = "e2e-telefone-padrao-evento";
const RESERVA_ID = "e2e-telefone-padrao-reserva";
const CAIXA_PESSOA_ID = "e2e-pessoa-telefone-padrao-caixa";
const CAIXA_NOME = "Caixa Telefone Padrao E2E";
const CAIXA_E164 = "+14165551234";
const CAIXA_FORMATADO = "+1 (416) 555-1234";

async function semearEventoEReserva(): Promise<void> {
  const d = new Date();
  d.setDate(d.getDate() + 7);
  const date = d.toISOString().slice(0, 10);
  const now = new Date().toISOString();
  await fetch(
    `${EVENTOS_BASE}/${EVENTO_ID}?updateMask.fieldPaths=date&updateMask.fieldPaths=precoAdulto&updateMask.fieldPaths=precoInfantil&updateMask.fieldPaths=precoPote&updateMask.fieldPaths=precoTakeoutCompleto&updateMask.fieldPaths=meatCapacity&updateMask.fieldPaths=veganCapacity&updateMask.fieldPaths=meatRemaining&updateMask.fieldPaths=veganRemaining&updateMask.fieldPaths=createdAt&updateMask.fieldPaths=createdBy&updateMask.fieldPaths=updatedAt`,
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

  await seedPessoa(CAIXA_PESSOA_ID, CAIXA_NOME, CAIXA_E164);
  await fetch(
    `${EVENTOS_BASE}/${EVENTO_ID}/reservas/${RESERVA_ID}?updateMask.fieldPaths=pessoaId&updateMask.fieldPaths=items&updateMask.fieldPaths=productItems&updateMask.fieldPaths=extraCharge&updateMask.fieldPaths=payments&updateMask.fieldPaths=checkedInAt&updateMask.fieldPaths=createdAt&updateMask.fieldPaths=createdBy&updateMask.fieldPaths=updatedAt`,
    {
      method: "PATCH",
      headers: {
        Authorization: "Bearer owner",
        "Content-Type": "application/json",
      },
      body: JSON.stringify({
        fields: {
          pessoaId: { stringValue: CAIXA_PESSOA_ID },
          items: {
            arrayValue: {
              values: [
                {
                  mapValue: {
                    fields: {
                      type: { stringValue: "tradicional" },
                      categoria: { stringValue: "pote" },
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
    },
  );
}

test.describe("Caixa e folha de take-out — contato formatado e filtro por dígitos (almoco)", () => {
  test.use({ role: "almoco" });

  test.beforeAll(async () => {
    await limparEventos();
    await semearEventoEReserva();
  });

  test("3 · Caixa mostra o contato formatado e o filtro casa pelos dígitos", async ({
    authedPage: page,
  }) => {
    await page.goto("/almoco/caixa");
    const linha = page.locator(".tr", { hasText: CAIXA_NOME });
    await expect(linha).toBeVisible({ timeout: 10_000 });
    await expect(linha).toContainText(CAIXA_FORMATADO);

    // Filtro por dígitos, independente da formatação gravada.
    const busca = page.getByPlaceholder("Buscar por nome ou contato…");
    await busca.fill("555-1234");
    await expect(linha).toBeVisible();
    await busca.fill("1234");
    await expect(linha).toBeVisible();
    await busca.fill("9999");
    await expect(linha).toBeHidden();
  });

  test("3 · folha de take-out mostra o mesmo contato formatado", async ({
    authedPage: page,
  }) => {
    await page.goto("/almoco/folha-takeout");
    const linha = page.getByRole("row", { name: new RegExp(CAIXA_NOME) });
    await expect(linha).toBeVisible({ timeout: 10_000 });
    await expect(linha).toContainText(CAIXA_FORMATADO);
  });
});

// ─── 4 · Membros — visibilidade por papel ────────────────────────────────────

const MEMBRO_PESSOA_ID = "e2e-pessoa-telefone-padrao-membro";
const MEMBRO_ID = "e2e-telefone-padrao-membro";
const MEMBRO_NOME = "Membro Telefone Padrao E2E";
const MEMBRO_CONTATO = "+14165557001"; // contato da Pessoa
const MEMBRO_TELEFONE = "+15145557002"; // filiação — DISTINTO (L-006)

async function semearMembro(): Promise<void> {
  await seedPessoa(MEMBRO_PESSOA_ID, MEMBRO_NOME, MEMBRO_CONTATO);
  const now = new Date().toISOString();
  await fetch(`${MEMBROS_URL}/${MEMBRO_ID}`, {
    method: "PATCH",
    headers: {
      Authorization: "Bearer owner",
      "Content-Type": "application/json",
    },
    body: JSON.stringify({
      fields: {
        pessoaId: { stringValue: MEMBRO_PESSOA_ID },
        endereco: { stringValue: "" },
        telefone: { stringValue: MEMBRO_TELEFONE },
        dataRegistro: { stringValue: "2020-01-01" },
        renovacoes: { arrayValue: { values: [] } },
        autorizaImagem: { booleanValue: false },
        createdAt: { timestampValue: now },
        createdBy: { stringValue: "e2e-seed" },
        updatedAt: { timestampValue: now },
      },
    }),
  });
}

test.describe("Membros — filtro por telefone respeita o papel", () => {
  test.beforeAll(semearMembro);

  test.describe("secretário", () => {
    test.use({ role: "membros-secretario" });

    test("4 · filtra pelos dígitos do telefone de filiação (e do contato)", async ({
      authedPage: page,
    }) => {
      await page.goto("/membros");
      const card = page.locator(".membro-card", { hasText: MEMBRO_NOME });
      await expect(card).toBeVisible({ timeout: 10_000 });
      // contato da Pessoa aparece formatado
      await expect(card).toContainText("+1 (416) 555-7001");

      const busca = page.getByLabel("Buscar por nome ou telefone");
      await busca.fill("7002"); // final do telefone de filiação
      await expect(card).toBeVisible();
      await busca.fill("7001"); // final do contato da Pessoa
      await expect(card).toBeVisible();
      await busca.fill("1111");
      await expect(card).toBeHidden();
    });
  });

  test.describe("voluntário", () => {
    test.use({ role: "membros-voluntario" });

    test("4 · NÃO acha pelo telefone de filiação, mas acha pelo contato da Pessoa", async ({
      authedPage: page,
    }) => {
      await page.goto("/membros");
      const card = page.locator(".membro-card", { hasText: MEMBRO_NOME });
      await expect(card).toBeVisible({ timeout: 10_000 });

      const busca = page.getByLabel("Buscar por nome ou telefone");
      // Dígitos do campo RESTRITO (BR-MBR-007/009): nunca casa, nem vaza.
      await busca.fill("7002");
      await expect(card).toBeHidden();
      // Dígitos do contato da Pessoa (visível a todos): casa.
      await busca.fill("7001");
      await expect(card).toBeVisible();
    });
  });
});

// ─── 5 · Recepção (atendimento) ──────────────────────────────────────────────

const RECEPCAO_NOME = "Recepcao Telefone Padrao E2E";

test.describe("Recepção — filtro por dígitos do contato (atendimento)", () => {
  test.use({ role: "atendimento" });

  test("5 · o filtro acha o item pelos dígitos do contato", async ({
    authedPage: page,
  }) => {
    await page.goto("/atendimento/recepcao");
    await page.getByRole("button", { name: "Encaixe", exact: true }).click();
    const form = page.locator('form:has-text("Registrar encaixe")');
    await criarPessoaNoPicker(form, {
      nome: RECEPCAO_NOME,
      contato: "416 555 7393",
    });
    await page.getByRole("button", { name: "Registrar", exact: true }).click();

    const card = page.locator(".agendamento-card", { hasText: RECEPCAO_NOME });
    await expect(card).toBeVisible();
    await expect(card).toContainText("+1 (416) 555-7393");

    const filtro = page.getByLabel("Filtrar por nome ou telefone");
    await filtro.fill("7393");
    await expect(card).toBeVisible();
    await filtro.fill("0000");
    await expect(card).toBeHidden();
    // limpar o filtro traz o item de volta
    await filtro.fill("");
    await expect(card).toBeVisible();
  });
});
