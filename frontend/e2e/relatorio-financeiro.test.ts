import { test as base, expect } from "@playwright/test";
import { test } from "./fixtures/index.ts";
import { EMULATOR_FIRESTORE, PROJECT_ID } from "./users.ts";
import { seedPessoa } from "./global-setup.ts";

/**
 * Smoke E2E do relatório financeiro do Almoço (feature
 * almoco-relatorio-financeiro, BR-ALM-CXA-019..023).
 *
 * Cobre:
 *  - Matriz de acesso do route group (print): herda o gate de auth e o guard
 *    de papel de (print)/almoco/+layout.svelte (mesmo da folha de takeout).
 *  - Happy-path (almoco) com 2 eventos (passado e futuro) e 3 reservas:
 *    evento padrão = mais recente <= hoje, seções por forma com subtotais,
 *    fundo de caixa, pendências (inclui "paga parcialmente" e "Chegou?"),
 *    troca de evento via seletor (?evento=), Atualizar mantendo a escolha
 *    (replaceState não atualiza page.url) e impressão ocultando a toolbar.
 *  - Pontos de entrada: card no hub e link no Caixa.
 *
 * Todas as asserções de conteúdo são escopadas pela region da seção e por
 * linha — nunca getByText("$X") solto (a region Dinheiro contém também o
 * bloco aninhado de fundo de caixa, que repete valores).
 *
 * Pré-requisito: `just all` rodando (emulators + api + dev).
 */

const EVENTOS_BASE = `${EMULATOR_FIRESTORE}/v1/projects/${PROJECT_ID}/databases/(default)/documents/eventos`;
const EVENTO_PASSADO = "e2e-relfin-passado";
const EVENTO_FUTURO = "e2e-relfin-futuro";
const PESSOA_ANA = "e2e-pessoa-relfin-ana";
const PESSOA_BRUNO = "e2e-pessoa-relfin-bruno";
const PESSOA_CARLA = "e2e-pessoa-relfin-carla";
const NOME_ANA = "Ana Relfin E2E";
const NOME_BRUNO = "Bruno Relfin E2E";
const NOME_CARLA = "Carla Relfin E2E";
const TEL_BRUNO = "+15145550177";
const TEL_CARLA = "+15145550178";

const AUTH = {
  Authorization: "Bearer owner",
  "Content-Type": "application/json",
};

function dataOffset(dias: number): string {
  const d = new Date();
  d.setDate(d.getDate() + dias);
  return d.toISOString().slice(0, 10);
}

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

async function seedEvento(
  id: string,
  date: string,
  extra: Fields = {},
): Promise<void> {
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
    ...extra,
  });
}

function pagamentos(lista: Array<{ method: string; amount: number }>): Fields {
  return {
    arrayValue: {
      values: lista.map((p) => ({
        mapValue: {
          fields: {
            method: { stringValue: p.method },
            amount: { integerValue: p.amount },
          },
        },
      })),
    },
  };
}

async function seedReserva(
  eventoId: string,
  id: string,
  pessoaId: string,
  adultos: number,
  pays: Array<{ method: string; amount: number }>,
  checkedIn: boolean,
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
                categoria: { stringValue: "adulto" },
                quantidade: { integerValue: adultos },
                notes: { stringValue: "" },
              },
            },
          },
        ],
      },
    },
    productItems: { arrayValue: { values: [] } },
    extraCharge: { integerValue: 0 },
    payments: pagamentos(pays),
    checkedInAt: checkedIn ? { timestampValue: now } : { nullValue: null },
    createdAt: { timestampValue: now },
    createdBy: { stringValue: "e2e-seed" },
    updatedAt: { timestampValue: now },
  });
}

