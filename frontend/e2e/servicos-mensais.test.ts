import { test, expect } from "./fixtures/index.ts";
import {
  EMULATOR_FIRESTORE,
  EMULATOR_AUTH,
  EMULATOR_API_KEY,
  PROJECT_ID,
  USERS,
} from "./users.ts";
import { seedPessoa } from "./global-setup.ts";

/**
 * Smoke E2E de af-servicos-mensais (Passo 21) — matriz de acesso da rota
 * nova (Architect.md §Smoke) + os dois happy-paths críticos: encaminhar
 * para um mês novo (auto-criação + herança de capacidade + paridade
 * virtual/real) e o gancho AGD-009 bloqueando a saída de `realizado`
 * enquanto a inscrição segue viva.
 *
 * Backend real via emulator (RunTransaction + audit) — sem mock.
 * Pré-requisito: `just all` rodando (emulators + api + dev). Rodar com
 * `just e2e` ou `just e2e-ci`.
 *
 * Idempotência: `servicosMensais`/`inscricoesServicoMensal` são limpas
 * inteiras e o agendamento semeado (id fixo
 * `e2e-agendamento-servicos-mensais-1`) é apagado, via REST com
 * `Authorization: Bearer owner`, antes de qualquer teste do arquivo —
 * mesmo padrão de passes.test.ts/atendimento.test.ts. Sem isso o segundo
 * run colide em 409 (duplicata de (tipo, periodo) e de inscrição).
 */

const SERVICOS_URL = `${EMULATOR_FIRESTORE}/v1/projects/${PROJECT_ID}/databases/(default)/documents/servicosMensais`;
const INSCRICOES_URL = `${EMULATOR_FIRESTORE}/v1/projects/${PROJECT_ID}/databases/(default)/documents/inscricoesServicoMensal`;
const AGENDAMENTOS_URL = `${EMULATOR_FIRESTORE}/v1/projects/${PROJECT_ID}/databases/(default)/documents/agendamentos`;
const USERS_URL = `${EMULATOR_FIRESTORE}/v1/projects/${PROJECT_ID}/databases/(default)/documents/users`;

const SEED_AGENDAMENTO_ID = "e2e-agendamento-servicos-mensais-1";
const SEED_PESSOA_ID = "e2e-pessoa-servicos-mensais";
const SEED_PESSOA_NOME = "Encaminhar Teste AF";

// Mensagem ÚNICA do gancho BR-AF-AGD-009 (MsgInscricaoVinculada,
// backend/internal/atendimento/servicos_types.go) — hardcoded aqui de
// propósito, mesmo padrão de membros.test.ts com a mensagem de duplicata.
const MSG_GANCHO_AGD009 =
  "existe inscrição em serviço mensal vinculada a este atendimento — cancele a(s) inscrição(ões) antes de continuar";

// O snackbar de erro fecha sozinho depois de AUTO_CLOSE_MS (5000ms) — mesmo
// raciocínio de SNACKBAR_TIMEOUT em vinculo.test.ts/membros.test.ts.
const SNACKBAR_TIMEOUT = 15_000;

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

