import { test, expect } from "./fixtures/index.ts";
import { EMULATOR_FIRESTORE, PROJECT_ID } from "./users.ts";
import { clearNonFixturePessoas } from "./global-setup.ts";

/**
 * Smoke E2E do vínculo editável (P10) — reserva do Almoço e agendamento do
 * Atendimento passam a ter pessoaId mutável, com identidade resolvida na
 * superfície de edição.
 *
 * Matriz de acesso (barata, só confirma que os controles novos não alargam
 * nem estreitam acesso) + dois happy-paths que carregam o valor de verdade
 * (Architect.md §Smoke end-to-end):
 *   1. Troca de vínculo na reserva (role almoco). P11: pessoaId passou a ser
 *      obrigatório na criação da reserva do Almoço — a reserva já NASCE
 *      vinculada (não há mais estado "sem vínculo" alcançável pela UI); o
 *      happy-path virou "criar com vínculo → abrir a edição → trocar a
 *      Pessoa → a identidade resolvida muda". O indicador "Vinculada" do
 *      card saiu junto (Passo 44 — vínculo obrigatório não precisa de
 *      indicador, toda reserva tem um).
 *   2. Correção inline da Pessoa a partir do agendamento (role atendimento).
 *
 * Backend real via emulator — sem mock. Pré-requisito: `just all` rodando
 * (emulators + api + dev), ou `just e2e-ci` (sobe/derruba sozinho).
 *
 * CONTRATO DE FIXTURE (obrigatório neste arquivo, mesmo de
 * catalogo-pessoas-crud.test.ts):
 *   - nunca `clearCollection` cru em `pessoas` — usar clearNonFixturePessoas;
 *   - nunca editar/vincular uma Pessoa cujo id comece com "pessoa-" (prefixo
 *     de fixture) — mutação nela é permanente pelo resto da execução;
 *   - eventos e agendamentos são limpos com o padrão Bearer owner já usado em
 *     reservas.test.ts / atendimento.test.ts.
 */

const EVENTOS_BASE = `${EMULATOR_FIRESTORE}/v1/projects/${PROJECT_ID}/databases/(default)/documents/eventos`;
const AGENDAMENTOS_URL = `${EMULATOR_FIRESTORE}/v1/projects/${PROJECT_ID}/databases/(default)/documents/agendamentos`;
const AUDIT_URL = `${EMULATOR_FIRESTORE}/v1/projects/${PROJECT_ID}/databases/(default)/documents/audit`;
const PESSOAS_URL = `${EMULATOR_FIRESTORE}/v1/projects/${PROJECT_ID}/databases/(default)/documents/pessoas`;

const SEED_EVENTO_ID = "e2e-vinculo-smoke";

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