async function seedTudo(): Promise<void> {
  // Fundo final = 2 × $20 (4000); inicial não contado; "não inclui" o inicial.
  const zero = { integerValue: 0 };
  const fundoFinal = {
    mapValue: {
      fields: {
        c100: zero,
        c50: zero,
        c20: { integerValue: 2 },
        c10: zero,
        c5: zero,
        c2: zero,
        c1: zero,
        c025: zero,
        c010: zero,
        c005: zero,
      },
    },
  };
  await seedEvento(EVENTO_PASSADO, dataOffset(-3), {
    fundoCaixaFinal: fundoFinal,
    fundoFinalIncluiInicial: { booleanValue: false },
  });
  await seedEvento(EVENTO_FUTURO, dataOffset(7));

  await seedPessoa(PESSOA_ANA, NOME_ANA, "");
  await seedPessoa(PESSOA_BRUNO, NOME_BRUNO, TEL_BRUNO);
  await seedPessoa(PESSOA_CARLA, NOME_CARLA, TEL_CARLA);

  // Ana: quitada (A pagar 0), com check-in.
  await seedReserva(
    EVENTO_PASSADO,
    "e2e-relfin-r-ana",
    PESSOA_ANA,
    2,
    [
      { method: "dinheiro", amount: 2500 },
      { method: "dinheiro", amount: 1000 },
      { method: "square", amount: 1500 },
    ],
    true,
  );
  // Bruno: sem pagamento e sem check-in (A pagar 2500).
  await seedReserva(
    EVENTO_PASSADO,
    "e2e-relfin-r-bruno",
    PESSOA_BRUNO,
    1,
    [],
    false,
  );
  // Carla: parcial (A pagar 1500), com check-in.
  await seedReserva(
    EVENTO_PASSADO,
    "e2e-relfin-r-carla",
    PESSOA_CARLA,
    1,
    [{ method: "square", amount: 1000 }],
    true,
  );
}

// Limpa TODOS os eventos do emulador (+ reservas), como folha-takeout.test.ts.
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

// ─── Matriz de acesso ──────────────────────────────────────────────────────────

base.describe("relatorio-financeiro — sem autenticação", () => {
  base.test("redireciona para /login", async ({ page }) => {
    await page.goto("/almoco/relatorio-financeiro");
    await expect(page).toHaveURL(/\/login/);
  });
});

test.describe("relatorio-financeiro — usuário sem role", () => {
  test.use({ role: "sem-role" });

  test("não acessa o relatório", async ({ authedPage: page }) => {
    await page.goto("/almoco/relatorio-financeiro");
    await expect(page).not.toHaveURL(/\/almoco\/relatorio-financeiro/);
  });
});

test.describe("relatorio-financeiro — usuário atendente", () => {
  test.use({ role: "atendente" });

  test("não acessa o relatório", async ({ authedPage: page }) => {
    await page.goto("/almoco/relatorio-financeiro");
    await expect(page).not.toHaveURL(/\/almoco\/relatorio-financeiro/);
  });
});

test.describe("relatorio-financeiro — usuário gestao (admin)", () => {
  test.use({ role: "gestao" });

  test("acessa o relatório", async ({ authedPage: page }) => {
    await page.goto("/almoco/relatorio-financeiro");
    await expect(page).toHaveURL(/\/almoco\/relatorio-financeiro/);
  });
});

// ─── Happy-path (almoco) ────────────────────────────────────────────────────────

