import { test, expect } from "./fixtures/index.ts";
import { EMULATOR_FIRESTORE, PROJECT_ID, USERS, type Role } from "./users.ts";
import { clearNonFixturePessoas, seedPessoa } from "./global-setup.ts";
import type { Browser, Page } from "@playwright/test";

/**
 * Smoke E2E da catalogo-pessoas-consistencia (P12) — os dois happy-paths do
 * Architect.md §Smoke que só são observáveis no browser (L-001): F5 (nome
 * canônico no Caixa, estável entre recargas) e F4 (vínculo mesclado não
 * morre em erro cru). F2 fica de fora, por decisão do Architect (§Smoke
 * end-to-end) — é prova de autorização de backend, coberta com mais precisão
 * por integração sob emulador (voluntario_cadeia_integration_test.go).
 *
 * 🔴 DIVERGÊNCIA DE SPEC (achada rodando o teste, não chutada — registrar em
 * specs/STATE.md no Passo 34): o Architect.md pedia F4 na MESMA reserva do
 * F5 ("Na mesma reserva, abrir a superfície de edição do vínculo"). Rodando
 * de verdade: a transação da MESMA mesclagem que produz o F5 também RE-
 * APONTA a reserva de A pro id de B imediatamente (é o próprio mecanismo do
 * F2/A5 — reserva é uma classe de `classesUniformes`, sempre varrida na
 * transação principal) — então a reserva do F5 nunca fica "vinculada a um
 * tombstone" depois da mesclagem: pessoaId já sai a transação apontando
 * direto pro alvo, cured por construção. Não existe caminho 100% via UI para
 * produzir um vínculo NÃO curado depois de uma mesclagem real — só a janela
 * de corrida (D13, entre a leitura da transação principal e o commit), não
 * reproduzível deterministicamente num smoke e2e de um worker só. Por isso
 * F4 usa um SEGUNDO par (C/D), independente do par do F5, com o tombstone
 * de C SIMULADO por escrita direta em `mergedInto` — mesma técnica e MESMA
 * JUSTIFICATIVA dos testes de integração do backend desta mordida
 * (`tombstonear` em reserva_cadeia_integration_test.go/
 * voluntario_cadeia_integration_test.go: "nunca via pessoasmerge.Merge... a
 * varredura da mesclagem de verdade curaria a referência, esvaziando o
 * propósito do teste"). D (o alvo simulado) nunca é buscado pelo picker —
 * só lido por id via api.getPessoa — então nasce por `seedPessoa` (REST),
 * sem precisar de nameFold; C precisa nascer vivo pela UI porque uma reserva
 * real se vincula a ele antes do tombstone ser plantado (CreateReserva
 * rejeita tombstone, D16/A5b).
 *
 * Mecânica obrigatória que SOBREVIVE à divergência acima (Architect.md
 * §Smoke, R2-W6):
 *   - As Pessoas que o painel de mesclagem PRECISA BUSCAR POR NOME (A, B, C)
 *     nascem PELA API (nunca REST cru) — REST pula a canonização de
 *     nameFold/phoneKey e a Pessoa nasceria inconsistente, invisível pro
 *     PessoaPicker. "Pela API" aqui é "dirigindo a UI real", que é o que
 *     chama o backend de verdade — mesmo padrão de pessoas-merge.test.ts
 *     (Encaixe/Novo membro criam a Pessoa por baixo do capô).
 *   - A mesclagem A→B (a que o F5 mede) acontece PELA UI do painel
 *     (/membros/pessoas), como a operadora faria — não por REST.
 *   - `authedPage` fixa um papel por teste: são TRÊS testes no arquivo (um a
 *     mais que o Architect previa — consequência direta da divergência
 *     acima: F4 virou um cenário independente, então ganhou test() próprio
 *     em vez de continuar dentro do mesmo test() do F5), em ordem (gestao
 *     mescla A em B, depois almoco observa F5, depois almoco observa F4) —
 *     a semeadura roda ANTES dos três, numa sessão aberta manualmente em
 *     beforeAll (mesmo padrão de signInAs que pessoas-merge.test.ts usa
 *     para a sessão "vítima").
 *   - Pessoa B nasce vinculada a uma reserva num evento MAIS DISTANTE que o
 *     de A/C — a Caixa abre só o evento indicado por ?evento (A), então
 *     a reserva de B nunca aparece na MESMA tabela que a de A/C.
 *
 * Fixtures (não Pessoa de login semeado — nenhum papel é tombstoneado, nada
 * de estado permanente do run; por isso este arquivo NÃO entra na lista de
 * testing.md §7): Pessoas e eventos são criados a cada execução, com nomes
 * marcados por sufixo do arquivo — mesclagem é irreversível, reaproveitar um
 * registro de execução anterior mesclaria um tombstone na segunda execução.
 *
 * Backend real via emulator — sem mock. Pré-requisito: `just all` rodando
 * (emulators + api + dev), ou `just e2e-ci` (sobe/derruba sozinho).
 */

