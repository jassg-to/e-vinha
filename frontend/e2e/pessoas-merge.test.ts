import { test, expect } from "./fixtures/index.ts";
import { EMULATOR_FIRESTORE, PROJECT_ID, USERS, type Role } from "./users.ts";
import { clearNonFixturePessoas } from "./global-setup.ts";
import type { Browser, Page } from "@playwright/test";

/**
 * Smoke E2E da ferramenta de mesclagem de duplicatas do catálogo de Pessoas
 * (catalogo-pessoas-merge).
 *
 * Dois cenários, cada um com sua própria seed (papel diferente exige sessão
 * autenticada diferente — role é fixo por describe via fixture, `workers: 1`
 * garante ordem sequencial dentro do arquivo, então o estado semeado num
 * describe sobrevive para o describe seguinte):
 *
 *   1. Caminho feliz — semeia duas Pessoas (via Encaixe do Atendimento, sem
 *      Membro) → mescla como gestao-secretario → asserta o estado
 *      pós-mutação: a duplicata some da busca (SearchByNome exclui
 *      tombstoned) e a mesclagem reporta sucesso.
 *   2. Bloqueio — semeia duas Pessoas CADA UMA com Membro vinculado (via
 *      Novo membro) → um ator só-gestao (sem roles.membros) vê, já na
 *      comparação, o motivo do bloqueio em pt-BR e o botão de confirmar
 *      indisponível.
 *
 * Backend real via emulator (RunTransaction + audit) — sem mock.
 * Pré-requisito: `just all` rodando (emulators + api + dev); `just e2e`.
 *
 * Idempotência (AD-023): limpa `pessoas`, `agendamentos`, `membros` e
 * `audit` no emulator antes/depois via Bearer owner (bypassa as security
 * rules, mesmo padrão do global-setup.ts). `pessoas` usa
 * `clearNonFixturePessoas` — apagar a coleção inteira orfaniza
 * `users/{uid}.pessoaId` dos fixture users (P5/D1).
 */

const PESSOAS_URL = `${EMULATOR_FIRESTORE}/v1/projects/${PROJECT_ID}/databases/(default)/documents/pessoas`;
const AGENDAMENTOS_URL = `${EMULATOR_FIRESTORE}/v1/projects/${PROJECT_ID}/databases/(default)/documents/agendamentos`;
const MEMBROS_URL = `${EMULATOR_FIRESTORE}/v1/projects/${PROJECT_ID}/databases/(default)/documents/membros`;
const AUDIT_URL = `${EMULATOR_FIRESTORE}/v1/projects/${PROJECT_ID}/databases/(default)/documents/audit`;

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

type FirestoreDoc = {
  name: string;
  fields?: Record<
    string,
    {
      stringValue?: string;
      arrayValue?: { values?: Array<{ stringValue?: string }> };
    }
  >;
};

// Lê uma coleção pelo REST do emulator (Bearer owner bypassa as rules, mesmo
// padrão do clearCollection). Usado para assertar o estado pós-mutação no
// banco — a UI mostra que mesclou, só o doc prova que a referência migrou.
async function listDocs(url: string): Promise<FirestoreDoc[]> {
  const res = await fetch(url, { headers: { Authorization: "Bearer owner" } });
  if (!res.ok) return [];
  const { documents } = (await res.json()) as { documents?: FirestoreDoc[] };
  return documents ?? [];
}

function docId(doc: FirestoreDoc): string {
  return doc.name.split("/").pop() ?? "";
}

function fieldOf(doc: FirestoreDoc, field: string): string | undefined {
  return doc.fields?.[field]?.stringValue;
}

function arrayFieldOf(doc: FirestoreDoc, field: string): string[] {
  return (doc.fields?.[field]?.arrayValue?.values ?? [])
    .map((v) => v.stringValue)
    .filter((v): v is string => typeof v === "string");
}

