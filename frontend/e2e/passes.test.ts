import { test, expect } from "./fixtures/index.ts";
import {
  EMULATOR_FIRESTORE,
  EMULATOR_AUTH,
  EMULATOR_API_KEY,
  PROJECT_ID,
  USERS,
} from "./users.ts";
import { seedPessoa, foldName } from "./global-setup.ts";

/**
 * Smoke E2E de af-passes-prescricoes (Passo 36) — matriz de acesso das três
 * rotas do módulo (Architect.md §Smoke) + os quatro happy-paths críticos:
 * passe avulso pela porta; prescrever → progredir → concluir; excluir passe
 * → série volta; ação ausente para quem não é o voluntário efetivo.
 *
 * Backend real via emulator (RunTransaction + audit) — sem mock.
 * Pré-requisito: `just all` rodando (emulators + api + dev). Rodar com
 * `just e2e` ou `just e2e-ci`.
 *
 * Idempotência: `prescricoes`/`passes` são limpas inteiras e o agendamento
 * semeado (id fixo `e2e-agendamento-passes-1`) é apagado, via REST com
 * `Authorization: Bearer owner`, antes/depois de cada bloco stateful —
 * mesmo padrão de atendimento.test.ts/af-atendente.test.ts.
 *
 * DIVERGÊNCIA DE SPEC registrada aqui (Architect.md tem duas descrições que
 * se contradizem — achado ao escrever este teste, 2026-08-20): a prosa do
 * §Smoke (happy-path 2, linha ~332) diz "a entrada some da lista" quando a
 * série conclui pelo segundo "Recebeu passe"; mas o corpo do design (§A10,
 * refinamento R1-B2 — "a fonte 2 inclui a série concluída na própria data D
 * ... a entrada aparece em estado terminal ... some sozinha no dia
 * seguinte, sem nenhuma escrita") diz o oposto, e É o que o backend
 * implementa de fato (checkin_service.go, Passo 8/14, com testes de
 * integração). A prosa do §Smoke não foi atualizada quando R1-B2 entrou no
 * harden — este teste segue o comportamento REAL (R1-B2: a entrada
 * permanece visível em estado terminal, com "Excluir passe de hoje" em vez
 * de "Recebeu passe"), não a prosa desatualizada. Não editei Architect.md
 * retroativamente (CLAUDE.md "spec divergence").
 *
 * F1 (Fase 5, achado residual, resolvido 2026-08-25 — Analyst vence): o
 * gate de "Recebeu passe" ficou simétrico entre agendamento e prescrição —
 * some de TODAS as entradas da pessoa assim que ela recebe um passe hoje,
 * mesmo com a série ainda ativa. O happy-path 2 abaixo não clica "Recebeu
 * passe" duas vezes; progride a série para 2 de 2 no mesmo dia pelo fluxo
 * avulso ("Nova pessoa para passe", que vincula à série ativa da pessoa
 * por R1-B5), não mais pela lista de check-in.
 */

const AGENDAMENTOS_URL = `${EMULATOR_FIRESTORE}/v1/projects/${PROJECT_ID}/databases/(default)/documents/agendamentos`;
const PRESCRICOES_URL = `${EMULATOR_FIRESTORE}/v1/projects/${PROJECT_ID}/databases/(default)/documents/prescricoes`;
const PASSES_URL = `${EMULATOR_FIRESTORE}/v1/projects/${PROJECT_ID}/databases/(default)/documents/passes`;
const USERS_URL = `${EMULATOR_FIRESTORE}/v1/projects/${PROJECT_ID}/databases/(default)/documents/users`;

const SEED_AGENDAMENTO_ID = "e2e-agendamento-passes-1";
const SEED_PESSOA_ID = "e2e-pessoa-prescrever-af";
const SEED_PESSOA_NOME = "Prescrever Teste AF";
const SEED_AVULSO_NOME = "Avulso Teste AF";

function todayTorontoISO(): string {
  // en-CA formata como YYYY-MM-DD — mesmo truque de $lib/format.ts
  // (todayTorontoISO), reimplementado aqui porque o contexto do Playwright
  // Test roda em Node puro, sem o alias $lib do SvelteKit.
  return new Date().toLocaleDateString("en-CA", {
    timeZone: "America/Toronto",
  });
}

