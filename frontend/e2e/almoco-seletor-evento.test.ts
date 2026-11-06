import { expect, type Page } from "@playwright/test";
import { test } from "./fixtures/index.ts";
import { EMULATOR_FIRESTORE, PROJECT_ID } from "./users.ts";
import { seedPessoa } from "./global-setup.ts";

/**
 * Smoke E2E do seletor de evento nas telas do Almoço (feature
 * almoco-seletor-evento, BR-ALM-CXA-024..026): Caixa, Cozinha, Folha de
 * takeout, Reservas de um evento e o atalho /almoco/reservas.
 *
 * Seed do happy-path (datas relativas a hoje, com margem de fuso):
 *   P (−3, o evento padrão: o mais próximo de hoje), F (+12), V (−120, fora
 *   da janela de 90 dias). Reserva de Ana em P e de Bruno em F (takeout, pote).
 *
 * Strings: literais idênticos às constantes MSG_* de src/lib/eventoSelecao.ts
 * (nenhum e2e importa de $lib: o alias é do Vite, não do runner do Playwright).
 *
 * O seletor é sempre localizado por getByLabel("Evento", { exact: true }); sem
 * `exact` o Playwright casa por substring e colide com a tabela "Reservas do
 * evento", o "Carregando evento…" e o link "Voltar — Evento".
 *
 * Pré-requisito: `just all` rodando (emulators + api + dev).
 */

// Literais de src/lib/eventoSelecao.ts
const MSG_EVENTO_NAO_ENCONTRADO =
  "Evento não encontrado. Escolha um evento no seletor.";
const MSG_SEM_EVENTOS = "Nenhum evento cadastrado.";
const MSG_TROCA_RECUSADA =
  "Salve ou descarte as alterações não salvas antes de trocar de evento.";
const MSG_ERRO_EVENTOS =
  "Não foi possível carregar os eventos. Recarregue a página.";

const EVENTOS_BASE = `${EMULATOR_FIRESTORE}/v1/projects/${PROJECT_ID}/databases/(default)/documents/eventos`;
const P = "e2e-sel-passado";
const F = "e2e-sel-futuro";
const V = "e2e-sel-velho";
const PESSOA_ANA = "e2e-pessoa-sel-ana";
const PESSOA_BRUNO = "e2e-pessoa-sel-bruno";
const PESSOA_CARLA = "e2e-pessoa-sel-carla";
const PESSOA_DAVI = "e2e-pessoa-sel-davi";
const ANA = "Ana Seletor E2E";
const BRUNO = "Bruno Seletor E2E";
const CARLA = "Carla Seletor E2E";
const DAVI = "Davi Seletor E2E";

const AUTH = {
  Authorization: "Bearer owner",
  "Content-Type": "application/json",
};

function dataOffset(dias: number): string {
  const d = new Date();
  d.setDate(d.getDate() + dias);
  return d.toISOString().slice(0, 10);
}

function br(iso: string): string {
  const [y, m, d] = iso.split("-");
  return `${d}/${m}/${y}`;
}

const DATA_P = dataOffset(-3);
const DATA_F = dataOffset(12);
const DATA_V = dataOffset(-120);

type Fields = Record<string, unknown>;

async function patch(url: string, fields: Fields): Promise<void> {
  const mask = Object.keys(fields)
    .map((k) => `updateMask.fieldPaths=${k}`)
    .join("&");
  const res = await fetch(`${url}?${mask}`, {
    method: "PATCH",
    headers: AUTH,
    body: JSON.stringify({ fields }),
  });
  if (!res.ok) throw new Error(`seed ${url}: ${res.status}`);
}

async function seedEvento(id: string, date: string): Promise<void> {
  const now = new Date().toISOString();
  await patch(`${EVENTOS_BASE}/${id}`, {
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
  });
}