test.describe("relatorio-financeiro — fluxo almoco", () => {
  test.use({ role: "almoco" });

  test.beforeAll(async () => {
    await clearAllEventos();
    await seedTudo();
  });

  test.afterAll(clearAllEventos);

  test("relatório do evento passado, troca de evento, Atualizar e impressão", async ({
    authedPage: page,
  }) => {
    await page.goto("/almoco/relatorio-financeiro");

    // 1. Evento padrão = passado (não o futuro); cabeçalho; sem AppBar.
    await expect(
      page.getByRole("heading", { name: "Relatório financeiro" }),
    ).toBeVisible({ timeout: 10000 });
    await expect(page.getByLabel("Evento")).toHaveValue(EVENTO_PASSADO);
    await expect(page.getByText("Gerado em")).toBeVisible();
    await expect(page.getByRole("button", { name: "Sair" })).toHaveCount(0);

    const dinheiro = page.getByRole("region", { name: "Dinheiro" });
    const square = page.getByRole("region", { name: "Square" });
    const etransfer = page.getByRole("region", { name: "E-transfer" });
    const fundo = page.getByRole("region", { name: "Fundo de caixa" });
    const pendencias = page.getByRole("region", { name: "Pendências" });

    // 2. Seções por forma.
    await expect(
      dinheiro.getByRole("row", {
        name: new RegExp(`${NOME_ANA}.*\\$25\\.00.*Dinheiro`),
      }),
    ).toBeVisible();
    await expect(
      dinheiro.getByRole("row", {
        name: new RegExp(`${NOME_ANA}.*\\$10\\.00.*Dinheiro`),
      }),
    ).toBeVisible();
    await expect(dinheiro.locator("p.subtotal")).toContainText("$35.00");
    await expect(dinheiro.locator("p.subtotal")).toContainText("2 pagamentos");

    await expect(
      square.getByRole("row", {
        name: new RegExp(`${NOME_ANA}.*\\$15\\.00.*Square`),
      }),
    ).toBeVisible();
    await expect(
      square.getByRole("row", {
        name: new RegExp(`${NOME_CARLA}.*\\$10\\.00.*Square`),
      }),
    ).toBeVisible();
    await expect(square.locator("p.subtotal")).toContainText("$25.00");
    await expect(square.locator("p.subtotal")).toContainText("2 pagamentos");

    await expect(etransfer.getByText("nenhum pagamento")).toBeVisible();
    await expect(etransfer.locator("p.subtotal")).toContainText("$0.00");
    await expect(etransfer.locator("p.subtotal")).toContainText("0 pagamentos");

    await expect(page.locator("p.total-geral")).toContainText("$60.00");

    // 3. Fundo de caixa (region aninhada em Dinheiro).
    await expect(
      fundo.locator(".par", { hasText: "Fundo inicial" }),
    ).toContainText("não contado");
    await expect(
      fundo.locator(".par", { hasText: "Fundo final" }),
    ).toContainText("$40.00");
    await expect(
      fundo.locator(".par", { hasText: "Σ dinheiro" }),
    ).toContainText("$35.00");
    const dif = fundo.locator(".par", { hasText: "Diferença" });
    await expect(dif).toContainText("Sobra");
    await expect(dif).toContainText("$5.00");

    // 4. Pendências: Bruno antes de Carla; Ana ausente.
    const linhas = pendencias.locator("tbody tr");
    await expect(linhas).toHaveCount(2);
    await expect(linhas.nth(0)).toContainText(NOME_BRUNO);
    await expect(linhas.nth(0)).toContainText("+1 (514) 555-0177");
    await expect(linhas.nth(0)).toContainText("$25.00");
    await expect(linhas.nth(0)).toContainText("Não");
    await expect(linhas.nth(1)).toContainText(NOME_CARLA);
    await expect(linhas.nth(1)).toContainText("+1 (514) 555-0178");
    await expect(linhas.nth(1)).toContainText("$15.00");
    await expect(linhas.nth(1)).toContainText("Sim");
    await expect(pendencias.getByText(NOME_ANA)).toHaveCount(0);
    await expect(pendencias.locator("p.subtotal")).toContainText("$40.00");
    await expect(page.locator("p.total-geral")).toContainText("$60.00");

    // 5. Troca para o evento futuro: tudo vazio e ?evento= na URL.
    await page.getByLabel("Evento").selectOption(EVENTO_FUTURO);
    await expect(etransfer.getByText("nenhum pagamento")).toBeVisible();
    await expect(dinheiro.getByText("nenhum pagamento")).toBeVisible();
    await expect(square.getByText("nenhum pagamento")).toBeVisible();
    await expect(pendencias.getByText("nenhuma pendência")).toBeVisible();
    await expect(page).toHaveURL(new RegExp(`\\?evento=${EVENTO_FUTURO}`));

    // 5b. Atualizar mantém o evento escolhido (replaceState não atualiza page.url).
    await page.getByRole("button", { name: "Atualizar" }).click();
    await expect(page.getByLabel("Evento")).toHaveValue(EVENTO_FUTURO);
    await expect(pendencias.getByText("nenhuma pendência")).toBeVisible();

    // 6. Impressão oculta seletor e botão Imprimir.
    await page.emulateMedia({ media: "print" });
    await expect(page.getByRole("button", { name: "Imprimir" })).toBeHidden();
    await expect(page.getByLabel("Evento")).toBeHidden();
  });

  test("?evento= vazio é tratado como ausente (cai no evento padrão)", async ({
    authedPage: page,
  }) => {
    await page.goto("/almoco/relatorio-financeiro?evento=");
    await expect(page.getByLabel("Evento")).toHaveValue(EVENTO_PASSADO, {
      timeout: 10000,
    });
    await expect(page.getByRole("region", { name: "Dinheiro" })).toBeVisible();
  });

  test("pontos de entrada: hub e Caixa abrem o relatório em nova aba", async ({
    authedPage: page,
  }) => {
    await page.goto("/almoco");
    const hub = page.getByRole("link", { name: /Relatório financeiro/ });
    await expect(hub).toHaveAttribute("href", "/almoco/relatorio-financeiro");
    await expect(hub).toHaveAttribute("target", "_blank");

    await page.goto("/almoco/caixa");
    const caixa = page.getByRole("link", { name: /Relatório financeiro/ });
    // O Caixa abre no evento padrão (o passado, em −3) e o link leva o evento.
    await expect(caixa).toHaveAttribute(
      "href",
      `/almoco/relatorio-financeiro?evento=${EVENTO_PASSADO}`,
    );
    await expect(caixa).toHaveAttribute("target", "_blank");
  });
});

