/**
 * lancamento-almoco.test.ts — smoke dos 9 happy-paths da spec lancamento-almoco
 * (specs/archive/2026-12-04-lancamento-almoco/Architect.md §Smoke). Role `almoco`.
 *
 * Seed por Admin REST (Bearer owner), idempotente: `beforeEach` re-semeia evento, vagas e
 * produtos; `beforeAll` e `afterAll` limpam (inclusive as subcoleções reservas, produtos e
 * compras). A data de "hoje" vem de Toronto (nunca toISOString, que é UTC e vira amanhã à
 * noite). Só o caminho 9 usa evento de hoje; os demais usam +7 dias com vagas semeadas
 * (o gate dos caminhos do Caixa depende de vagas abertas, não da data). Toda navegação leva
 * `?evento=<id>`, porque um evento de hoje remanescente viraria o padrão e quebraria os e2e
 * que abrem /almoco/caixa sem parâmetro.
 */

import { test, expect } from "./fixtures/index.ts";
import { EMULATOR_FIRESTORE, PROJECT_ID } from "./users.ts";
import { criarPessoaNoPicker } from "./picker.ts";
import { seedPessoa } from "./global-setup.ts";

const DOCS = `${EMULATOR_FIRESTORE}/v1/projects/${PROJECT_ID}/databases/(default)/documents`;
const EVENTOS = `${DOCS}/eventos`;
const AUTH = {
  Authorization: "Bearer owner",
  "Content-Type": "application/json",
};
const EV = "e2e-lanc-evento";
const EV_HOJE = "e2e-lanc-hoje";
const EV_HOJE_VAZIO = "e2e-lanc-hoje-vazio";
const TODOS = [EV, EV_HOJE, EV_HOJE_VAZIO];

function dataToronto(offsetDias: number): string {
  const d = new Date(Date.now() + offsetDias * 86_400_000);
  return new Intl.DateTimeFormat("en-CA", {
    timeZone: "America/Toronto",
  }).format(d);
}

const dbl = (n: number) => ({ doubleValue: n });
const int = (n: number) => ({ integerValue: n });

interface EventoSeed {
  id: string;
  dias: number;
  meat?: number;
  pools?: { t: number; s: number; v: number } | null;
  fundoFinalC20?: number;
}

async function seedEvento(e: EventoSeed): Promise<void> {
  const now = new Date().toISOString();
  const fields: Record<string, unknown> = {
    date: { stringValue: dataToronto(e.dias) },
    precoAdulto: int(2500),
    precoInfantil: int(1000),
    precoPote: int(1500),
    precoTakeoutCompleto: int(2300),
    meatCapacity: int(90),
    veganCapacity: int(10),
    meatRemaining: dbl(e.meat ?? 90),
    veganRemaining: dbl(10),
    createdAt: { timestampValue: now },
    createdBy: { stringValue: "e2e-seed" },
    updatedAt: { timestampValue: now },
  };
  if (e.pools) {
    fields.tradicionalWalkinRemaining = dbl(e.pools.t);
    fields.simplesWalkinRemaining = dbl(e.pools.s);
    fields.veganWalkinRemaining = dbl(e.pools.v);
  }
  if (e.fundoFinalC20 !== undefined) {
    const z = [
      "c100",
      "c50",
      "c20",
      "c10",
      "c5",
      "c2",
      "c1",
      "c025",
      "c010",
      "c005",
    ];
    fields.fundoCaixaFinal = {
      mapValue: {
        fields: Object.fromEntries(
          z.map((k) => [k, int(k === "c20" ? e.fundoFinalC20! : 0)]),
        ),
      },
    };
  }
  await fetch(`${EVENTOS}/${e.id}`, {
    method: "PATCH",
    headers: AUTH,
    body: JSON.stringify({ fields }),
  });
}

async function seedProduto(
  evId: string,
  id: string,
  name: string,
  price: number,
): Promise<void> {
  const now = new Date().toISOString();
  await fetch(`${EVENTOS}/${evId}/produtos/${id}`, {
    method: "PATCH",
    headers: AUTH,
    body: JSON.stringify({
      fields: {
        name: { stringValue: name },
        category: { stringValue: "sobremesa" },
        price: int(price),
        remaining: int(-1),
        createdAt: { timestampValue: now },
        createdBy: { stringValue: "e2e-seed" },
        updatedAt: { timestampValue: now },
      },
    }),
  });
}