async function seedEvento(): Promise<void> {
  const d = new Date();
  d.setDate(d.getDate() + 210);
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

async function clearEventoSemeado(): Promise<void> {
  await clearCollectionAt(`${EVENTOS_BASE}/${SEED_EVENTO_ID}/reservas`);
  await fetch(`${EVENTOS_BASE}/${SEED_EVENTO_ID}`, {
    method: "DELETE",
    headers: { Authorization: "Bearer owner" },
  });
}

async function clearAll(): Promise<void> {
  await clearEventoSemeado();
  await clearCollectionAt(AGENDAMENTOS_URL);
  await clearCollectionAt(AUDIT_URL);
  await clearNonFixturePessoas(PESSOAS_URL);
}

// ─── Matriz de acesso ───────────────────────────────────────────────────────

test.describe("vínculo editável — matriz de acesso", () => {
  test.describe("role almoco", () => {
    test.use({ role: "almoco" });

    test("reserva de edição: acessível (permanece sob /almoco/eventos)", async ({
      authedPage: page,
    }) => {
      // reservaId inexistente: a própria página pode redirecionar de volta
      // pra lista do evento (reserva não encontrada) — o que importa aqui é
      // que o GUARD de módulo (roles.almoco) não expulsa pra fora dele.
      await page.goto(
        `/almoco/eventos/${SEED_EVENTO_ID}/reservas/reserva-inexistente-guard`,
      );
      await expect(page).toHaveURL(/\/almoco\/eventos\//);
    });

    test("caixa: acessível", async ({ authedPage: page }) => {
      await page.goto("/almoco/caixa");
      await expect(page).toHaveURL(/\/almoco\/caixa\/?$/);
    });

    test("agendamentos: redireciona pra fora do módulo Atendimento", async ({
      authedPage: page,
    }) => {
      await page.goto("/atendimento/agendamentos");
      await expect(page).not.toHaveURL(/\/atendimento/);
    });
  });

  test.describe("role atendimento", () => {
    test.use({ role: "atendimento" });

    test("agendamentos: acessível", async ({ authedPage: page }) => {
      await page.goto("/atendimento/agendamentos");
      await expect(page).toHaveURL(/\/atendimento\/agendamentos\/?$/);
    });

    test("caixa: redireciona pra fora do módulo Almoço", async ({
      authedPage: page,
    }) => {
      await page.goto("/almoco/caixa");
      await expect(page).not.toHaveURL(/\/almoco\/caixa/);
    });

    test("reserva de edição: redireciona pra fora do módulo Almoço", async ({
      authedPage: page,
    }) => {
      await page.goto(
        `/almoco/eventos/${SEED_EVENTO_ID}/reservas/reserva-inexistente-guard`,
      );
      await expect(page).not.toHaveURL(/\/almoco\/eventos/);
    });
  });

  test.describe("role atendente", () => {
    test.use({ role: "atendente" });

    test("agendamentos: acessível", async ({ authedPage: page }) => {
      await page.goto("/atendimento/agendamentos");
      await expect(page).toHaveURL(/\/atendimento\/agendamentos\/?$/);
    });

    test("caixa: redireciona pra fora do módulo Almoço", async ({
      authedPage: page,
    }) => {
      await page.goto("/almoco/caixa");
      await expect(page).not.toHaveURL(/\/almoco\/caixa/);
    });
  });

  test.describe("sem role", () => {
    test.use({ role: "sem-role" });

    test("reserva de edição: redireciona pra /espera", async ({
      authedPage: page,
    }) => {
      await page.goto(
        `/almoco/eventos/${SEED_EVENTO_ID}/reservas/reserva-inexistente-guard`,
      );
      await expect(page).toHaveURL(/\/espera/);
    });

    test("caixa: redireciona pra /espera", async ({ authedPage: page }) => {
      await page.goto("/almoco/caixa");
      await expect(page).toHaveURL(/\/espera/);
    });

    test("agendamentos: redireciona pra /espera", async ({
      authedPage: page,
    }) => {
      await page.goto("/atendimento/agendamentos");
      await expect(page).toHaveURL(/\/espera/);
    });
  });
});

// ─── Happy-path 1: troca de vínculo na reserva (role almoco) ───────────────

test.describe("almoço — troca de vínculo na reserva", () => {
  test.use({ role: "almoco" });

  test.beforeAll(async () => {
    await clearAll();
    await seedEvento();
  });
  test.afterAll(clearAll);

  test("reserva nasce vinculada; trocar a Pessoa na edição faz a identidade resolvida mudar", async ({
    authedPage: page,
  }) => {
    const nomePessoaOriginal = "Pessoa Vinculada E2E";
    const nomePessoaTrocada = "Pessoa Trocada E2E";

    // ── Criar reserva COM vínculo (P11: pessoaId obrigatório no picker) ──
    await page.goto(`/almoco/eventos/${SEED_EVENTO_ID}/reservas/novo`);
    await page.locator('input[type="text"]').first().fill(nomePessoaOriginal);
    await page
      .getByRole("button", { name: `Criar "${nomePessoaOriginal}"` })
      .click();
    await page
      .getByRole("button", { name: "Adicionar Simples Adulto" })
      .click();
    await page.getByRole("button", { name: "Criar reserva" }).click();
    await expect(page).toHaveURL(/\/reservas\/?$/);

    // ── Card mostra o nome da Pessoa recém-criada (join no backend) ──
    const itemBtn = page.locator("button.item-btn", {
      hasText: nomePessoaOriginal,
    });
    await expect(itemBtn).toBeVisible();

    // ── Abrir a edição: identidade resolvida é a Pessoa vinculada na criação ──
    await itemBtn.click();
    await expect(page).toHaveURL(/\/reservas\/[^/]+\/?$/);
    await expect(
      page.locator(".identidade-nome", { hasText: nomePessoaOriginal }),
    ).toBeVisible();

    // ── Trocar de Pessoa (vínculo persistido → "Trocar" abre o picker) ──
    await page.getByRole("button", { name: "Trocar", exact: true }).click();
    // Escopado ao .picker-area (VinculoPessoaControl): a página TAMBÉM tem um
    // input[type="text"] nativo em ReservaItemsEditor ("Cobrança extra"), que
    // vem ANTES do controle de vínculo no DOM — .first() sem escopo pegaria
    // esse campo por engano. getByRole por label é o locator seguro aqui.
    const pickerArea = page.locator(".picker-area");
    await pickerArea
      .getByRole("textbox", { name: "Nome da pessoa" })
      .fill(nomePessoaTrocada);
    await pickerArea
      .getByRole("button", { name: `Criar "${nomePessoaTrocada}"` })
      .click();
    // Troca pendente: a nova identidade já aparece antes de salvar.
    await expect(
      page.locator(".identidade-nome", { hasText: nomePessoaTrocada }),
    ).toBeVisible();
    await page
      .locator("form")
      .getByRole("button", { name: "Salvar", exact: true })
      .click();
    await expect(page).toHaveURL(/\/reservas\/?$/);

    // ── Voltar à listagem: card AGORA mostra o nome da Pessoa trocada ──
    const itemBtnDepois = page.locator("button.item-btn", {
      hasText: nomePessoaTrocada,
    });
    await expect(itemBtnDepois).toBeVisible();

    // ── Reabrir: identidade resolvida é a NOVA Pessoa, não a original ──
    // Este passo é o que separa "gravou o campo" de "gravou o campo certo":
    // um pessoaId com o id errado passaria no card e falharia aqui.
    await itemBtnDepois.click();
    await expect(page).toHaveURL(/\/reservas\/[^/]+\/?$/);
    await expect(
      page.locator(".identidade-nome", { hasText: nomePessoaTrocada }),
    ).toBeVisible();
  });
});

// ─── Happy-path 2: correção inline a partir do agendamento (role atendimento) ──

test.describe("atendimento — correção inline da Pessoa a partir do agendamento", () => {
  test.use({ role: "atendimento" });

  test.beforeAll(clearAll);
  test.afterAll(clearAll);

  test("corrigir o nome no bloco de identidade atualiza o card do agendamento", async ({
    authedPage: page,
  }) => {
    const nomeErrado = "Vinculo Agendamento Errado E2E";
    const nomeCorrigido = "Vinculo Agendamento Corrigido E2E";

    // ── Criar Pessoa + agendamento pela UI (walk-in/encaixe) ──
    await page.goto("/atendimento/agendamentos");
    await page.getByRole("button", { name: "Encaixe", exact: true }).click();
    const walkinForm = page.locator('form:has-text("Registrar encaixe")');
    await walkinForm.locator('input[type="text"]').first().fill(nomeErrado);
    await walkinForm
      .getByRole("button", { name: `Criar "${nomeErrado}"` })
      .click();
    await expect(walkinForm.getByText("Vinculado ao catálogo")).toBeVisible();
    await walkinForm.getByRole("button", { name: "Registrar" }).click();
    // Estado PERSISTIDO, não o snackbar transitório (testing.md: o auto-close
    // do snackbar é 5s, igual ao timeout padrão de asserção — corrida
    // perdível). O form fechar + o card aparecer é o sinal que importa.
    await expect(walkinForm).toHaveCount(0);
    const card = page.locator(".agendamento-card", { hasText: nomeErrado });
    await expect(card).toBeVisible();

    // ── Abrir a edição, esperar a identidade resolver (correção habilitada) ──
    await card.getByRole("button", { name: "Editar", exact: true }).click();
    const editForm = page.locator('form:has-text("Editar agendamento")');
    await expect(editForm).toBeVisible();
    const campoNome = editForm.getByRole("textbox", {
      name: "Nome da pessoa",
    });
    await expect(campoNome).toHaveValue(nomeErrado);

    // ── Corrigir o nome e salvar a correção (ação própria, não o "Salvar" do form) ──
    await campoNome.fill(nomeCorrigido);
    await editForm
      .getByRole("button", { name: "Salvar correção da pessoa" })
      .click();

    // ── O que importa: o CARD do agendamento passa a mostrar o nome novo ──
    // ag.name é join vivo; se a correção tivesse ido para o lugar errado (ou
    // faltasse o refetch()), o card continuaria com o nome antigo.
    await expect(
      page.locator(".agendamento-card", { hasText: nomeCorrigido }),
    ).toBeVisible();
    await expect(
      page.locator(".agendamento-card", { hasText: nomeErrado }),
    ).toHaveCount(0);
  });
});