async function seedReserva(
  eventoId: string,
  id: string,
  pessoaId: string,
  categoria: "adulto" | "pote",
): Promise<void> {
  const now = new Date().toISOString();
  await patch(`${EVENTOS_BASE}/${eventoId}/reservas/${id}`, {
    pessoaId: { stringValue: pessoaId },
    items: {
      arrayValue: {
        values: [
          {
            mapValue: {
              fields: {
                type: { stringValue: "tradicional" },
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
    checkedInAt: { nullValue: null },
    createdAt: { timestampValue: now },
    createdBy: { stringValue: "e2e-seed" },
    updatedAt: { timestampValue: now },
  });
}

async function seedBase(): Promise<void> {
  await clearAllEventos();
  await seedEvento(P, DATA_P);
  await seedEvento(F, DATA_F);
  await seedEvento(V, DATA_V);
  // As quatro Pessoas existem antes de qualquer reserva: o nome na tabela do
  // Caixa vem da resolução de identidade (api.getPessoa).
  await seedPessoa(PESSOA_ANA, ANA, "");
  await seedPessoa(PESSOA_BRUNO, BRUNO, "");
  await seedPessoa(PESSOA_CARLA, CARLA, "");
  await seedPessoa(PESSOA_DAVI, DAVI, "");
  await seedReserva(P, "e2e-sel-r-ana", PESSOA_ANA, "adulto");
  await seedReserva(F, "e2e-sel-r-bruno", PESSOA_BRUNO, "pote");
}

async function setPools(eventoId: string, valor: number | null): Promise<void> {
  const v = valor === null ? { nullValue: null } : { integerValue: valor };
  await patch(`${EVENTOS_BASE}/${eventoId}`, {
    tradicionalWalkinRemaining: v,
    simplesWalkinRemaining: v,
    veganWalkinRemaining: v,
  });
}

// Limpa TODOS os eventos do emulador (+ reservas e produtos de cada um): o
// evento padrão depende da coleção inteira (L-003).
async function clearAllEventos(): Promise<void> {
  const list = await fetch(EVENTOS_BASE, {
    headers: { Authorization: "Bearer owner" },
  });
  if (!list.ok) return;
  const { documents } = (await list.json()) as {
    documents?: Array<{ name: string }>;
  };
  for (const ev of documents ?? []) {
    for (const sub of ["reservas", "produtos"]) {
      const res = await fetch(`${EMULATOR_FIRESTORE}/v1/${ev.name}/${sub}`, {
        headers: { Authorization: "Bearer owner" },
      });
      if (!res.ok) continue;
      const { documents: docs } = (await res.json()) as {
        documents?: Array<{ name: string }>;
      };
      for (const d of docs ?? []) {
        await fetch(`${EMULATOR_FIRESTORE}/v1/${d.name}`, {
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

const seletor = (page: Page) => page.getByLabel("Evento", { exact: true });
const tabelaCaixa = (page: Page) =>
  page.getByRole("table", { name: "Reservas do evento" });
const avisoNaoPadrao = (page: Page) =>
  page.getByText(/não no evento mais próximo/);

// ─── Matriz de acesso ──────────────────────────────────────────────────────────

for (const role of ["sem-role", "atendente"] as const) {
  test.describe(`almoco-seletor-evento — ${role}`, () => {
    test.use({ role });

    test("não acessa Caixa, Cozinha, Folha nem Reservas com ?evento", async ({
      authedPage: page,
    }) => {
      await page.goto(`/almoco/caixa?evento=${P}`);
      await expect(page).not.toHaveURL(/\/almoco\/caixa/);
      await page.goto(`/almoco/cozinha?evento=${P}`);
      await expect(page).not.toHaveURL(/\/almoco\/cozinha/);
      await page.goto(`/almoco/folha-takeout?evento=${P}`);
      await expect(page).not.toHaveURL(/\/almoco\/folha-takeout/);
      await page.goto(`/almoco/eventos/${P}/reservas`);
      await expect(page).not.toHaveURL(/\/almoco\/eventos\/.*\/reservas/);
    });
  });
}

test.describe("almoco-seletor-evento — gestao", () => {
  test.use({ role: "gestao" });

  test("acessa o Caixa com ?evento", async ({ authedPage: page }) => {
    await page.goto(`/almoco/caixa?evento=${P}`);
    await expect(page).toHaveURL(/\/almoco\/caixa/);
    await expect(seletor(page)).toBeVisible();
  });
});

// ─── Happy-path (almoco) ────────────────────────────────────────────────────────

test.describe.serial("almoco-seletor-evento — fluxo almoco", () => {
  test.use({ role: "almoco" });

  test.beforeAll(seedBase);
  test.afterAll(clearAllEventos);

  test("matriz: almoco acessa as quatro telas com ?evento", async ({
    authedPage: page,
  }) => {
    for (const rota of [
      `/almoco/caixa?evento=${P}`,
      `/almoco/cozinha?evento=${P}`,
      `/almoco/folha-takeout?evento=${P}`,
      `/almoco/eventos/${P}/reservas`,
    ]) {
      await page.goto(rota);
      await expect(page).toHaveURL(new RegExp(rota.replace("?", "\\?")));
      await expect(seletor(page)).toBeVisible({ timeout: 10000 });
    }
  });

  test("1. Caixa abre no evento padrão", async ({ authedPage: page }) => {
    await page.goto("/almoco/caixa");
    await expect(seletor(page)).toHaveValue(P, { timeout: 10000 });
    await expect(seletor(page).locator(`option[value="${P}"]`)).toHaveCount(1);
    await expect(seletor(page).locator(`option[value="${F}"]`)).toHaveCount(1);
    await expect(seletor(page).locator(`option[value="${V}"]`)).toHaveCount(0);
    await expect(tabelaCaixa(page).getByText(ANA)).toBeVisible({
      timeout: 10000,
    });
    await expect(tabelaCaixa(page).getByText(BRUNO)).toHaveCount(0);
    await expect(avisoNaoPadrao(page)).toHaveCount(0);
    expect(page.url()).not.toContain("evento=");
  });

  test("2. Caixa troca de evento: URL, aviso e links", async ({
    authedPage: page,
  }) => {
    await page.goto("/almoco/caixa");
    await expect(tabelaCaixa(page).getByText(ANA)).toBeVisible({
      timeout: 10000,
    });
    await seletor(page).selectOption(F);
    await expect(tabelaCaixa(page).getByText(BRUNO)).toBeVisible({
      timeout: 10000,
    });
    await expect(tabelaCaixa(page).getByText(ANA)).toHaveCount(0);
    await expect(page).toHaveURL(new RegExp(`\\?evento=${F}`));
    await expect(
      page.getByText(
        `Você está no evento de ${br(DATA_F)}, não no evento mais próximo de hoje (${br(DATA_P)}).`,
      ),
    ).toBeVisible();
    await expect(
      page.getByRole("link", { name: /Folha de takeout/ }),
    ).toHaveAttribute("href", `/almoco/folha-takeout?evento=${F}`);
    await expect(
      page.getByRole("link", { name: /Relatório financeiro/ }),
    ).toHaveAttribute("href", `/almoco/relatorio-financeiro?evento=${F}`);
  });

  test("3. Caixa: listeners do evento anterior não vazam", async ({
    authedPage: page,
  }) => {
    await page.goto(`/almoco/caixa?evento=${F}`);
    await expect(tabelaCaixa(page).getByText(BRUNO)).toBeVisible({
      timeout: 10000,
    });
    await seletor(page).selectOption(P);
    await expect(tabelaCaixa(page).getByText(ANA)).toBeVisible({
      timeout: 10000,
    });

    // (a) Davi em P chega ao vivo: o listener de P está vivo.
    await seedReserva(P, "e2e-sel-r-davi", PESSOA_DAVI, "adulto");
    await expect(tabelaCaixa(page).getByText(DAVI)).toBeVisible({
      timeout: 10000,
    });
    // (b) Carla em F: se o listener de F tivesse vazado, entraria em reservasRaw.
    await seedReserva(F, "e2e-sel-r-carla", PESSOA_CARLA, "adulto");
    // (c) Barreira que não reescreve reservasRaw: o doc de P (pools = 7). Os
    // listeners do mesmo cliente compartilham um watch stream; quando o chip
    // T: 7 aparece, qualquer snapshot do commit (b) já teria sido aplicado.
    await setPools(P, 7);
    await expect(page.getByTitle("Walk-in Tradicional")).toContainText("T: 7", {
      timeout: 10000,
    });
    // (d) Carla não está na tabela de P; Ana e Davi estão.
    await expect(page.getByText(CARLA)).toHaveCount(0);
    await expect(tabelaCaixa(page).getByText(ANA)).toBeVisible();
    await expect(tabelaCaixa(page).getByText(DAVI)).toBeVisible();
    // (e) P volta a véspera (pools null) para os passos seguintes.
    await setPools(P, null);
  });

  test("4. Caixa: F5 mantém o evento", async ({ authedPage: page }) => {
    await page.goto(`/almoco/caixa?evento=${F}`);
    await expect(tabelaCaixa(page).getByText(BRUNO)).toBeVisible({
      timeout: 10000,
    });
    await page.reload();
    await expect(seletor(page)).toHaveValue(F, { timeout: 10000 });
    await expect(tabelaCaixa(page).getByText(BRUNO)).toBeVisible({
      timeout: 10000,
    });
  });

  test("5. Caixa: troca recusada com walk-in sujo, aberto ou recolhido", async ({
    authedPage: page,
  }) => {
    await page.goto(`/almoco/caixa?evento=${F}`);
    await expect(tabelaCaixa(page).getByText(BRUNO)).toBeVisible({
      timeout: 10000,
    });
    await page
      .getByRole("button", { name: "+ Novo pedido", exact: true })
      .click();
    await page
      .locator("tr.tr-walkin + tr")
      .locator('input[type="text"]')
      .first()
      .fill("Rascunho Seletor");

    await seletor(page).selectOption(P);
    await expect(page.getByText(MSG_TROCA_RECUSADA)).toBeVisible();
    await expect(seletor(page)).toHaveValue(F);
    await expect(page).toHaveURL(new RegExp(`\\?evento=${F}`));

    // Walk-in recolhido (R2-B1): o nome continua no botão e a troca segue recusada.
    await page.locator("tr.tr-walkin .walkin-nome-btn").first().click();
    await expect(page.locator("tr.tr-walkin + tr")).toHaveCount(0);
    await expect(
      page.locator("tr.tr-walkin .walkin-nome-btn").first(),
    ).toHaveText("Rascunho Seletor");
    await seletor(page).selectOption(P);
    await expect(page.getByText(MSG_TROCA_RECUSADA)).toBeVisible();
    await expect(seletor(page)).toHaveValue(F);
    await expect(page).toHaveURL(new RegExp(`\\?evento=${F}`));
  });

  test("5b. Caixa: fundo de caixa sujo recusa a troca e Descartar libera", async ({
    authedPage: page,
  }) => {
    await page.goto(`/almoco/caixa?evento=${F}`);
    await expect(
      page.getByRole("heading", { name: "Fundo de Caixa" }),
    ).toBeVisible({ timeout: 10000 });
    await page.getByRole("spinbutton", { name: "$20 fundo inicial" }).fill("5");

    await seletor(page).selectOption(P);
    await expect(page.getByText(MSG_TROCA_RECUSADA)).toBeVisible();
    await expect(seletor(page)).toHaveValue(F);
    await expect(page).toHaveURL(new RegExp(`\\?evento=${F}`));

    // Descartar: o campo volta ao valor salvo, o botão some e a troca é aceita.
    await page.getByRole("button", { name: "Descartar" }).click();
    await expect(
      page.getByRole("spinbutton", { name: "$20 fundo inicial" }),
    ).toHaveValue("0");
    await expect(page.getByRole("button", { name: "Descartar" })).toHaveCount(
      0,
    );
    await seletor(page).selectOption(P);
    await expect(page).toHaveURL(new RegExp(`\\?evento=${P}`), {
      timeout: 10000,
    });
    await expect(tabelaCaixa(page).getByText(ANA)).toBeVisible({
      timeout: 10000,
    });
  });

  test("6. Caixa: indicado fora da janela, inexistente e vazio", async ({
    authedPage: page,
  }) => {
    await page.goto(`/almoco/caixa?evento=${V}`);
    await expect(seletor(page)).toHaveValue(V, { timeout: 10000 });
    await expect(
      page.getByText(
        `Você está no evento de ${br(DATA_V)}, não no evento mais próximo de hoje (${br(DATA_P)}).`,
      ),
    ).toBeVisible();

    await page.goto(`/almoco/caixa?evento=nao-existe`);
    await expect(page.getByText(MSG_EVENTO_NAO_ENCONTRADO)).toBeVisible({
      timeout: 10000,
    });
    await expect(tabelaCaixa(page)).toHaveCount(0);
    await expect(page.locator(".snackbar-host")).toHaveCount(0);
    await expect(seletor(page)).toHaveValue("");

    await page.goto(`/almoco/caixa?evento=`);
    await expect(seletor(page)).toHaveValue(P, { timeout: 10000 });
  });

  test("7. Dividir reserva volta ao Caixa no mesmo evento", async ({
    authedPage: page,
  }) => {
    await page.goto(`/almoco/caixa?evento=${F}`);
    const linhaBruno = page.getByRole("row", { name: new RegExp(BRUNO) });
    await expect(linhaBruno).toBeVisible({ timeout: 10000 });
    await linhaBruno.getByLabel("Dividir reserva").click();
    await expect(page).toHaveURL(/de=caixa/, { timeout: 10000 });
    await page.getByRole("button", { name: "Cancelar" }).click();
    await expect(page).toHaveURL(new RegExp(`/almoco/caixa\\?evento=${F}$`), {
      timeout: 10000,
    });
    await expect(tabelaCaixa(page).getByText(BRUNO)).toBeVisible({
      timeout: 10000,
    });
  });

  test("8. Cozinha: seletor, troca e celular", async ({ authedPage: page }) => {
    await page.goto("/almoco/cozinha");
    await expect(seletor(page)).toHaveValue(P, { timeout: 10000 });
    const tabela = page.getByRole("table", {
      name: "Totais por tipo e categoria",
    });
    // Linha Tradicional, coluna Pote (4ª célula): 0 em P, 1 em F (Bruno).
    const pote = tabela.locator("tbody tr").first().locator("td").nth(3);
    await expect(pote).toHaveText("0", { timeout: 10000 });

    await seletor(page).selectOption(F);
    await expect(page).toHaveURL(new RegExp(`\\?evento=${F}`));
    await expect(pote).toHaveText("1", { timeout: 10000 });

    await page.reload();
    await expect(seletor(page)).toHaveValue(F, { timeout: 10000 });

    await page.setViewportSize({ width: 390, height: 844 });
    await expect(seletor(page)).toBeVisible();
    const box = await seletor(page).boundingBox();
    expect(box).not.toBeNull();
    expect(box!.width).toBeLessThanOrEqual(390);
  });

  test("9. Folha: troca, Atualizar e impressão", async ({
    authedPage: page,
  }) => {
    await page.goto(`/almoco/folha-takeout?evento=${F}`);
    const data = page.locator("p.data");
    await expect(data).toHaveText(br(DATA_F), { timeout: 10000 });
    await expect(page.getByText(BRUNO)).toBeVisible();

    await seletor(page).selectOption(P);
    await expect(data).toHaveText(br(DATA_P), { timeout: 10000 });
    await expect(page.getByText(BRUNO)).toHaveCount(0);
    await expect(page).toHaveURL(new RegExp(`\\?evento=${P}`));

    // Atualizar relê o eventoId em estado, não page.url.
    await page.getByRole("button", { name: "Atualizar" }).click();
    await expect(data).toHaveText(br(DATA_P), { timeout: 10000 });

    // Impressão: em F o aviso existe na tela e some no print.
    await seletor(page).selectOption(F);
    await expect(data).toHaveText(br(DATA_F), { timeout: 10000 });
    await expect(avisoNaoPadrao(page)).toBeVisible();
    await page.emulateMedia({ media: "print" });
    await expect(seletor(page)).toBeHidden();
    await expect(avisoNaoPadrao(page)).toBeHidden();
    await expect(data).toBeVisible();
  });

  test("10. Reservas: atalho, seletor, voltar e aviso único", async ({
    authedPage: page,
  }) => {
    await page.goto("/almoco/reservas");
    await expect(page).toHaveURL(new RegExp(`/almoco/eventos/${P}/reservas$`), {
      timeout: 10000,
    });
    await expect(page.getByText(ANA)).toBeVisible({ timeout: 10000 });

    await seletor(page).selectOption(F);
    await expect(page).toHaveURL(new RegExp(`/almoco/eventos/${F}/reservas$`), {
      timeout: 10000,
    });
    await expect(page.getByText(BRUNO)).toBeVisible({ timeout: 10000 });
    await expect(page.getByText(ANA)).toHaveCount(0);
    // O aviso de evento não padrão aparece uma vez só.
    await expect(avisoNaoPadrao(page)).toHaveCount(1);

    await page.goBack();
    await expect(page).toHaveURL(new RegExp(`/almoco/eventos/${P}/reservas$`), {
      timeout: 10000,
    });
    await expect(page.getByText(ANA)).toBeVisible({ timeout: 10000 });
  });
});

// ─── Recuo, lista vazia e falha de carga ───────────────────────────────────────

test.describe.serial("almoco-seletor-evento — recuo e estados vazios", () => {
  test.use({ role: "almoco" });

  test.afterAll(clearAllEventos);

  test("só V cadastrado: o recuo abre em V", async ({ authedPage: page }) => {
    await clearAllEventos();
    await seedEvento(V, DATA_V);
    await page.goto("/almoco/caixa");
    await expect(seletor(page)).toHaveValue(V, { timeout: 10000 });
    await expect(seletor(page).locator(`option[value="${V}"]`)).toHaveCount(1);
    await page.goto("/almoco/reservas");
    await expect(page).toHaveURL(new RegExp(`/almoco/eventos/${V}/reservas$`), {
      timeout: 10000,
    });
  });

  test("nenhum evento: estados vazios nas quatro telas", async ({
    authedPage: page,
  }) => {
    await clearAllEventos();
    for (const rota of [
      "/almoco/caixa",
      "/almoco/cozinha",
      "/almoco/folha-takeout",
    ]) {
      await page.goto(rota);
      await expect(page.getByText(MSG_SEM_EVENTOS)).toBeVisible({
        timeout: 10000,
      });
    }
    await page.goto("/almoco/reservas");
    await expect(page).toHaveURL(/\/almoco\/eventos$/, { timeout: 10000 });
  });

  test("falha ao carregar eventos: Caixa e Cozinha não ficam no spinner", async ({
    authedPage: page,
  }) => {
    await page.route("**/api/v1/almoco/eventos", (route) =>
      route.fulfill({
        status: 500,
        contentType: "application/json",
        body: JSON.stringify({ error: "erro interno" }),
      }),
    );
    for (const rota of ["/almoco/caixa", "/almoco/cozinha"]) {
      await page.goto(rota);
      await expect(page.getByText(MSG_ERRO_EVENTOS)).toBeVisible({
        timeout: 10000,
      });
    }
  });
});
