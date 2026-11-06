import { test, expect } from "./fixtures/index.ts";
import { EMULATOR_FIRESTORE, PROJECT_ID } from "./users.ts";
import { clearNonFixturePessoas } from "./global-setup.ts";

/**
 * Smoke E2E da correção de identidade (catalogo-pessoas-crud).
 *
 * Exercita o caminho de MUTAÇÃO via UI (AD-023 / L-001) na tela nova
 * /membros/pessoas: criar → buscar → abrir detalhe → corrigir o nome →
 * salvar → BUSCAR PELO NOME NOVO e achar.
 *
 * A última metade é o ponto: o modo de falha central da mordida é gravar
 * `name` sem recanonizar `nameFold`, que deixa a Pessoa correta no documento
 * e INENCONTRÁVEL pela busca — a operadora conclui que "sumiu". Reler o
 * detalhe passaria verde com a chave podre; só a busca pega.
 *
 * Backend real via emulator (PATCH /pessoas/{id} + audit no mesmo commit) — sem mock.
 * Pré-requisito: `just all` rodando (emulators + api + dev).
 *
 * CONTRATO DE FIXTURE (obrigatório neste arquivo, porque ele RENOMEIA uma
 * Pessoa e o global-setup NÃO re-semeia entre arquivos de teste):
 *   (a) nunca editar uma Pessoa cujo id comece com FIXTURE_PESSOA_PREFIX
 *       ("pessoa-") — renomear um doc de fixture é permanente para toda a
 *       execução e o cleanup não desfaz. Este teste cria a própria Pessoa
 *       pela UI, como o catalogo-pessoas.test.ts faz.
 *   (b) beforeAll/afterAll com clearNonFixturePessoas + clearCollection(audit)
 *       via Bearer owner (bypassa security rules, igual ao global-setup).
 *   (c) nunca clearCollection cru na coleção `pessoas` — apagar a coleção
 *       inteira orfaniza users/{uid}.pessoaId de todos os fixtures.
 */

const PESSOAS_URL = `${EMULATOR_FIRESTORE}/v1/projects/${PROJECT_ID}/databases/(default)/documents/pessoas`;
const AUDIT_URL = `${EMULATOR_FIRESTORE}/v1/projects/${PROJECT_ID}/databases/(default)/documents/audit`;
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

async function clearAll(): Promise<void> {
  await clearCollection(AGENDAMENTOS_URL);
  await clearCollection(AUDIT_URL);
  await clearNonFixturePessoas(PESSOAS_URL);
}

const NOME_ERRADO = "Maira Crudtest E2E";
const NOME_CORRIGIDO = "Maria Crudtest E2E";
const TELEFONE = "+14165553091";

test.describe("catálogo de pessoas — correção de identidade", () => {
  // Fixture "atendimento" ({ atendimento: "voluntario" }, users.ts:65): é o
  // único que satisfaz as DUAS necessidades deste teste sem semear user novo —
  // roles.atendimento para criar a Pessoa pela Recepção, e presença no gate do
  // catálogo (BR-ACL-018) para alcançar /membros/pessoas. Note que ele NÃO tem
  // roles.membros: a tela abrir para ele já é o D6 funcionando.
  test.use({ role: "atendimento" });

  test.beforeAll(clearAll);
  test.afterAll(clearAll);

  test("corrige o nome e a busca passa a achar pelo nome novo", async ({
    authedPage: page,
  }) => {
    // ── Semear a PRÓPRIA Pessoa pela UI (cláusula (a) do contrato) ──
    // Criada pelo picker da Recepção, que é onde o caminho de criação vive —
    // a tela de catálogo é de-duplicação e passa allowCreate={false}.
    await page.goto("/atendimento/recepcao");
    await page.getByRole("button", { name: "Encaixe", exact: true }).click();
    const form = page.locator('form:has-text("Registrar encaixe")');
    await form.locator('input[type="text"]').nth(0).fill(NOME_ERRADO);
    await form.locator('input[type="text"]').nth(1).fill(TELEFONE);
    const criar = page.getByRole("button", { name: /^Criar/ });
    await expect(criar).toBeVisible();
    await criar.click();
    await expect(page.getByText("Vinculado ao catálogo")).toBeVisible();

    // ── Buscar na tela de catálogo e abrir o detalhe ──
    await page.goto("/membros/pessoas");
    const localizador = page.locator(".bloco").filter({ hasText: "Localizar" });
    await localizador.locator('input[type="text"]').first().fill(NOME_ERRADO);
    const sugestao = page.getByRole("option", {
      name: new RegExp(NOME_ERRADO),
    });
    await expect(sugestao).toBeVisible();
    await sugestao.click();

    // Detalhe abriu com os valores atuais.
    const identidade = page.locator(".bloco").filter({ hasText: "Identidade" });
    await expect(identidade).toBeVisible();
    // getByRole, não input[type="text"]: o TextField do m3-svelte renderiza o
    // <input> SEM atributo type (vira textbox na árvore de acessibilidade).
    // Os inputs do PessoaPicker têm type="text", daí a diferença com o
    // localizador acima.
    const campoNome = identidade.getByRole("textbox", { name: "Nome" });
    await expect(campoNome).toHaveValue(NOME_ERRADO);

    // ── Corrigir e salvar ──
    await campoNome.fill(NOME_CORRIGIDO);
    await identidade.getByRole("button", { name: "Salvar" }).click();
    await expect(page.getByText("Pessoa atualizada.")).toBeVisible();

    // ── O que importa: a BUSCA acha pelo nome NOVO ──
    // Recarrega para partir de um estado de picker limpo.
    await page.goto("/membros/pessoas");
    const loc2 = page.locator(".bloco").filter({ hasText: "Localizar" });
    await loc2.locator('input[type="text"]').first().fill(NOME_CORRIGIDO);
    await expect(
      page.getByRole("option", { name: new RegExp(NOME_CORRIGIDO) }),
    ).toBeVisible();

    // ── E NÃO acha mais pelo nome antigo: a chave velha não ficou para trás ──
    await page.goto("/membros/pessoas");
    const loc3 = page.locator(".bloco").filter({ hasText: "Localizar" });
    await loc3.locator('input[type="text"]').first().fill(NOME_ERRADO);
    await expect(
      page.getByRole("option", { name: new RegExp(NOME_ERRADO) }),
    ).toHaveCount(0);
  });
});
