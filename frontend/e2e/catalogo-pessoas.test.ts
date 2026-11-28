import { test, expect } from "./fixtures/index.ts";
import { buscarNoPicker, criarPessoaNoPicker } from "./picker.ts";
import { EMULATOR_FIRESTORE, PROJECT_ID } from "./users.ts";
import {
  clearNonFixturePessoas,
  FIXTURE_PESSOA_PREFIX,
} from "./global-setup.ts";

/**
 * Smoke E2E do catálogo central de pessoas (catalogo-pessoas).
 *
 * Exercita o caminho feliz de MUTAÇÃO via UI (AD-023 / L-001): o PessoaPicker
 * embutido no form de encaixe da Recepção. Três passos encadeados num único
 * teste (o estado precisa persistir entre eles para provar a não-duplicata):
 *   1. Nome inédito → sem sugestão → "Criar" → cria Pessoa + encaixe vinculado.
 *   2. Mesmo nome (prefixo) → sugestão aparece → selecionar → vincula à MESMA
 *      Pessoa (sem duplicata: a coleção `pessoas` continua com 1 doc).
 *   3. Busca por telefone: digitar o telefone (canonizado por guessE164) sugere
 *      a mesma Pessoa.
 *
 * Backend real via emulator (batch + audit; GET/POST /pessoas) — sem mock.
 * Pré-requisito: `just all` rodando (emulators + api + dev).
 *
 * Idempotência (AD-023): limpa `pessoas` E `agendamentos` no emulator
 * antes/depois via Bearer owner (bypassa security rules, igual ao global-setup).
 * `pessoas` usa `clearNonFixturePessoas` — apagar a coleção inteira orfaniza
 * `users/{uid}.pessoaId` do fixture user "atendimento" usado por este
 * describe (P5/D1), e o próprio `role: "atendimento"` deste arquivo travaria
 * em "carregando". `countPessoas` exclui o mesmo prefixo pra manter a
 * contagem exata (1 doc = só o que o teste cria).
 */

const PESSOAS_URL = `${EMULATOR_FIRESTORE}/v1/projects/${PROJECT_ID}/databases/(default)/documents/pessoas`;
const AGENDAMENTOS_URL = `${EMULATOR_FIRESTORE}/v1/projects/${PROJECT_ID}/databases/(default)/documents/agendamentos`;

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

async function countPessoas(): Promise<number> {
  const r = await fetch(PESSOAS_URL, {
    headers: { Authorization: "Bearer owner" },
  });
  if (!r.ok) return 0;
  const { documents } = (await r.json()) as {
    documents?: Array<{ name: string }>;
  };
  return (documents ?? []).filter(
    (d) => !(d.name.split("/").pop() ?? "").startsWith(FIXTURE_PESSOA_PREFIX),
  ).length;
}

async function clearAll(): Promise<void> {
  await clearCollection(AGENDAMENTOS_URL);
  await clearNonFixturePessoas(PESSOAS_URL);
}

test.describe("catálogo de pessoas — encaixe assistido pelo PessoaPicker", () => {
  test.use({ role: "atendimento" });

  test.beforeAll(clearAll);
  test.afterAll(clearAll);

  const NOME = "Zenaida Testpessoa";
  const TELEFONE = "+14165551234";

  test("criar nova → reusar (sem duplicata) → buscar por telefone", async ({
    authedPage: page,
  }) => {
    // ── Passo 1: nome inédito → criar nova Pessoa + encaixe vinculado ──
    await page.goto("/atendimento/recepcao");
    await page.getByRole("button", { name: "Encaixe", exact: true }).click();

    // O 1º/2º inputs de texto do form são nome/telefone do PessoaPicker.
    const form = page.locator('form:has-text("Registrar encaixe")');
    // Sem match no catálogo (coleção limpa) → "Criar pessoa" na omnibar;
    // o helper confirma o vínculo na UI antes de registrar.
    await criarPessoaNoPicker(form, { nome: NOME, contato: TELEFONE });

    await page.getByRole("button", { name: "Registrar", exact: true }).click();

    // Encaixe aparece na lista do dia; catálogo tem exatamente 1 pessoa.
    // Locator escopado ao card: `getByText(NOME)` sozinho casa TAMBÉM o
    // snackbar do PessoaPicker (`Pessoa "<nome>" criada e vinculada.`), que
    // fica 5s em tela. Isso deixava a asserção ambígua e dependente de timing —
    // ou passava casando só o snackbar (falso conforto: a lista podia estar
    // vazia), ou explodia em strict mode quando snackbar e card coexistiam.
    await expect(
      page.locator(".agendamento-card", { hasText: NOME }),
    ).toBeVisible();
    await expect.poll(countPessoas, { timeout: 5000 }).toBe(1);

    // ── Passo 2: mesmo nome (prefixo) → sugestão → vincular à existente ──
    await page.getByRole("button", { name: "Encaixe", exact: true }).click();
    await buscarNoPicker(form, "Zenaida");

    // Sugestão da Pessoa já cadastrada aparece; selecionar vincula.
    const sugestao = page.getByRole("option", { name: new RegExp(NOME) });
    await expect(sugestao).toBeVisible();
    await sugestao.click();
    await expect(page.getByText("Vinculado ao catálogo")).toBeVisible();

    await page.getByRole("button", { name: "Registrar", exact: true }).click();

    // Sem duplicata: continua 1 pessoa no catálogo (2 encaixes vinculados a ela).
    await expect.poll(countPessoas, { timeout: 5000 }).toBe(1);

    // ── Passo 3: busca por telefone sugere a mesma Pessoa ──
    await page.getByRole("button", { name: "Encaixe", exact: true }).click();
    // A omnibar é uma caixa só: o telefone (e agora também o FINAL do número)
    // vai na mesma caixa do nome.
    await buscarNoPicker(form, TELEFONE);

    const sugestaoTel = page.getByRole("option", { name: new RegExp(NOME) });
    await expect(sugestaoTel).toBeVisible();

    // ── Passo 4: os 4 últimos dígitos também acham a mesma Pessoa ──
    await buscarNoPicker(form, TELEFONE.slice(-4));
    await expect(sugestaoTel).toBeVisible();
  });
});
