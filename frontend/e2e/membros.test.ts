import { test, expect } from "./fixtures/index.ts";
import { EMULATOR_FIRESTORE, PROJECT_ID } from "./users.ts";
import { clearNonFixturePessoas } from "./global-setup.ts";

/**
 * Smoke E2E do módulo Membros Anuais (membros-anuais).
 *
 * Matriz de acesso (guard por roles.membros) em /membros e /membros/<id> +
 * happy-path crítico do secretario (criar via PessoaPicker com registro no
 * ano passado → pendente → renovar o ano corrente → em dia; unicidade de
 * pessoa) + visibilidade por papel do voluntario (vê o CONTATO da Pessoa,
 * não vê endereço nem o telefone de filiação, sem editar/excluir, renovação
 * funciona). Backend real via emulator (RunTransaction + audit) — sem mock.
 *
 * Rótulo "Telefone:" do CONTATO da Pessoa virou "Contato:" na feature
 * contato-whatsapp-pessoa (D1) — o rótulo "Telefone (filiação):" passou a
 * ser o campo NOVO, restrito a secretario (contato-whatsapp-pessoa.test.ts
 * cobre a criação/visibilidade dele; aqui só a asserção negativa herdada).
 *
 * Pré-requisito: `just all` rodando (emulators + api + dev).
 *
 * Idempotência: limpa `membros`, `pessoas` e `audit` no emulator antes/depois
 * (Bearer owner bypassa as security rules, mesmo padrão do global-setup.ts).
 * `pessoas` usa `clearNonFixturePessoas` (não o `clearCollection` cego) —
 * P5 (D1) moveu os PAPÉIS dos fixture users pra lá; apagar a coleção
 * inteira orfaniza `users/{uid}.pessoaId` de todo mundo, travando a matriz
 * de acesso em "carregando" pra sempre.
 */

const MEMBROS_URL = `${EMULATOR_FIRESTORE}/v1/projects/${PROJECT_ID}/databases/(default)/documents/membros`;
const PESSOAS_URL = `${EMULATOR_FIRESTORE}/v1/projects/${PROJECT_ID}/databases/(default)/documents/pessoas`;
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

async function clearAll(): Promise<void> {
  await clearCollection(MEMBROS_URL);
  await clearNonFixturePessoas(PESSOAS_URL);
  await clearCollection(AUDIT_URL);
}

test.beforeAll(clearAll);
test.afterAll(clearAll);

// Abre o form "Novo membro" na listagem.
async function abrirNovoMembroForm(
  page: import("@playwright/test").Page,
): Promise<void> {
  await page.getByRole("button", { name: "Novo membro" }).click();
}

// Navega o DatePicker "Data de registro" 12 meses para trás (mesmo mês, ano
// anterior) e seleciona o dia 01 — dataRegistro cai no ano passado, o membro
// nasce "pendente" (sem cobertura do ano corrente). Popup fecha ao selecionar.
async function selecionarDataRegistroAnoPassado(
  page: import("@playwright/test").Page,
): Promise<string> {
  const now = new Date();
  const anoPassado = now.getFullYear() - 1;
  const mes = String(now.getMonth() + 1).padStart(2, "0");
  const iso = `${anoPassado}-${mes}-01`;

  await page.getByRole("button", { name: /^Data de registro/ }).click();
  for (let i = 0; i < 12; i++) {
    await page.getByRole("button", { name: "Mês anterior" }).click();
  }
  await page.locator(`button[data-iso="${iso}"]`).click();
  return iso;
}

test.describe("matriz de acesso — /membros", () => {
  test.describe("sem role", () => {
    test.use({ role: "sem-role" });

    test("/membros redireciona para /espera", async ({ authedPage: page }) => {
      await page.goto("/membros");
      await expect(page).toHaveURL(/\/espera/);
    });

    test("/membros/<id> redireciona para /espera", async ({
      authedPage: page,
    }) => {
      await page.goto("/membros/e2e-fake-id");
      await expect(page).toHaveURL(/\/espera/);
    });
  });

  test.describe("role almoco (sem roles.membros)", () => {
    test.use({ role: "almoco" });

    test("/membros não acessa — redireciona fora", async ({
      authedPage: page,
    }) => {
      await page.goto("/membros");
      await expect(page).not.toHaveURL(/\/membros/);
    });

    test("/membros/<id> não acessa — redireciona fora", async ({
      authedPage: page,
    }) => {
      await page.goto("/membros/e2e-fake-id");
      await expect(page).not.toHaveURL(/\/membros\/e2e-fake-id/);
    });
  });

  test.describe("role membros-voluntario", () => {
    test.use({ role: "membros-voluntario" });

    test("acessa /membros", async ({ authedPage: page }) => {
      await page.goto("/membros");
      await expect(page).toHaveURL(/\/membros\/?$/);
    });
  });

  test.describe("role membros-secretario", () => {
    test.use({ role: "membros-secretario" });

    test("acessa /membros", async ({ authedPage: page }) => {
      await page.goto("/membros");
      await expect(page).toHaveURL(/\/membros\/?$/);
    });
  });
});