async function seedReserva(
  evId: string,
  id: string,
  nome: string,
  o: { qtd?: number; checkedIn?: boolean; dinheiro?: number } = {},
): Promise<void> {
  const pessoaId = `e2e-pessoa-${id}`;
  await seedPessoa(pessoaId, nome, "");
  const now = new Date().toISOString();
  await fetch(`${EVENTOS}/${evId}/reservas/${id}`, {
    method: "PATCH",
    headers: AUTH,
    body: JSON.stringify({
      fields: {
        pessoaId: { stringValue: pessoaId },
        anonimo: { booleanValue: false },
        items: {
          arrayValue: {
            values: [
              {
                mapValue: {
                  fields: {
                    type: { stringValue: "tradicional" },
                    categoria: { stringValue: "adulto" },
                    quantidade: int(o.qtd ?? 1),
                  },
                },
              },
            ],
          },
        },
        productItems: { arrayValue: { values: [] } },
        extraCharge: int(0),
        payments: {
          arrayValue: {
            values: o.dinheiro
              ? [
                  {
                    mapValue: {
                      fields: {
                        method: { stringValue: "dinheiro" },
                        amount: int(o.dinheiro),
                      },
                    },
                  },
                ]
              : [],
          },
        },
        checkedInAt: o.checkedIn
          ? { timestampValue: now }
          : { nullValue: null },
        anotacao: { stringValue: "" },
        createdAt: { timestampValue: now },
        createdBy: { stringValue: "e2e-seed" },
        updatedAt: { timestampValue: now },
      },
    }),
  });
}

async function listar(path: string): Promise<string[]> {
  const r = await fetch(`${EMULATOR_FIRESTORE}/v1/${path}`, { headers: AUTH });
  if (!r.ok) return [];
  const { documents } = (await r.json()) as {
    documents?: Array<{ name: string }>;
  };
  return (documents ?? []).map((d) => d.name);
}

async function limpar(): Promise<void> {
  for (const id of TODOS) {
    const base = `projects/${PROJECT_ID}/databases/(default)/documents/eventos/${id}`;
    for (const sub of ["reservas", "produtos", "compras"]) {
      for (const nome of await listar(`${base}/${sub}`)) {
        await fetch(`${EMULATOR_FIRESTORE}/v1/${nome}`, {
          method: "DELETE",
          headers: AUTH,
        });
      }
    }
    await fetch(`${EMULATOR_FIRESTORE}/v1/${base}`, {
      method: "DELETE",
      headers: AUTH,
    });
  }
}

const linhaDados = (page: import("@playwright/test").Page) =>
  page.locator("tr.tr:not(.tr-walkin)");