async function clearAll(): Promise<void> {
  await clearCollection(SERVICOS_URL);
  await clearCollection(INSCRICOES_URL);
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

// R1-W4 (mesmo raciocínio de passes.test.ts): o pessoaId do atendente
// semeado (users.ts) é gerado pelo emulador — resolvido em RUNTIME via REST
// (sign-in idempotente + leitura de users/{uid}.pessoaId), nunca hardcoded.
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
// curto que regular→PATCH, mesmo idioma de passes.test.ts
// (seedAgendamentoRealizado).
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

test.beforeAll(clearAll);
test.afterAll(clearAll);

const ROTA = "/atendimento/servicos-mensais";

test.describe("matriz de acesso — /atendimento/servicos-mensais", () => {
  test.describe("sem role", () => {
    test.use({ role: "sem-role" });

    test(`${ROTA} redireciona para /espera`, async ({ authedPage: page }) => {
      await page.goto(ROTA);
      await expect(page).toHaveURL(/\/espera/);
    });
  });

  test.describe("role almoco", () => {
    test.use({ role: "almoco" });

    test(`${ROTA} não acessa (sem roles.atendimento)`, async ({
      authedPage: page,
    }) => {
      await page.goto(ROTA);
      await expect(page).not.toHaveURL(/\/atendimento/);
    });
  });

  // A linha que mais paga (Architect.md §Matriz): prova os DOIS níveis de
  // gate — ler é do módulo (roles.atendimento), escrever é do atendente. Um
  // smoke que só testasse sem-role × atendente passaria com os dois gates
  // colapsados num só.
  test.describe("role atendimento (voluntária) — acessa, sem ações de escrita", () => {
    test.use({ role: "atendimento" });

    test(`${ROTA} acessa, mas sem "Novo mês" nem "Criar mês"`, async ({
      authedPage: page,
    }) => {
      await page.goto(ROTA);
      await expect(page).toHaveURL(new RegExp(`${ROTA}/?$`));
      await expect(
        page.getByRole("button", { name: "Novo mês", exact: true }),
      ).toHaveCount(0);
      // Célula virtual (janela limpa pelo beforeAll do arquivo): a única
      // ação dela é "Criar mês" (R1-W3), e só para quem é atendente.
      const primeiraCelula = page.locator(".celula").first();
      await expect(primeiraCelula).toBeVisible();
      await expect(
        primeiraCelula.getByRole("button", { name: "Criar mês" }),
      ).toHaveCount(0);
    });
  });

  test.describe("role atendente — acessa, com ações de escrita", () => {
    test.use({ role: "atendente" });

    test(`${ROTA} acessa, com "Novo mês" e "Criar mês" visíveis`, async ({
      authedPage: page,
    }) => {
      await page.goto(ROTA);
      await expect(page).toHaveURL(new RegExp(`${ROTA}/?$`));
      await expect(
        page.getByRole("button", { name: "Novo mês", exact: true }),
      ).toBeVisible();
      const primeiraCelula = page.locator(".celula").first();
      await expect(primeiraCelula).toBeVisible();
      await expect(
        primeiraCelula.getByRole("button", { name: "Criar mês" }),
      ).toBeVisible();
    });
  });
});

test.describe("happy-path 1+2 — encaminhar para mês novo, depois o gancho AGD-009 bloqueia", () => {
  test.use({ role: "atendente" });

  test.beforeAll(async () => {
    await clearAll();
    const atendentePessoaId = await resolveAtendentePessoaId();
    await seedPessoa(SEED_PESSOA_ID, SEED_PESSOA_NOME, "");
    await seedAgendamentoRealizado(atendentePessoaId);
  });
  test.afterAll(clearAll);

  test("1. encaminhar para célula virtual de Irradiação → mês auto-criado, pessoa na lista de inscritos", async ({
    authedPage: page,
  }) => {
    await page.goto("/atendimento/agendamentos");
    const card = page.locator(".agendamento-card", {
      hasText: SEED_PESSOA_NOME,
    });
    await expect(card).toBeVisible();
    await card
      .getByRole("button", { name: "Serviço mensal", exact: true })
      .click();

    const picker = page.locator(".picker");
    await expect(picker).toBeVisible();
    const primeiroGrupo = picker.locator(".periodo-grupo").first();
    const celulaIrradiacao = primeiroGrupo.locator(".celula", {
      hasText: "Irradiação",
    });
    await celulaIrradiacao
      .getByRole("button", { name: "Inscrever", exact: true })
      .click();

    // Estado persistido imediato: o POST já retornou (onSuccess recebe a
    // InscricaoView do backend, não é otimismo local) — a lista de
    // inscrições deste atendimento passa a mostrar Irradiação.
    const painel = page.locator(".inscricoes-existentes");
    await expect(painel).toBeVisible();
    await expect(painel.getByText("Irradiação")).toBeVisible();

    // Segunda leitura, INDEPENDENTE (GET fresco em outra rota): o mês
    // deixou de ser virtual e a pessoa está na lista de inscritos —
    // cobre auto-criação (SVC-005), herança de capacidade (SVC-006) e
    // paridade virtual/real (SVC-008) de uma vez.
    await page.goto("/atendimento/servicos-mensais");
    const grupo = page.locator(".periodo-grupo").first();
    const celula = grupo.locator(".celula", { hasText: "Irradiação" });
    await expect(celula.getByText(/Inscritos: 1/)).toBeVisible();
    await celula
      .getByRole("button", { name: "Ver inscritos", exact: true })
      .click();
    await expect(celula.getByText(SEED_PESSOA_NOME)).toBeVisible();
  });

  test("2. gancho AGD-009 recusa sair de 'realizado' com a inscrição do teste 1 viva", async ({
    authedPage: page,
  }) => {
    await page.goto("/atendimento/agendamentos");
    const card = page.locator(".agendamento-card", {
      hasText: SEED_PESSOA_NOME,
    });
    await expect(card).toBeVisible();
    await card.getByRole("button", { name: "Editar", exact: true }).click();

    const form = page.locator('form:has-text("Editar agendamento")');
    await expect(form).toBeVisible();
    // Agendamento emergencial (sem slot) → o form não tem Select de
    // Horário; "Status" é o primeiro <select> do form. Trocar para
    // "Cancelado" some com o Select de voluntário efetivo (editStatus
    // deixa de ser "realizado"), então o payload manda só o status — o
    // caso que separa o 409 do gancho do 400 de precedência (R2-N4).
    await form.locator("select").first().selectOption({ label: "Cancelado" });
    await form.getByRole("button", { name: "Salvar", exact: true }).click();

    await expect(page.getByText(MSG_GANCHO_AGD009)).toBeVisible({
      timeout: SNACKBAR_TIMEOUT,
    });

    // A segunda metade (Architect.md §Happy-paths): confirma que a API
    // recusou de verdade, não só que a UI mostrou um erro — recarrega e
    // olha o status PERSISTIDO.
    await page.reload();
    const cardDepois = page.locator(".agendamento-card", {
      hasText: SEED_PESSOA_NOME,
    });
    await expect(cardDepois).toBeVisible();
    await expect(
      cardDepois.getByText("Realizado", { exact: true }),
    ).toBeVisible();
  });
});