async function clearCollection(url: string): Promise<void> {
  const list = await fetch(url, { headers: { Authorization: "Bearer owner" } });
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

// seedPessoa (global-setup.ts) grava só name/contact, DE PROPÓSITO sem
// nameFold — nenhum outro seed de e2e precisava de busca por nome antes
// desta spec. O happy-path 3 (excluir pelo histórico) busca a pessoa pelo
// PessoaPicker em /atendimento/passes, e a busca do backend
// (pessoas.SearchByNome) filtra por nameFold, não por name: sem esta
// escrita extra, GET /pessoas?nome=... devolve [] e a opção nunca aparece
// (achado ao rodar o smoke real — a primeira versão deste teste usava
// seedPessoa puro e travava esperando um <option> que nunca chegava).
async function seedPessoaBuscavel(
  id: string,
  name: string,
  contact: string,
): Promise<void> {
  await seedPessoa(id, name, contact);
  await fetch(
    `${EMULATOR_FIRESTORE}/v1/projects/${PROJECT_ID}/databases/(default)/documents/pessoas/${id}?updateMask.fieldPaths=nameFold`,
    {
      method: "PATCH",
      headers: {
        "Content-Type": "application/json",
        Authorization: "Bearer owner",
      },
      body: JSON.stringify({
        fields: { nameFold: { stringValue: foldName(name) } },
      }),
    },
  );
}

async function clearAll(): Promise<void> {
  await clearCollection(PRESCRICOES_URL);
  await clearCollection(PASSES_URL);
  await fetch(`${AGENDAMENTOS_URL}/${SEED_AGENDAMENTO_ID}`, {
    method: "DELETE",
    headers: { Authorization: "Bearer owner" },
  });
}

type FirestoreDoc = { fields?: Record<string, unknown> };
function stringField(doc: FirestoreDoc, field: string): string {
  const f = doc.fields?.[field] as { stringValue?: string } | undefined;
  return f?.stringValue ?? "";
}

// R1-W4: o pessoaId do atendente semeado (users.ts) é gerado pelo emulador —
// resolvido em RUNTIME via REST (sign-in idempotente + leitura de
// users/{uid}.pessoaId), nunca hardcoded.
async function resolveAtendentePessoaId(): Promise<string> {
  const atendente = USERS.find((u) => u.role === "atendente")!;
  const signInRes = await fetch(
    `${EMULATOR_AUTH}/identitytoolkit.googleapis.com/v1/accounts:signInWithPassword?key=${EMULATOR_API_KEY}`,
    {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        email: atendente.email,
        password: atendente.password,
        returnSecureToken: true,
      }),
    },
  );
  const { localId } = (await signInRes.json()) as { localId: string };
  const userDocRes = await fetch(`${USERS_URL}/${localId}`, {
    headers: { Authorization: "Bearer owner" },
  });
  const userDoc = (await userDocRes.json()) as FirestoreDoc;
  return stringField(userDoc, "pessoaId");
}

// Semeia um agendamento EMERGENCIAL (nasce realizado, sem slot) com o
// voluntário efetivo = atendente resolvida acima — atalho de setup mais
// curto que regular→PATCH, mesmo idioma do backend
// (seedAgendamentoRealizado em passes_integration_test.go).
async function seedAgendamentoRealizado(
  atendentePessoaId: string,
): Promise<void> {
  const now = new Date().toISOString();
  await fetch(`${AGENDAMENTOS_URL}/${SEED_AGENDAMENTO_ID}`, {
    method: "PATCH",
    headers: {
      "Content-Type": "application/json",
      Authorization: "Bearer owner",
    },
    body: JSON.stringify({
      fields: {
        date: { stringValue: todayTorontoISO() },
        slot: { stringValue: "" },
        status: { stringValue: "realizado" },
        notes: { stringValue: "" },
        pessoaId: { stringValue: SEED_PESSOA_ID },
        createdAt: { timestampValue: now },
        createdBy: { stringValue: "e2e-seed" },
        updatedAt: { timestampValue: now },
        isEmergency: { booleanValue: true },
        plannedVolunteerPessoaId: { stringValue: "" },
        actualVolunteerPessoaId: { stringValue: atendentePessoaId },
      },
    }),
  });
}

const ROTAS = [
  "/atendimento/recepcao",
  "/atendimento/passes",
  "/atendimento/agendamentos",
];

test.describe("matriz de acesso — rotas de af-passes-prescricoes", () => {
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
      test(`${rota} não acessa`, async ({ authedPage: page }) => {
        await page.goto(rota);
        await expect(page).not.toHaveURL(/\/atendimento/);
      });
    }
  });

  test.describe("role atendimento (voluntária)", () => {
    test.use({ role: "atendimento" });

    for (const rota of ROTAS) {
      test(`${rota} acessa`, async ({ authedPage: page }) => {
        await page.goto(rota);
        await expect(page).toHaveURL(new RegExp(`${rota}/?$`));
      });
    }
  });

  test.describe("role atendente", () => {
    test.use({ role: "atendente" });

    for (const rota of ROTAS) {
      test(`${rota} acessa`, async ({ authedPage: page }) => {
        await page.goto(rota);
        await expect(page).toHaveURL(new RegExp(`${rota}/?$`));
      });
    }
  });
});