test.describe("secretario — cadastro, virada de status e unicidade", () => {
  test.use({ role: "membros-secretario" });

  const NOME = "Beatriz Membroteste";
  const TELEFONE = "+14165559876";

  test("criar via PessoaPicker (registro no ano passado) → pendente → renovar → em dia; duplicata rejeitada", async ({
    authedPage: page,
  }) => {
    await page.goto("/membros");
    await abrirNovoMembroForm(page);

    const form = page.locator('form:has-text("Novo membro")');
    await form.locator('input[type="text"]').nth(0).fill(NOME);
    await form.locator('input[type="text"]').nth(1).fill(TELEFONE);

    // Sem match no catálogo (coleção limpa) → aparece o botão "Criar".
    const criar = page.getByRole("button", { name: /^Criar/ });
    await expect(criar).toBeVisible();
    await criar.click();
    await expect(page.getByText("Vinculado ao catálogo")).toBeVisible();

    await selecionarDataRegistroAnoPassado(page);
    await page.getByRole("button", { name: "Cadastrar", exact: true }).click();

    // Listagem: membro aparece "pendente" (registro no ano passado, sem
    // renovação do ano corrente). Locator escopado ao card — getByText(NOME)
    // sozinho casaria também o texto do snackbar de sucesso do PessoaPicker.
    const card = page.locator(".membro-card", { hasText: NOME });
    await expect(card).toBeVisible();
    await expect(card.getByText("Pendente")).toBeVisible();

    // Abre o detalhe e registra a renovação do ano corrente (form já vem
    // com o ano corrente por default — só confirmar).
    await card.click();
    await expect(page).toHaveURL(/\/membros\/[^/]+$/);
    await expect(page.getByText("Pendente")).toBeVisible();

    await page.getByRole("button", { name: "Registrar", exact: true }).click();
    await expect(page.getByText("Em dia")).toBeVisible();

    // Unicidade: tentar cadastrar de novo a MESMA pessoa (via sugestão do
    // catálogo) → 409 com mensagem pt-BR visível.
    await page.goto("/membros");
    await abrirNovoMembroForm(page);
    const form2 = page.locator('form:has-text("Novo membro")');
    await form2.locator('input[type="text"]').nth(0).fill("Beatriz");
    const sugestao = page.getByRole("option", { name: new RegExp(NOME) });
    await expect(sugestao).toBeVisible();
    await sugestao.click();
    await expect(page.getByText("Vinculado ao catálogo")).toBeVisible();

    await page.getByRole("button", { name: "Cadastrar", exact: true }).click();
    // Timeout explícito: o alvo é o snackbar de erro do 409, que o host remove
    // sozinho após AUTO_CLOSE_MS (5000ms). Com o default de 5000ms a janela da
    // asserção iguala a vida do alvo — margem zero se o round-trip atrasar num
    // runner de CI mais lento. Mesmo raciocínio de `SNACKBAR_TIMEOUT` em
    // `vinculo.test.ts`.
    await expect(
      page.getByText("esta pessoa já possui registro de membro"),
    ).toBeVisible({ timeout: 15_000 });
  });
});

test.describe("voluntario — visibilidade por papel", () => {
  test.use({ role: "membros-voluntario" });

  const NOME = "Carla Membroteste";
  const TELEFONE = "+14165551111";

  test("listagem/detalhe com telefone e sem endereço; sem editar/excluir; renovação funciona", async ({
    authedPage: page,
  }) => {
    await page.goto("/membros");
    await abrirNovoMembroForm(page);

    const form = page.locator('form:has-text("Novo membro")');
    await form.locator('input[type="text"]').nth(0).fill(NOME);
    await form.locator('input[type="text"]').nth(1).fill(TELEFONE);

    const criar = page.getByRole("button", { name: /^Criar/ });
    await expect(criar).toBeVisible();
    await criar.click();
    await expect(page.getByText("Vinculado ao catálogo")).toBeVisible();

    await selecionarDataRegistroAnoPassado(page);
    await page.getByRole("button", { name: "Cadastrar", exact: true }).click();

    // Listagem: nome aparece. Contato TAMBÉM — ele é dado da Pessoa, não do
    // Membro, e é incondicional desde a P8 (2026-08-07): BR-MBR-009 diz que os
    // campos restritos são `endereco` e o telefone de filiação, nunca o
    // contato (BR-ACL-015: "Contato é visível a qualquer papel do módulo").
    // Ver `toView` em membros/service.go.
    // Locator escopado ao card — getByText(NOME) sozinho casaria também o
    // texto do snackbar de sucesso do PessoaPicker.
    const card = page.locator(".membro-card", { hasText: NOME });
    await expect(card).toBeVisible();

    // Detalhe: contato visível, endereço e telefone de filiação não; sem
    // controles de editar/excluir — defesa em profundidade (o backend já não
    // envia `endereco` nem `telefone`).
    await card.click();
    await expect(page).toHaveURL(/\/membros\/[^/]+$/);
    await expect(page.getByText("Contato:")).toBeVisible();
    await expect(page.getByText(TELEFONE)).toBeVisible();
    await expect(page.getByText("Endereço:")).toHaveCount(0);
    await expect(page.getByText("Telefone (filiação):")).toHaveCount(0);
    await expect(
      page.getByRole("button", { name: "Editar", exact: true }),
    ).toHaveCount(0);
    await expect(
      page.getByRole("button", { name: "Excluir", exact: true }),
    ).toHaveCount(0);

    // Renovação é fato aditivo — voluntario pode registrar (BR-MBR-007).
    await expect(page.getByText("Pendente")).toBeVisible();
    await page.getByRole("button", { name: "Registrar", exact: true }).click();
    await expect(page.getByText("Em dia")).toBeVisible();
  });
});