// ─── Estados de seleção (sem evento padrão / ?evento desconhecido) ──────────────

test.describe("relatorio-financeiro — estados de seleção", () => {
  test.use({ role: "almoco" });

  test.beforeAll(async () => {
    await clearAllEventos();
    // Só um evento futuro: nenhum evento com data <= hoje.
    await seedEvento(EVENTO_FUTURO, dataOffset(7));
  });

  test.afterAll(clearAllEventos);

  test("sem evento padrão: placeholder, e escolher o único evento carrega (R1-B1)", async ({
    authedPage: page,
  }) => {
    await page.goto("/almoco/relatorio-financeiro");
    await expect(
      page.getByText("Escolha um evento no seletor.", { exact: true }),
    ).toBeVisible({ timeout: 10000 });

    // Seletor no placeholder, não no primeiro evento real.
    const seletor = page.getByLabel("Evento");
    await expect(seletor).toHaveValue("");
    await expect(seletor.locator("option:checked")).toHaveText(
      "Escolha um evento",
    );

    // O evento é a primeira opção real: escolhê-lo tem que disparar change.
    await seletor.selectOption(EVENTO_FUTURO);
    await expect(
      page.getByRole("heading", { name: "Relatório financeiro" }),
    ).toBeVisible();
    await expect(page).toHaveURL(new RegExp(`\\?evento=${EVENTO_FUTURO}`));
  });

  test("?evento desconhecido mostra 'Evento não encontrado'", async ({
    authedPage: page,
  }) => {
    await page.goto("/almoco/relatorio-financeiro?evento=inexistente");
    await expect(
      page.getByText("Evento não encontrado. Escolha um evento no seletor."),
    ).toBeVisible({ timeout: 10000 });
    await expect(page.getByLabel("Evento")).toHaveValue("");
  });
});

// ─── Estados de carga (lista vazia / erro) ──────────────────────────────────────
//
// Interceptados por page.route só em cada teste: nada é apagado no emulador nem
// a API cai de verdade, então a suíte continua idempotente. O glob casa só
// GET /api/v1/almoco/eventos (não /eventos/{id}/reservas).

test.describe("relatorio-financeiro — estados de carga", () => {
  test.use({ role: "almoco" });

  test("zero eventos: 'Nenhum evento cadastrado.'", async ({
    authedPage: page,
  }) => {
    await page.route("**/api/v1/almoco/eventos", (route) =>
      route.fulfill({
        status: 200,
        contentType: "application/json",
        body: "[]",
      }),
    );
    await page.goto("/almoco/relatorio-financeiro");
    await expect(
      page.getByText("Nenhum evento cadastrado.", { exact: true }),
    ).toBeVisible({ timeout: 10000 });
    await expect(page.getByRole("region", { name: "Dinheiro" })).toHaveCount(0);
  });

  test("erro de carga: mensagem pt-BR e Atualizar se recupera", async ({
    authedPage: page,
  }) => {
    await page.route("**/api/v1/almoco/eventos", (route) =>
      route.fulfill({
        status: 500,
        contentType: "application/json",
        body: JSON.stringify({ error: "erro interno" }),
      }),
    );
    await page.goto("/almoco/relatorio-financeiro");
    await expect(
      page.getByText(
        "Não foi possível carregar o relatório. Tente Atualizar.",
        {
          exact: true,
        },
      ),
    ).toBeVisible({ timeout: 10000 });
    await expect(page.getByRole("region", { name: "Dinheiro" })).toHaveCount(0);

    // Remove a interceptação: Atualizar busca de verdade e a página se recupera.
    // Sem eventos no emulador a esta altura (afterAll anterior limpa), o estado
    // final é a lista vazia, não o erro.
    await page.unroute("**/api/v1/almoco/eventos");
    await page.getByRole("button", { name: "Atualizar" }).click();
    await expect(
      page.getByText("Nenhum evento cadastrado.", { exact: true }),
    ).toBeVisible();
  });
});