test.describe("happy-path 1 — passe avulso pela porta", () => {
  test.use({ role: "atendimento" });

  test.beforeAll(clearAll);
  test.afterAll(clearAll);

  test("'Nova pessoa para passe' registra avulso e a pessoa aparece na lista com marca de hoje", async ({
    authedPage: page,
  }) => {
    await page.goto("/atendimento/recepcao");
    await expect(page.getByText("Ninguém marcado para hoje")).toBeVisible();

    await page
      .getByRole("button", { name: "Nova pessoa para passe", exact: true })
      .click();
    await page.locator('input[type="text"]').first().fill(SEED_AVULSO_NOME);
    await page.getByRole("button", { name: /^Criar/ }).click();
    await expect(page.getByText("Vinculado ao catálogo")).toBeVisible();
    await page
      .getByRole("button", { name: "Registrar passe", exact: true })
      .click();

    // Estado persistido: a pessoa aparece na lista e já tem a ação de
    // desfazer o passe de hoje (recebeuPasseHoje=true) — nunca "Recebeu
    // passe" de novo (PSS-010 revisado, R1-B5: avulso == sem série ativa).
    const card = page.locator(".checkin-passe-card", {
      hasText: SEED_AVULSO_NOME,
    });
    await expect(card).toBeVisible();
    await expect(
      card.getByRole("button", { name: "Excluir passe de hoje" }),
    ).toBeVisible();
    await expect(
      card.getByRole("button", { name: "Recebeu passe" }),
    ).toHaveCount(0);
  });
});

