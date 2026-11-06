import { test, expect } from "./fixtures/index.ts";
import { EMULATOR_FIRESTORE, PROJECT_ID } from "./users.ts";

/**
 * Smoke E2E do módulo Atendimento Fraterno — hub + Recepção do dia + gerência
 * (features af-recepcao-base e af-hub-recepcao).
 *
 * Matriz de acesso (guard por roles.atendimento — não por "ser admin": gestao
 * tem gestao+almoco, não atendimento) nas três rotas do módulo + happy-paths:
 * navegação do hub; recepção registra encaixe, confirma chegada e usa o atalho
 * "Consulta seguinte" (gerência pré-preenchida via query params); gerência cria
 * agendamento regular; aviso de slot acima de 2 (af-slot-limite-aviso).
 * Backend real via emulator (RunTransaction + audit) — sem mock.
 *
 * Pré-requisito: `just all` rodando (emulators + api + dev).
 *
 * Idempotência: a lista do dia acumularia encaixes entre execuções — limpamos
 * `agendamentos` no emulator antes/depois (Bearer owner bypassa as security
 * rules, mesmo padrão do global-setup.ts).
 */

const AGENDAMENTOS_URL = `${EMULATOR_FIRESTORE}/v1/projects/${PROJECT_ID}/databases/(default)/documents/agendamentos`;

const ROTAS = [
  "/atendimento",
  "/atendimento/agendamentos",
  "/atendimento/recepcao",
];