const SUFIXO = "Catalogo Consistencia E2E";
const NOME_A = `Zelda Absorvida ${SUFIXO}`;
const NOME_B = `Yara Sobrevivente ${SUFIXO}`;
const NOME_C = `Wanda Vinculo Nao Curado ${SUFIXO}`;
const NOME_D = `Vera Alvo Simulado ${SUFIXO}`;
const PESSOA_D_ID = "e2e-pessoa-catalogo-consistencia-d";

const EVENTOS_BASE = `${EMULATOR_FIRESTORE}/v1/projects/${PROJECT_ID}/databases/(default)/documents/eventos`;
const PESSOAS_URL = `${EMULATOR_FIRESTORE}/v1/projects/${PROJECT_ID}/databases/(default)/documents/pessoas`;
const AUDIT_URL = `${EMULATOR_FIRESTORE}/v1/projects/${PROJECT_ID}/databases/(default)/documents/audit`;

const EVENTO_A_ID = "e2e-catalogo-consistencia-a";
const EVENTO_B_ID = "e2e-catalogo-consistencia-b";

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

// seedEvento cria um evento com o mínimo de campos que CreateReserva exige —
// mesmo padrão de vinculo-editavel.test.ts / vinculo-obrigatorio-almoco.test.ts.
async function seedEvento(id: string, offsetDias: number): Promise<void> {
  const d = new Date();
  d.setDate(d.getDate() + offsetDias);
  const date = d.toISOString().slice(0, 10);
  const now = new Date().toISOString();
  await fetch(
    `${EVENTOS_BASE}/${id}?updateMask.fieldPaths=date&updateMask.fieldPaths=precoAdulto&updateMask.fieldPaths=precoInfantil&updateMask.fieldPaths=precoPote&updateMask.fieldPaths=precoTakeoutCompleto&updateMask.fieldPaths=meatCapacity&updateMask.fieldPaths=veganCapacity&updateMask.fieldPaths=meatRemaining&updateMask.fieldPaths=veganRemaining&updateMask.fieldPaths=createdAt&updateMask.fieldPaths=createdBy&updateMask.fieldPaths=updatedAt`,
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

async function clearEvento(id: string): Promise<void> {
  await clearCollectionAt(`${EVENTOS_BASE}/${id}/reservas`);
  await fetch(`${EVENTOS_BASE}/${id}`, {
    method: "DELETE",
    headers: { Authorization: "Bearer owner" },
  });
}

async function clearAll(): Promise<void> {
  await clearEvento(EVENTO_A_ID);
  await clearEvento(EVENTO_B_ID);
  await clearNonFixturePessoas(PESSOAS_URL);
  await clearCollectionAt(AUDIT_URL);
}

// signInAs abre uma sessão autenticada FORA do fixture authedPage (que fixa
// um papel por teste) — usado só na semeadura, em beforeAll, espelhando
// pessoas-merge.test.ts (mesmo helper, mesma razão: authedPage não está
// disponível fora de um test()).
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

// criarReservaComPessoaNova dirige /novo do jeito que a operadora faria:
// adiciona um item, digita o nome (não seleciona nada — pessoaId continua
// ""), cria a Pessoa pelo picker (chama o backend de verdade, canoniza
// nameFold) e submete a reserva. Mesmo padrão de
// vinculo-obrigatorio-almoco.test.ts (cenário 1).
async function criarReservaComPessoaNova(
  page: Page,
  eventoId: string,
  nome: string,
): Promise<void> {
  await page.goto(`/almoco/eventos/${eventoId}/reservas/novo`);
  await page.getByRole("button", { name: "Adicionar Simples Adulto" }).click();
  await page.locator('input[type="text"]').first().fill(nome);
  await page.getByRole("button", { name: `Criar "${nome}"` }).click();
  await expect(
    page.getByRole("button", { name: "Criar reserva" }),
  ).toBeEnabled();
  await page.getByRole("button", { name: "Criar reserva" }).click();
  await expect(page).toHaveURL(/\/reservas\/?$/);
  await expect(page.getByText(nome, { exact: true })).toBeVisible({
    timeout: 10000,
  });
}

// plantarTombstoneSimulado escreve mergedInto/mergedAt DIRETO no documento
// de duplicateId — NUNCA via pessoasmerge.Merge (ver doc-comment do arquivo,
// §Divergência de spec): a varredura de uma mesclagem real re-apontaria a
// reserva de duplicateId imediatamente, esvaziando o propósito do F4.
async function plantarTombstoneSimulado(
  duplicateId: string,
  targetId: string,
): Promise<void> {
  await fetch(
    `${PESSOAS_URL}/${duplicateId}?updateMask.fieldPaths=mergedInto&updateMask.fieldPaths=mergedAt`,
    {
      method: "PATCH",
      headers: {
        Authorization: "Bearer owner",
        "Content-Type": "application/json",
      },
      body: JSON.stringify({
        fields: {
          mergedInto: { stringValue: targetId },
          mergedAt: { timestampValue: new Date().toISOString() },
        },
      }),
    },
  );
}

let pessoaCId = "";

test.beforeAll(async ({ browser }) => {
  await clearAll();
  await seedEvento(EVENTO_A_ID, 11); // a Caixa abre A pelo ?evento (não depende do evento padrão)
  await seedEvento(EVENTO_B_ID, 45); // mais distante — reserva de B nunca aparece junto

  // D (alvo do tombstone simulado do F4) nunca é buscado por nome pelo
  // picker — só lido por id via api.getPessoa — então nasce por seedPessoa
  // (REST), sem precisar de nameFold.
  await seedPessoa(PESSOA_D_ID, NOME_D, "");

  const seedPage = await signInAs(browser, "almoco");
  // A: reserva no evento "próximo" — o F5 mede o nome exibido para ela.
  await criarReservaComPessoaNova(seedPage, EVENTO_A_ID, NOME_A);
  // B: reserva no evento MAIS DISTANTE, só para a Pessoa nascer canônica e
  // buscável pelo painel de mesclagem — nunca aparece na Caixa junto com A/C.
  await criarReservaComPessoaNova(seedPage, EVENTO_B_ID, NOME_B);
  // C: reserva TAMBÉM no evento "próximo" — o F4 abre a edição dela. Precisa
  // nascer vinculada a C ainda VIVA (CreateReserva rejeita tombstone).
  await criarReservaComPessoaNova(seedPage, EVENTO_A_ID, NOME_C);
  await seedPage.close();

  // Captura o id que a UI gerou pra C (buscando pelo nome via REST) — só
  // depois dele é que dá pra plantar o tombstone simulado.
  const pessoasSnap = await fetch(PESSOAS_URL, {
    headers: { Authorization: "Bearer owner" },
  });
  const { documents } = (await pessoasSnap.json()) as {
    documents?: Array<{
      name: string;
      fields?: { name?: { stringValue?: string } };
    }>;
  };
  const cDoc = (documents ?? []).find(
    (d) => d.fields?.name?.stringValue === NOME_C,
  );
  if (!cDoc) throw new Error(`Pessoa C (${NOME_C}) não encontrada pós-seed`);
  pessoaCId = cDoc.name.split("/").pop()!;

  await plantarTombstoneSimulado(pessoaCId, PESSOA_D_ID);
});

test.afterAll(clearAll);

// Seleciona uma Pessoa numa das duas colunas de PessoaPicker do painel de
// mesclagem em /membros/pessoas (índice 0 = sobrevivente, 1 = duplicata) —
// mesmo helper de pessoas-merge.test.ts.
async function selecionarPessoa(
  page: Page,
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

test.describe("mesclar A em B (papel gestao)", () => {
  test.use({ role: "gestao" });

  test("A é absorvida por B", async ({ authedPage: page }) => {
    await page.goto("/membros/pessoas");
    // Sobrevivente = B (o alvo do F5 é ver A resolvendo para B).
    await selecionarPessoa(page, 0, NOME_B);
    await selecionarPessoa(page, 1, NOME_A);

    await page.getByRole("button", { name: "Comparar", exact: true }).click();
    await expect(page.getByText(NOME_B).first()).toBeVisible();
    await expect(page.getByText(NOME_A).first()).toBeVisible();

    await page
      .getByRole("button", { name: "Confirmar mesclagem", exact: true })
      .click();
    await expect(
      page.locator(".resultado-titulo", { hasText: "Mesclagem concluída" }),
    ).toBeVisible();
  });
});

test.describe("Caixa e vínculo mesclado (papel almoco)", () => {
  test.use({ role: "almoco" });

  test("F5: Caixa mostra o nome canônico de B, estável entre recargas", async ({
    authedPage: page,
  }) => {
    await page.goto(`/almoco/caixa?evento=${EVENTO_A_ID}`);
    await expect(page.getByText(NOME_B)).toBeVisible({ timeout: 10000 });
    // Asserção negativa: o nome do registro ABSORVIDO não aparece em lugar
    // nenhum da tabela — é o sinal real de F1/F5, não só "B apareceu".
    await expect(page.getByText(NOME_A)).toHaveCount(0);

    // Recarregar e reasserir — é a recarga que hoje pode trocar o nome
    // exibido, porque muda quem chega primeiro entre a semeadura da listagem
    // (api.listReservas) e a resolução por id (api.getPessoa) — as duas
    // resolvem a cadeia agora (F1), então o resultado tem de ser estável.
    await page.reload();
    await expect(page.getByText(NOME_B)).toBeVisible({ timeout: 10000 });
    await expect(page.getByText(NOME_A)).toHaveCount(0);
  });

  test("F4: vínculo mesclado não morre em erro cru", async ({
    authedPage: page,
  }) => {
    await page.goto(`/almoco/caixa?evento=${EVENTO_A_ID}`);
    // A linha de C resolve (F1) pro nome de D — localizar por ele, não pelo
    // nome morto de C.
    const dataRow = page.locator("tr.tr", { hasText: NOME_D });
    await expect(dataRow).toBeVisible({ timeout: 10000 });
    await dataRow.getByRole("button", { name: "Editar reserva" }).click();

    const edicaoTr = page.locator("tr.tr-edicao");
    await expect(edicaoTr).toBeVisible();

    // Marca de pessoa mesclada visível, com o nome CANÔNICO (D) — não o
    // nome morto de C.
    await expect(
      edicaoTr.getByText(new RegExp(`${NOME_D}.*pessoa mesclada`)),
    ).toBeVisible();
    // Correção inline indisponível.
    await expect(
      edicaoTr.getByRole("button", { name: "Salvar correção da pessoa" }),
    ).toHaveCount(0);
    // "Trocar" continua disponível.
    await expect(
      edicaoTr.getByRole("button", { name: "Trocar" }),
    ).toBeVisible();

    // Asserção negativa que dá o sinal real: a mensagem CRUA do conflito de
    // servidor (PATCH /pessoas/{tombstoneado} → 409) nunca aparece — o
    // componente nunca tenta o PATCH enquanto está no estado "mesclada".
    await expect(
      page.getByText("esta pessoa foi mesclada com outra; busque novamente"),
    ).toHaveCount(0);
  });
});