test.describe("lançamento do almoço — happy paths", () => {
  test.use({ role: "almoco" });
  test.setTimeout(60_000);

  test.beforeAll(limpar);
  test.afterAll(limpar);
  test.beforeEach(async () => {
    await limpar();
    await seedEvento({
      id: EV,
      dias: 7,
      pools: { t: 5, s: 5, v: 0 },
      fundoFinalC20: 5,
    });
    await seedProduto(EV, "prod-doce", "Doce E2E", 800);
  });

  test("1. walk-in anônimo com pagamento junto", async ({
    authedPage: page,
  }) => {
    await page.goto(`/almoco/caixa?evento=${EV}`);
    await page
      .getByRole("button", { name: "+ Novo pedido", exact: true })
      .click();
    const expansao = page.locator("tr.tr-walkin + tr");
    await page.getByRole("button", { name: "Adicionar Doce E2E" }).click();
    await expansao.getByLabel("Dinheiro (CAD)").fill("5");
    await page.getByRole("button", { name: "Adicionar", exact: true }).click();

    const linha = linhaDados(page).filter({ hasText: "há" });
    await expect(linha).toBeVisible({ timeout: 10_000 });
    await expect(linha.getByText("1× Doce E2E")).toBeVisible();
    await expect(linha.getByText("Pago $5.00")).toBeVisible();
  });

  test("2. estouro com confirmação (vaga de vegana 0)", async ({
    authedPage: page,
  }) => {
    await page.goto(`/almoco/caixa?evento=${EV}`);
    await page
      .getByRole("button", { name: "+ Novo pedido", exact: true })
      .click();
    await page.getByRole("button", { name: "Adicionar Vegana Adulto" }).click();
    await page.getByRole("button", { name: "Adicionar", exact: true }).click();

    await expect(page.getByText(/Sem vaga de walk-in: vegana/)).toBeVisible({
      timeout: 10_000,
    });
    await page.getByRole("button", { name: "Voltar" }).click();
    await expect(linhaDados(page)).toHaveCount(0);
    // o rascunho continua
    await expect(page.getByText("1× vegana (adulto)")).toBeVisible();

    await page.getByRole("button", { name: "Adicionar", exact: true }).click();
    await page.getByRole("button", { name: "Confirmar e salvar" }).click();
    await expect(linhaDados(page)).toHaveCount(1, { timeout: 10_000 });
    await expect(page.getByText(/V:\s*-1/)).toBeVisible();
  });

  test("3. edição no Caixa sem a checkbox Forçar", async ({
    authedPage: page,
  }) => {
    await seedReserva(EV, "r-edit", "Edita E2E");
    await page.goto(`/almoco/caixa?evento=${EV}`);
    await page.getByRole("button", { name: "Editar reserva" }).first().click();
    await expect(
      page.getByText("Forçar (capacidade/disponibilidade esgotada)"),
    ).toHaveCount(0);
    await page
      .locator("tr.tr-edicao")
      .getByRole("button", { name: "Adicionar Simples Adulto" })
      .click();
    await page.getByRole("button", { name: "Salvar", exact: true }).click();
    await expect(page.getByText("Reserva atualizada.")).toBeVisible({
      timeout: 10_000,
    });
    // o item adicionado de fato entrou na linha (além do snackbar)
    await expect(
      linhaDados(page)
        .filter({ hasText: "Edita E2E" })
        .getByText("1× simples (adulto)"),
    ).toBeVisible({ timeout: 10_000 });
  });

  test("4. remover com check-in e pagamento pelo Caixa", async ({
    authedPage: page,
  }) => {
    await seedReserva(EV, "r-rem", "Remove E2E", {
      checkedIn: true,
      dinheiro: 1000,
    });
    await page.goto(`/almoco/caixa?evento=${EV}`);
    await expect(page.getByText("Remove E2E")).toBeVisible({ timeout: 10_000 });
    await page.getByRole("button", { name: "Remover reserva" }).first().click();
    await expect(page.getByText(/já tem check-in/)).toBeVisible();
    await expect(page.getByText(/Pagamentos de \$10\.00/)).toBeVisible();
    await page.getByRole("button", { name: "Remover", exact: true }).click();
    await expect(page.getByText("Remove E2E")).toHaveCount(0, {
      timeout: 10_000,
    });
  });

  test("5. remover em Reservas com check-in", async ({ authedPage: page }) => {
    await seedReserva(EV, "r-rem2", "Remove Lista E2E", { checkedIn: true });
    await page.goto(`/almoco/eventos/${EV}/reservas`);
    const item = page
      .locator("li.item")
      .filter({ hasText: "Remove Lista E2E" });
    await expect(
      item.getByRole("button", { name: "Remover reserva" }),
    ).toBeVisible({ timeout: 10_000 });
    await item.getByRole("button", { name: "Remover reserva" }).click();
    await item.getByRole("button", { name: "Remover", exact: true }).click();
    await expect(item).toHaveCount(0, { timeout: 10_000 });
  });

  test("6. compra de emergência e a Diferença do fundo", async ({
    authedPage: page,
  }) => {
    await page.goto(`/almoco/caixa?evento=${EV}`);
    const liquida = page.locator(".diferenca-liquida");
    await expect(liquida).toContainText("$100.00", { timeout: 10_000 });

    await page.getByLabel("Descrição", { exact: true }).fill("Farinha");
    await page.getByLabel("Valor (CAD)").fill("12.00");
    await page.getByRole("button", { name: "Registrar compra" }).click();
    await expect(page.getByText("Farinha")).toBeVisible({ timeout: 10_000 });
    await expect(liquida).toContainText("$112.00");

    await page.getByRole("button", { name: "Editar compra Farinha" }).click();
    await page.getByLabel("Valor da compra (CAD)").fill("10.00");
    await page.getByRole("button", { name: "Salvar", exact: true }).click();
    await expect(liquida).toContainText("$110.00", { timeout: 10_000 });

    await page.getByRole("button", { name: "Remover compra Farinha" }).click();
    await page.getByRole("button", { name: "Confirmar remoção" }).click();
    await expect(liquida).toContainText("$100.00", { timeout: 10_000 });
  });

  test("7. Cozinha: falta servir em tempo real", async ({
    authedPage: page,
  }) => {
    await seedEvento({ id: EV, dias: 7, pools: { t: 3, s: 5, v: 5 } });
    await seedReserva(EV, "r-coz", "Cozinha E2E", { qtd: 2 });
    await page.goto(`/almoco/cozinha?evento=${EV}`);
    // grade logo após o título "Falta servir" (não depender da posição entre as .dia-grid)
    const falta = page
      .locator("h2.secao-titulo", { hasText: "Falta servir" })
      .locator("+ .dia-grid")
      .locator(".dia-card")
      .first()
      .locator(".dia-card-value");
    await expect(falta).toHaveText("5", { timeout: 10_000 });

    // walk-in de 1 tradicional pelo Caixa (outra aba): pool 3→2, e o walk-in já está presente
    const ctx = page.context();
    const caixa = await ctx.newPage();
    await caixa.goto(`/almoco/caixa?evento=${EV}`);
    await caixa
      .getByRole("button", { name: "+ Novo pedido", exact: true })
      .click();
    await caixa
      .getByRole("button", { name: "Adicionar Tradicional Adulto" })
      .click();
    await caixa.getByRole("button", { name: "Adicionar", exact: true }).click();
    await expect(linhaDados(caixa).filter({ hasText: "há" })).toBeVisible({
      timeout: 10_000,
    });
    await expect(falta).toHaveText("4", { timeout: 10_000 });
  });

  test("8. divisão: Agora/Depois pelo Caixa; Original/Nova pelas Reservas", async ({
    authedPage: page,
  }) => {
    await seedReserva(EV, "r-div", "Divide E2E", { qtd: 2 });
    await page.goto(`/almoco/eventos/${EV}/reservas/r-div/dividir?de=caixa`);
    const titulos = page.locator("h2.coluna-titulo");
    await expect(titulos.nth(0)).toContainText("Agora", { timeout: 10_000 });
    await expect(titulos.nth(1)).toContainText("Depois");
    await page.goto(`/almoco/eventos/${EV}/reservas/r-div/dividir`);
    await expect(titulos.nth(0)).toContainText("Original", { timeout: 10_000 });
    await expect(titulos.nth(1)).toContainText("Nova");
  });

  test("9. Nova reserva no dia do evento: 3 tipos de vaga", async ({
    authedPage: page,
  }) => {
    await seedEvento({
      id: EV_HOJE,
      dias: 0,
      meat: 0,
      pools: { t: 3, s: 3, v: 3 },
    });
    await page.goto(`/almoco/eventos/${EV_HOJE}/reservas/novo`);
    await criarPessoaNoPicker(page, { nome: "Dia Livre E2E" });
    await page
      .getByRole("button", { name: "Adicionar Tradicional Adulto" })
      .click();
    await page.getByRole("button", { name: "Criar reserva" }).click();
    await expect(page).toHaveURL(/\/reservas\/?$/, { timeout: 10_000 });
    // sem confirmação de estouro: o pool tradicional tinha vaga
    await expect(
      page.getByRole("button", { name: "Forçar mesmo assim" }),
    ).toHaveCount(0);
    // a lista não é realtime: recarregar e provar que a reserva existe
    await page.reload();
    await expect(
      page.locator("li.item").filter({ hasText: "Dia Livre E2E" }),
    ).toBeVisible({ timeout: 10_000 });

    await seedEvento({
      id: EV_HOJE_VAZIO,
      dias: 0,
      pools: { t: 0, s: 3, v: 3 },
    });
    await page.goto(`/almoco/eventos/${EV_HOJE_VAZIO}/reservas/novo`);
    await criarPessoaNoPicker(page, { nome: "Dia Cheio E2E" });
    await page
      .getByRole("button", { name: "Adicionar Tradicional Adulto" })
      .click();
    await page.getByRole("button", { name: "Criar reserva" }).click();
    await expect(page.getByText(/tradicional/i).first()).toBeVisible({
      timeout: 10_000,
    });
    await expect(
      page.getByRole("button", { name: "Forçar mesmo assim" }),
    ).toBeVisible();
  });
});