async function clearAgendamentos(): Promise<void> {
  const list = await fetch(AGENDAMENTOS_URL, {
    headers: { Authorization: "Bearer owner" },
  });
  if (!list.ok) return; // coleção ainda não existe → nada a limpar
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

test.describe("matriz de acesso — rotas do módulo AF", () => {
  test.describe("sem role", () => {
    test.use({ role: "sem-role" });

    for (const rota of ROTAS) {
      test(`${rota} redireciona para /espera`, async ({ authedPage: page }) => {
        await page.goto(rota);
        await expect(page).toHaveURL(/\/espera/);
      });
    }
  });

  test.describe("role almoco", () => {
    test.use({ role: "almoco" });

    for (const rota of ROTAS) {
      test(`${rota} não acessa — redireciona fora`, async ({
        authedPage: page,
      }) => {
        await page.goto(rota);
        await expect(page).not.toHaveURL(/\/atendimento/);
      });
    }
  });

  test.describe("role gestao (admin)", () => {
    test.use({ role: "gestao" });

    for (const rota of ROTAS) {
      test(`${rota} não acessa — admin não tem roles.atendimento`, async ({
        authedPage: page,
      }) => {
        await page.goto(rota);
        await expect(page).not.toHaveURL(/\/atendimento/);
      });
    }
  });

  test.describe("role atendimento", () => {
    test.use({ role: "atendimento" });

    test("acessa /atendimento (hub)", async ({ authedPage: page }) => {
      await page.goto("/atendimento");
      await expect(page).toHaveURL(/\/atendimento\/?$/);
    });

    test("acessa /atendimento/agendamentos", async ({ authedPage: page }) => {
      await page.goto("/atendimento/agendamentos");
      await expect(page).toHaveURL(/\/atendimento\/agendamentos\/?$/);
    });

    test("acessa /atendimento/recepcao", async ({ authedPage: page }) => {
      await page.goto("/atendimento/recepcao");
      await expect(page).toHaveURL(/\/atendimento\/recepcao\/?$/);
    });
  });
});

test.describe("hub — navegação por cards", () => {
  test.use({ role: "atendimento" });

  test("mostra os 4 cards e navega para as subtelas ativas", async ({
    authedPage: page,
  }) => {
    await page.goto("/atendimento");

    // Cards ativos são <button> (m3-svelte Card com onclick). Passes deixou
    // de ser "em breve" com af-passes-prescricoes (Passo 33) — vira ativo
    // junto de Recepção e Agendamentos. Serviços mensais também deixou de
    // ser "em breve" com a spec irmã af-servicos-mensais (mesmo hub) — os
    // 4 cards estão todos ativos agora, nenhum "em breve" resta.
    await expect(page.getByRole("button", { name: /Recepção/ })).toBeVisible();
    await expect(
      page.getByRole("button", { name: /Agendamentos/ }),
    ).toBeVisible();
    await expect(page.getByRole("button", { name: /Passes/ })).toBeVisible();
    await expect(
      page.getByRole("button", { name: /Serviços mensais/ }),
    ).toBeVisible();
    await expect(page.getByText("em breve")).toHaveCount(0);

    await page.getByRole("button", { name: /Recepção/ }).click();
    await expect(page).toHaveURL(/\/atendimento\/recepcao\/?$/);

    await page.goto("/atendimento");
    await page.getByRole("button", { name: /Agendamentos/ }).click();
    await expect(page).toHaveURL(/\/atendimento\/agendamentos\/?$/);

    await page.goto("/atendimento");
    await page.getByRole("button", { name: /Passes/ }).click();
    await expect(page).toHaveURL(/\/atendimento\/passes\/?$/);
  });
});

test.describe("recepção — lista do dia", () => {
  test.use({ role: "atendimento" });

  test.beforeAll(clearAgendamentos);
  test.afterAll(clearAgendamentos);

  test("registra encaixe, confirma chegada e abre consulta seguinte pré-preenchida", async ({
    authedPage: page,
  }) => {
    await page.goto("/atendimento/recepcao");
    await expect(page.getByText("Ninguém marcado para hoje")).toBeVisible();

    await page.getByRole("button", { name: "Encaixe", exact: true }).click();

    // Localizar por type="text" em vez de getByLabel — a fiação de label do
    // m3-svelte varia (testing.md §7). O 1º campo de texto do form é o campo
    // "Nome" do PessoaPicker (catalogo-pessoas) — o picker renderiza nome+telefone
    // como os dois primeiros inputs de texto; preencher o nome dispara a busca no
    // catálogo. Desde a P7 (agendamento-pessoa-obrigatoria), pessoaId é
    // obrigatório — sem match, resolve o vínculo clicando "Criar" (mesmo
    // padrão de catalogo-pessoas.test.ts). Não trocar essa ordem sem
    // atualizar este locator.
    await page.locator('input[type="text"]').first().fill("Maria Teste AF");
    await page.getByRole("button", { name: /^Criar/ }).click();
    await expect(page.getByText("Vinculado ao catálogo")).toBeVisible();

    await page.getByRole("button", { name: "Registrar", exact: true }).click();

    // Item na lista do dia com chip de origem "Encaixe".
    await expect(page.getByText("Maria Teste AF")).toBeVisible();
    await expect(page.locator(".origem", { hasText: "Encaixe" })).toBeVisible();

    // Chegada: status vira confirmado (badge) e a ação inverte para reverter.
    await page
      .getByRole("button", { name: "Confirmar chegada", exact: true })
      .click();
    await expect(page.getByText("Confirmado", { exact: true })).toBeVisible();
    await expect(
      page.getByRole("button", { name: "Reverter chegada", exact: true }),
    ).toBeVisible();

    // Atalho: navega para a gerência com o form novo aberto e pré-preenchido.
    await page
      .getByRole("button", { name: "Consulta seguinte", exact: true })
      .click();
    await expect(page).toHaveURL(/\/atendimento\/agendamentos\?novo=1/);
    await expect(page.getByText("Novo agendamento").first()).toBeVisible();
    await expect(page.locator('input[type="text"]').first()).toHaveValue(
      "Maria Teste AF",
    );
  });
});

test.describe("recepção — guard de vínculo obrigatório (P7)", () => {
  test.use({ role: "atendimento" });

  test.beforeAll(clearAgendamentos);
  test.afterAll(clearAgendamentos);

  test("registrar encaixe sem selecionar/criar pessoa não submete", async ({
    authedPage: page,
  }) => {
    await page.goto("/atendimento/recepcao");
    await expect(page.getByText("Ninguém marcado para hoje")).toBeVisible();

    await page.getByRole("button", { name: "Encaixe", exact: true }).click();
    await page.locator('input[type="text"]').first().fill("Sem Vinculo AF");

    // Nem seleciona sugestão nem clica em "Criar" — pessoaId continua "".
    // O aviso visual do PessoaPicker (requireVinculo) aparece.
    await expect(
      page.getByText("Selecione ou crie uma pessoa do catálogo para continuar"),
    ).toBeVisible();

    await page.getByRole("button", { name: "Registrar", exact: true }).click();

    // Guard de submitWalkin bloqueia: form continua aberto, nada foi criado.
    await expect(
      page.getByRole("button", { name: "Registrar", exact: true }),
    ).toBeVisible();
    await expect(page.getByText("Ninguém marcado para hoje")).toBeVisible();
  });
});

test.describe("gerência — agendamento regular", () => {
  test.use({ role: "atendimento" });

  test.beforeAll(clearAgendamentos);
  test.afterAll(clearAgendamentos);

  test("cria agendamento regular pelo date picker (domingo-primeiro, fecha no clique)", async ({
    authedPage: page,
  }) => {
    // Próxima quarta-feira (hoje, se hoje já for quarta) — BR-AF-AGD-001.
    const d = new Date();
    d.setDate(d.getDate() + ((3 - d.getDay() + 7) % 7));
    const wedISO = `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;

    await page.goto("/atendimento/agendamentos");
    await page
      .getByRole("button", { name: "Novo agendamento", exact: true })
      .click();
    await page.locator('input[type="text"]').first().fill("Regular Teste AF");
    // pessoaId obrigatório desde a P7 — resolve o vínculo clicando "Criar".
    // Nome específico (não /^Criar/) porque este form TAMBÉM tem o botão de
    // submit "Criar agendamento" — /^Criar/ sozinho seria ambíguo aqui.
    await page
      .getByRole("button", { name: 'Criar "Regular Teste AF"' })
      .click();
    await expect(page.getByText("Vinculado ao catálogo")).toBeVisible();

    // Abre o date picker custom e clica direto no dia — sem OK/Cancelar.
    await page.getByRole("button", { name: /^Data/ }).click();
    await expect(page.getByRole("dialog")).toBeVisible();
    await page.locator(`button[data-iso="${wedISO}"]`).click();
    // Clicar no dia fecha o popup e preenche a data.
    await expect(page.getByRole("dialog")).toBeHidden();

    // Horário (m3 Select = <select> nativo) + submit. `.first()` desde o #8b
    // (Passo 11): o form ganhou o 2º select "Voluntário previsto" ao lado.
    await page.locator("select").first().selectOption("18:10");
    await page
      .getByRole("button", { name: "Criar agendamento", exact: true })
      .click();

    // Escopado ao card — ver a nota do mesmo padrão na remarcação abaixo.
    await expect(
      page.locator(".agendamento-card", { hasText: "Regular Teste AF" }),
    ).toBeVisible();
  });
});

test.describe("gerência — remarcação adiada", () => {
  test.use({ role: "atendimento" });

  test.beforeAll(clearAgendamentos);
  test.afterAll(clearAgendamentos);

  test("Remarcar só marca o original ao criar o novo; abandonar não altera", async ({
    authedPage: page,
  }) => {
    await page.goto("/atendimento/agendamentos");

    // Semeia um item com um encaixe de hoje (sem date picker/slot).
    await page.getByRole("button", { name: "Encaixe", exact: true }).click();
    await page.locator('input[type="text"]').first().fill("Remarcar Teste AF");
    // pessoaId obrigatório desde a P7 — resolve o vínculo clicando "Criar".
    await page.getByRole("button", { name: /^Criar/ }).click();
    await expect(page.getByText("Vinculado ao catálogo")).toBeVisible();
    await page.getByRole("button", { name: "Registrar", exact: true }).click();
    // Locator escopado ao card: `getByText("Remarcar Teste AF")` sozinho casa
    // TAMBÉM o snackbar do PessoaPicker (`Pessoa "<nome>" criada e vinculada.`),
    // que fica 5s em tela. Isso deixava a asserção ambígua e dependente de
    // timing — ou passava casando só o snackbar (falso conforto: a lista podia
    // estar vazia), ou explodia em strict mode quando os dois coexistiam.
    await expect(
      page.locator(".agendamento-card", { hasText: "Remarcar Teste AF" }),
    ).toBeVisible();

    // Abandono: Remarcar → Cancelar NÃO pode marcar o original como remarcado.
    await page.getByRole("button", { name: "Remarcar", exact: true }).click();
    const novoForm = page.locator('form:has-text("Novo agendamento")');
    await expect(novoForm).toBeVisible();
    await novoForm
      .getByRole("button", { name: "Cancelar", exact: true })
      .click();
    await expect(page.getByText("Remarcado", { exact: true })).toHaveCount(0);

    // Fluxo completo: Remarcar → preencher novo → salvar marca o original.
    await page.getByRole("button", { name: "Remarcar", exact: true }).click();
    await expect(novoForm.locator('input[type="text"]').first()).toHaveValue(
      "Remarcar Teste AF",
    );
    // Ainda não remarcado enquanto o novo não é criado.
    await expect(page.getByText("Remarcado", { exact: true })).toHaveCount(0);

    // Próxima quarta-feira + slot — BR-AF-AGD-001.
    const d = new Date();
    d.setDate(d.getDate() + ((3 - d.getDay() + 7) % 7));
    const wedISO = `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
    await page.getByRole("button", { name: /^Data/ }).click();
    await expect(page.getByRole("dialog")).toBeVisible();
    await page.locator(`button[data-iso="${wedISO}"]`).click();
    await expect(page.getByRole("dialog")).toBeHidden();
    // `.first()` desde o #8b (Passo 11): 2º select "Voluntário previsto" ao lado.
    await page.locator("select").first().selectOption("18:10");
    await page
      .getByRole("button", { name: "Criar agendamento", exact: true })
      .click();

    // Original agora remarcado (o novo agendamento coexiste na lista).
    await expect(page.getByText("Remarcado", { exact: true })).toBeVisible();
  });
});

// Semeia um agendamento ativo direto no emulator (Bearer owner) — o limite de 2
// por slot não bloqueia mais (AD-072), mas o seed evita depender do form.
async function seedAgendamentoNoSlot(
  id: string,
  date: string,
  slot: string,
): Promise<void> {
  const now = new Date().toISOString();
  await fetch(`${AGENDAMENTOS_URL}/${id}`, {
    method: "PATCH",
    headers: {
      "Content-Type": "application/json",
      Authorization: "Bearer owner",
    },
    body: JSON.stringify({
      fields: {
        date: { stringValue: date },
        slot: { stringValue: slot },
        status: { stringValue: "agendado" },
        notes: { stringValue: "" },
        pessoaId: { stringValue: "" },
        createdAt: { timestampValue: now },
        createdBy: { stringValue: "e2e-seed" },
        updatedAt: { timestampValue: now },
        isEmergency: { booleanValue: false },
        plannedVolunteerPessoaId: { stringValue: "" },
        actualVolunteerPessoaId: { stringValue: "" },
      },
    }),
  });
}

test.describe("gerência — aviso de slot acima de 2", () => {
  test.use({ role: "atendimento" });

  test.beforeAll(clearAgendamentos);
  test.afterAll(clearAgendamentos);

  test("3º agendamento no mesmo horário avisa e grava ao confirmar", async ({
    authedPage: page,
  }) => {
    // Próxima quarta-feira (hoje, se hoje já for quarta) — BR-AF-AGD-001.
    const d = new Date();
    d.setDate(d.getDate() + ((3 - d.getDay() + 7) % 7));
    const wedISO = `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;

    await seedAgendamentoNoSlot("e2e-slot-aviso-1", wedISO, "19:30");
    await seedAgendamentoNoSlot("e2e-slot-aviso-2", wedISO, "19:30");

    await page.goto("/atendimento/agendamentos");
    await page
      .getByRole("button", { name: "Novo agendamento", exact: true })
      .click();
    await page
      .locator('input[type="text"]')
      .first()
      .fill("Slot Aviso Teste AF");
    await page
      .getByRole("button", { name: 'Criar "Slot Aviso Teste AF"' })
      .click();
    await expect(page.getByText("Vinculado ao catálogo")).toBeVisible();

    await page.getByRole("button", { name: /^Data/ }).click();
    await expect(page.getByRole("dialog")).toBeVisible();
    await page.locator(`button[data-iso="${wedISO}"]`).click();
    await expect(page.getByRole("dialog")).toBeHidden();
    await page.locator("select").first().selectOption("19:30");
    await page
      .getByRole("button", { name: "Criar agendamento", exact: true })
      .click();

    // 1º submit: avisa e NÃO grava.
    await expect(
      page.getByText(/já tem 2\s+agendamentos — o recomendado é no máximo 2/),
    ).toBeVisible();
    await expect(
      page.getByRole("button", { name: "Confirmar e salvar", exact: true }),
    ).toBeVisible();
    await expect(
      page.locator(".agendamento-card", { hasText: "Slot Aviso Teste AF" }),
    ).toHaveCount(0);

    // 2º submit: confirma e grava.
    await page
      .getByRole("button", { name: "Confirmar e salvar", exact: true })
      .click();
    await expect(
      page.locator(".agendamento-card", { hasText: "Slot Aviso Teste AF" }),
    ).toBeVisible();
  });
});