test.describe("happy-path 2+3 — prescrever, progredir, concluir, excluir reverte", () => {
  test.beforeAll(clearAll);
  test.afterAll(clearAll);

  test.describe("2. atendente prescreve e a série progride até concluir", () => {
    test.use({ role: "atendente" });

    test("prescrever total 2 → 'Recebeu passe' duas vezes conclui a série", async ({
      authedPage: page,
    }) => {
      const atendentePessoaId = await resolveAtendentePessoaId();
      // Buscável: o teste 3 (mesmo describe pai) acha esta pessoa pelo
      // PessoaPicker de /atendimento/passes — precisa de nameFold.
      await seedPessoaBuscavel(SEED_PESSOA_ID, SEED_PESSOA_NOME, "");
      await seedAgendamentoRealizado(atendentePessoaId);

      await page.goto("/atendimento/agendamentos");
      const card = page.locator(".agendamento-card", {
        hasText: SEED_PESSOA_NOME,
      });
      await expect(card).toBeVisible();
      await card
        .getByRole("button", { name: "Prescrever passes", exact: true })
        .click();

      const form = page.locator('form:has-text("Prescrever passes")');
      await expect(form).toBeVisible();
      await form.locator('input[inputmode="numeric"]').fill("2");
      await form
        .getByRole("button", { name: "Prescrever", exact: true })
        .click();
      await expect(
        page.getByText(`Prescrição registrada para ${SEED_PESSOA_NOME}.`),
      ).toBeVisible();

      await page.goto("/atendimento/recepcao");
      const checkinCard = page.locator(".checkin-passe-card", {
        hasText: SEED_PESSOA_NOME,
      });
      await expect(checkinCard).toBeVisible();
      await expect(checkinCard.getByText("0 de 2 passes")).toBeVisible();

      await checkinCard
        .getByRole("button", { name: "Recebeu passe", exact: true })
        .click();
      await expect(checkinCard.getByText("1 de 2 passes")).toBeVisible();

      // F1 (Fase 5, achado residual — Analyst vence): o gate de "Recebeu
      // passe" é simétrico ao de agendamento — some da entrada assim que a
      // pessoa recebe UM passe hoje, mesmo com a série ainda ativa
      // (totalPrescrito 2). A lista de check-in não registra um segundo
      // passe da mesma pessoa no mesmo dia; quem progride a série além do
      // 1º passe do dia é o fluxo avulso (R1-B5: "Nova pessoa para passe"
      // vincula automaticamente à série ativa da pessoa) ou excluir e
      // registrar de novo.
      await expect(
        checkinCard.getByRole("button", { name: "Recebeu passe" }),
      ).toHaveCount(0);
      await expect(
        checkinCard.getByRole("button", { name: "Excluir passe de hoje" }),
      ).toBeVisible();

      // Progride a série para 2 de 2 pelo fluxo avulso — mesma pessoa, sem
      // passar pelo gate da lista.
      await page
        .getByRole("button", { name: "Nova pessoa para passe", exact: true })
        .click();
      await page.locator('input[type="text"]').first().fill(SEED_PESSOA_NOME);
      await page
        .getByRole("option", { name: new RegExp(SEED_PESSOA_NOME) })
        .click();
      await expect(page.getByText("Vinculado ao catálogo")).toBeVisible();
      await page
        .getByRole("button", { name: "Registrar passe", exact: true })
        .click();

      // R1-B2 (ver nota de divergência no topo do arquivo): a série
      // concluída HOJE permanece na lista, em estado terminal — some
      // sozinha só no dia seguinte, sem nenhuma escrita.
      await expect(checkinCard.getByText("2 de 2 passes")).toBeVisible();
      await expect(
        checkinCard.getByRole("button", { name: "Recebeu passe" }),
      ).toHaveCount(0);
      await expect(
        checkinCard.getByRole("button", { name: "Excluir passe de hoje" }),
      ).toBeVisible();
    });
  });

  test.describe("3. excluir o último passe pelo histórico reverte a série", () => {
    test.use({ role: "atendimento" });

    test("histórico da pessoa → excluir o passe mais recente → série volta a 1 de 2 na Recepção", async ({
      authedPage: page,
    }) => {
      await page.goto("/atendimento/passes");
      await page.locator('input[type="text"]').first().fill(SEED_PESSOA_NOME);
      await page
        .getByRole("option", { name: new RegExp(SEED_PESSOA_NOME) })
        .click();
      await expect(page.getByText("Vinculado ao catálogo")).toBeVisible();

      // Duas linhas de passe (hoje, ambas) — a mais recente é a 1ª (mais
      // recente primeiro, contrato de HistoricoPessoa). Exclui a primeira.
      const passesList = page
        .locator(".secao", { hasText: "Passes" })
        .locator(".passe-item");
      await expect(passesList).toHaveCount(2);
      await passesList
        .first()
        .getByRole("button", { name: "Excluir", exact: true })
        .click();
      await passesList
        .first()
        .getByRole("button", { name: "Confirmar", exact: true })
        .click();
      await expect(passesList).toHaveCount(1);

      // Estado persistido: a série voltou a "ativo" com 1 de 2 — confirma na
      // própria página de histórico (progressoLabel) e na Recepção.
      await expect(page.getByText("1 de 2 passes")).toBeVisible();
      await expect(page.getByText("Ativa", { exact: true })).toBeVisible();

      await page.goto("/atendimento/recepcao");
      const checkinCard = page.locator(".checkin-passe-card", {
        hasText: SEED_PESSOA_NOME,
      });
      await expect(checkinCard).toBeVisible();
      await expect(checkinCard.getByText("1 de 2 passes")).toBeVisible();
      // F1 (Fase 5, achado residual): o passe restante ainda tem
      // sessionDate === hoje, então recebeuPasseHoje continua true — o gate
      // simétrico mantém "Recebeu passe" escondido (a pessoa já recebeu um
      // passe hoje, mesmo a série tendo voltado a "ativo" com 1 de 2).
      await expect(
        checkinCard.getByRole("button", { name: "Recebeu passe" }),
      ).toHaveCount(0);
      await expect(
        checkinCard.getByRole("button", { name: "Excluir passe de hoje" }),
      ).toBeVisible();
    });
  });
});

test.describe("happy-path 4 — ação ausente para quem não é o voluntário efetivo", () => {
  test.use({ role: "atendimento" });

  test.beforeAll(async () => {
    await clearAll();
    const atendentePessoaId = await resolveAtendentePessoaId();
    await seedPessoa(SEED_PESSOA_ID, SEED_PESSOA_NOME, "");
    await seedAgendamentoRealizado(atendentePessoaId);
  });
  test.afterAll(clearAll);

  test("voluntária (não é a actualVolunteer) não vê 'Prescrever passes' no mesmo agendamento", async ({
    authedPage: page,
  }) => {
    await page.goto("/atendimento/agendamentos");
    const card = page.locator(".agendamento-card", {
      hasText: SEED_PESSOA_NOME,
    });
    await expect(card).toBeVisible();
    await expect(
      card.getByRole("button", { name: "Prescrever passes" }),
    ).toHaveCount(0);
  });
});