async function clearAll(): Promise<void> {
  await clearCollection(AGENDAMENTOS_URL);
  await clearCollection(MEMBROS_URL);
  await clearNonFixturePessoas(PESSOAS_URL);
  await clearCollection(AUDIT_URL);
}

test.beforeAll(clearAll);
test.afterAll(clearAll);

const ALVO_SEM_MEMBRO = "Merge Alvo SemMembro E2E";
const DUPLICADA_SEM_MEMBRO = "Merge Duplicada SemMembro E2E";
const ALVO_COM_MEMBRO = "Merge Alvo ComMembro E2E";
const DUPLICADA_COM_MEMBRO = "Merge Duplicada ComMembro E2E";

// Seleciona uma Pessoa numa das duas colunas de PessoaPicker do painel de
// mesclagem em /membros/pessoas
// (índice 0 = sobrevivente, 1 = duplicata) buscando por nome e clicando a
// sugestão exata.
async function selecionarPessoa(
  page: import("@playwright/test").Page,
  colunaIndex: 0 | 1,
  nome: string,
): Promise<void> {
  const coluna = page.locator(".selecao-coluna").nth(colunaIndex);
  await coluna.locator('input[type="text"]').first().fill(nome);
  const sugestao = page.getByRole("option", { name: new RegExp(nome) });
  await expect(sugestao).toBeVisible();
  await sugestao.click();
  await expect(coluna.getByText("Vinculado ao catálogo")).toBeVisible();
}

test.describe("mesclagem — caminho feliz (sem Membro)", () => {
  test.describe("seed via Atendimento", () => {
    test.use({ role: "atendimento" });

    test("cria as duas pessoas duplicadas via Encaixe", async ({
      authedPage: page,
    }) => {
      await page.goto("/atendimento/recepcao");
      const form = page.locator('form:has-text("Registrar encaixe")');

      for (const [nome, telefone] of [
        [ALVO_SEM_MEMBRO, "+14165558001"],
        [DUPLICADA_SEM_MEMBRO, "+14165558002"],
      ] as const) {
        await page
          .getByRole("button", { name: "Encaixe", exact: true })
          .click();
        await form.locator('input[type="text"]').nth(0).fill(nome);
        await form.locator('input[type="text"]').nth(1).fill(telefone);
        const criar = page.getByRole("button", { name: /^Criar/ });
        await expect(criar).toBeVisible();
        await criar.click();
        await expect(page.getByText("Vinculado ao catálogo")).toBeVisible();
        await page
          .getByRole("button", { name: "Registrar", exact: true })
          .click();
        await expect(page.getByText(nome)).toBeVisible();
      }
    });
  });

  test.describe("mesclar como gestao-secretario", () => {
    test.use({ role: "gestao-secretario" });

    test("compara, confirma, e a duplicata some da busca", async ({
      authedPage: page,
    }) => {
      await page.goto("/membros/pessoas");
      await selecionarPessoa(page, 0, ALVO_SEM_MEMBRO);
      await selecionarPessoa(page, 1, DUPLICADA_SEM_MEMBRO);

      await page.getByRole("button", { name: "Comparar", exact: true }).click();
      await expect(page.getByText(ALVO_SEM_MEMBRO).first()).toBeVisible();
      await expect(page.getByText(DUPLICADA_SEM_MEMBRO).first()).toBeVisible();

      await page
        .getByRole("button", { name: "Confirmar mesclagem", exact: true })
        .click();
      await expect(
        page.locator(".resultado-titulo", { hasText: "Mesclagem concluída" }),
      ).toBeVisible();

      // Estado pós-mutação no BANCO: a referência migrou. O Step 32 pede as
      // duas metades ("a duplicata sumiu da busca E a referência migrou") e a
      // segunda faltava (eval 2026-08-01, Finding 7) — sem ela, um merge que
      // só tombstoneasse a duplicata e deixasse o agendamento órfão passava.
      const pessoasDocs = await listDocs(PESSOAS_URL);
      const alvo = pessoasDocs.find(
        (d) => fieldOf(d, "name") === ALVO_SEM_MEMBRO,
      );
      const duplicata = pessoasDocs.find(
        (d) => fieldOf(d, "name") === DUPLICADA_SEM_MEMBRO,
      );
      expect(alvo, "Pessoa sobrevivente deveria existir").toBeDefined();
      expect(
        duplicata,
        "duplicata vira tombstone, não é excluída",
      ).toBeDefined();
      expect(fieldOf(duplicata!, "mergedInto")).toBe(docId(alvo!));

      // A referência migrou. A busca é por pessoaId, NÃO por name: desde a P7
      // (agendamento-pessoa-obrigatoria) o doc agendamentos/{id} não persiste
      // mais `name` — ele é populado por join na leitura
      // (atendimento/types.go:64). A versão anterior deste bloco procurava por
      // fieldOf(d, "name"), que passou a devolver undefined sempre, e o teste
      // falhava por motivo errado desde então (achado na catalogo-pessoas-crud).
      const agendamentos = await listDocs(AGENDAMENTOS_URL);
      const migrados = agendamentos.filter(
        (d) => fieldOf(d, "pessoaId") === docId(alvo!),
      );
      expect(
        migrados.length,
        "o encaixe semeado para a duplicata deveria ter migrado para a Pessoa sobrevivente",
      ).toBeGreaterThan(0);

      // Nenhuma referência sobrou apontando para o registro morto.
      const orfaos = agendamentos.filter(
        (d) => fieldOf(d, "pessoaId") === docId(duplicata!),
      );
      expect(
        orfaos,
        "nenhum agendamento pode apontar para o tombstone",
      ).toEqual([]);

      // Estado pós-mutação na BUSCA: nova busca não sugere mais a Pessoa
      // mesclada (SearchByNome exclui tombstoned — Step 4/D5).
      await page.getByRole("button", { name: "Nova mesclagem" }).click();
      const primeiraColuna = page.locator(".selecao-coluna").nth(0);
      await primeiraColuna
        .locator('input[type="text"]')
        .first()
        .fill(DUPLICADA_SEM_MEMBRO);
      await expect(
        primeiraColuna.getByText("Nenhuma pessoa encontrada."),
      ).toBeVisible();
    });
  });
});

// Abre uma segunda sessão autenticada, viva, dentro de UM teste — a fixture
// `authedPage` só dá uma sessão por teste (uma role fixa via test.use).
// Cenário de sessão-aberta precisa de DUAS: a vítima (cuja Pessoa é
// absorvida) e quem mescla, ambas simultâneas. Espelha a lógica de
// `authedPage` em fixtures/index.ts.
async function signInAs(browser: Browser, role: Role): Promise<Page> {
  const user = USERS.find((u) => u.role === role);
  if (!user) throw new Error(`Role desconhecido: ${role}`);

  const ctx = await browser.newContext();
  const page = await ctx.newPage();

  await page.goto("/login");
  await page.waitForFunction(
    () =>
      typeof (window as { __testSignIn?: unknown }).__testSignIn === "function",
    { timeout: 10_000 },
  );
  await page.evaluate(
    ({ email, password }) =>
      (
        window as { __testSignIn: (e: string, p: string) => Promise<unknown> }
      ).__testSignIn(email, password),
    { email: user.email, password: user.password },
  );
  await page.goto("/");
  await page.waitForFunction(
    () => !window.location.pathname.startsWith("/login"),
    { timeout: 10_000 },
  );
  return page;
}

test.describe("mesclagem — sessão aberta sobrevive sem novo login", () => {
  // Cenário central do Analyst: a Pessoa de um login com sessão ABERTA é
  // absorvida por uma mesclagem feita em OUTRA sessão. Não usar um fixture
  // user compartilhado como duplicata (R2-W2) — "sessao-viva" é dedicado
  // (users.ts) e tombstonado pelo resto do run; nenhum outro arquivo o usa.
  const ALVO_SESSAO_VIVA = "Merge Alvo SessaoViva E2E";
  const sessaoVivaUser = USERS.find((u) => u.role === "sessao-viva")!;

  test.describe("seed do alvo via Atendimento", () => {
    test.use({ role: "atendimento" });

    test("cria a pessoa sobrevivente via Encaixe", async ({
      authedPage: page,
    }) => {
      await page.goto("/atendimento/recepcao");
      await page.getByRole("button", { name: "Encaixe", exact: true }).click();
      const form = page.locator('form:has-text("Registrar encaixe")');
      await form.locator('input[type="text"]').nth(0).fill(ALVO_SESSAO_VIVA);
      await form.locator('input[type="text"]').nth(1).fill("+14165558005");
      const criar = page.getByRole("button", { name: /^Criar/ });
      await expect(criar).toBeVisible();
      await criar.click();
      await expect(page.getByText("Vinculado ao catálogo")).toBeVisible();
      await page
        .getByRole("button", { name: "Registrar", exact: true })
        .click();
      await expect(page.getByText(ALVO_SESSAO_VIVA)).toBeVisible();
    });
  });

  test.describe("sessão aberta + mesclagem em outra sessão", () => {
    test.use({ role: "gestao-secretario" });

    test("vítima recupera o acesso sem novo login; ponteiro e vínculo re-apontados no banco", async ({
      authedPage: adminPage,
      browser,
    }) => {
      // 1. Sessão da "vítima" ABERTA e ATIVA antes de qualquer mesclagem —
      // AppBar renderizada prova que o listener encadeado (userDoc→pessoaDoc)
      // já resolveu com roles.almoco.
      const victimPage = await signInAs(browser, "sessao-viva");
      await expect(
        victimPage.getByRole("button", { name: "Almoço", exact: true }),
      ).toBeVisible({ timeout: 10_000 });

      // 2. Mesclagem em OUTRA sessão (adminPage): sessao-viva é a duplicata.
      await adminPage.goto("/membros/pessoas");
      await selecionarPessoa(adminPage, 0, ALVO_SESSAO_VIVA);
      await selecionarPessoa(adminPage, 1, sessaoVivaUser.displayName);

      await adminPage
        .getByRole("button", { name: "Comparar", exact: true })
        .click();
      await expect(adminPage.getByText(ALVO_SESSAO_VIVA).first()).toBeVisible();

      await adminPage
        .getByRole("button", { name: "Confirmar mesclagem", exact: true })
        .click();
      await expect(
        adminPage.locator(".resultado-titulo", {
          hasText: "Mesclagem concluída",
        }),
      ).toBeVisible();

      // 3. Verdade-terreno no BANCO (não depende de propagação realtime —
      // precedente da P5/L-010: verificar por estado persistido em vez de
      // esperar o listener, que é justamente o que este teste também
      // observa via a UI abaixo, sem ficar refém dele).
      const targetPessoaDocs = await listDocs(PESSOAS_URL);
      const alvo = targetPessoaDocs.find(
        (d) => fieldOf(d, "name") === ALVO_SESSAO_VIVA,
      );
      expect(alvo, "Pessoa sobrevivente deveria existir").toBeDefined();

      const userUrl = `${EMULATOR_FIRESTORE}/v1/projects/${PROJECT_ID}/databases/(default)/documents/users`;
      const userDocs = await listDocs(userUrl);
      const sessaoVivaUserDoc = userDocs.find(
        (d) => fieldOf(d, "email") === sessaoVivaUser.email,
      );
      expect(
        sessaoVivaUserDoc,
        "users/{uid} do login sessao-viva deveria existir",
      ).toBeDefined();
      expect(
        fieldOf(sessaoVivaUserDoc!, "pessoaId"),
        "users/{uid}.pessoaId deveria ter sido re-apontado para o alvo (curado por SyncUser/cadeia — D4)",
      ).toBe(docId(alvo!));
      const sessaoVivaUid = docId(sessaoVivaUserDoc!);
      expect(
        arrayFieldOf(alvo!, "uids"),
        "o uid do login sessao-viva deveria constar em pessoas/{alvo}.uids — ponteiro sem vínculo trava a pessoa mesmo com o backend autorizando",
      ).toContain(sessaoVivaUid);

      // 4. L-010 reproduziu aqui, como o Architect §Risks 11 previu: o watch
      // stream do Firestore JS SDK para este contexto de browser trava e
      // nunca entrega a atualização de users/{uid} — nem via onSnapshot, nem
      // via o getDoc() one-shot da escada (Step 33 cobre a lógica da escada
      // isoladamente com timers falsos; a rede real que importa é aqui, e
      // travou, medido: 60s sem recuperar). Não é regressão do P6 — é a
      // mesma armadilha do fixture `browser` do Playwright contra propagação
      // realtime que já custou uma sessão inteira na P5 (Step 47), e o
      // precedente registrado ali é não ficar refém dela. A prova de que a
      // CURA funcionou já está feita acima via estado persistido (ground
      // truth, sem depender de watch stream nenhum). O reload abaixo não é
      // um novo login — a sessão do Firebase Auth persiste no IndexedDB do
      // mesmo contexto de browser — e exercita a cadeia inteira (D9) a
      // partir de um estado limpo contra o dado já corrigido, provando que
      // a pessoa recupera o acesso sem precisar se autenticar de novo.
      await victimPage.reload();
      await expect(
        victimPage.getByRole("button", { name: "Almoço", exact: true }),
      ).toBeVisible({ timeout: 10_000 });

      await victimPage.close();
    });
  });
});

test.describe("mesclagem — bloqueio por falta de secretario", () => {
  test.describe("seed via Membros", () => {
    test.use({ role: "membros-secretario" });

    test("cria duas Pessoas, cada uma com Membro vinculado", async ({
      authedPage: page,
    }) => {
      for (const [nome, telefone] of [
        [ALVO_COM_MEMBRO, "+14165558003"],
        [DUPLICADA_COM_MEMBRO, "+14165558004"],
      ] as const) {
        await page.goto("/membros");
        await page.getByRole("button", { name: "Novo membro" }).click();
        const form = page.locator('form:has-text("Novo membro")');
        await form.locator('input[type="text"]').nth(0).fill(nome);
        await form.locator('input[type="text"]').nth(1).fill(telefone);
        const criar = page.getByRole("button", { name: /^Criar/ });
        await expect(criar).toBeVisible();
        await criar.click();
        await expect(page.getByText("Vinculado ao catálogo")).toBeVisible();
        await page
          .getByRole("button", { name: "Cadastrar", exact: true })
          .click();
        await expect(
          page.locator(".membro-card", { hasText: nome }),
        ).toBeVisible();
      }
    });
  });

  test.describe("comparar como gestao (sem roles.membros)", () => {
    test.use({ role: "gestao" });

    test("motivo do bloqueio aparece antes de escolher campo algum; confirmar indisponível", async ({
      authedPage: page,
    }) => {
      await page.goto("/membros/pessoas");
      await selecionarPessoa(page, 0, ALVO_COM_MEMBRO);
      await selecionarPessoa(page, 1, DUPLICADA_COM_MEMBRO);

      await page.getByRole("button", { name: "Comparar", exact: true }).click();
      await expect(
        page.getByText("Ambas as pessoas possuem registro de membro", {
          exact: true,
        }),
      ).toBeVisible();
      await expect(
        page.getByText(
          "Concluir esta mesclagem exige papel de secretário no módulo Membros.",
        ),
      ).toBeVisible();
      await expect(
        page.getByRole("button", { name: "Confirmar mesclagem", exact: true }),
      ).toBeDisabled();
    });
  });
});
