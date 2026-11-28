import { test, expect } from "./fixtures/index.ts";
import { EMULATOR_FIRESTORE, PROJECT_ID } from "./users.ts";
import { buscarNoPicker, criarPessoaNoPicker } from "./picker.ts";
import { clearNonFixturePessoas } from "./global-setup.ts";

/**
 * Smoke E2E da feature contato-whatsapp-pessoa.
 *
 * Matriz de visibilidade do campo restrito (telefone de filiação, D4) +
 * três happy-paths ponta a ponta (Architect §Smoke end-to-end, reescritos no
 * harden R2-B1):
 *   1. Contato username sobrevive ao round-trip e vira link — como almoco,
 *      criando a Pessoa pela PessoaPicker no form de nova reserva (a tela de
 *      catálogo NÃO cria nem monta link — allowCreate={false} — e
 *      membros-secretario não alcança nenhuma rota que monte link).
 *   2. Busca por username acha a pessoa — como membros-secretario em
 *      /membros/pessoas, digitando SEM @ e COM maiúscula (normalização).
 *   3. Telefone de Membros é restrito de verdade — asserção NEGATIVA para
 *      membros-voluntario, com valor DISTINTO do contato da Pessoa (L-006):
 *      é a única que falharia silenciosamente se o filtro fosse esquecido.
 *
 * Pré-requisito: `just all` rodando (emulators + api + dev).
 *
 * Idempotência: limpa `membros`, `audit`, pessoas não-fixture (via
 * clearNonFixturePessoas — NUNCA o clearCollection cego em `pessoas`, que
 * orfanizaria users/{uid}.pessoaId dos fixture users) e o evento/reservas
 * semeados pelo fluxo 1, antes/depois.
 */

const MEMBROS_URL = `${EMULATOR_FIRESTORE}/v1/projects/${PROJECT_ID}/databases/(default)/documents/membros`;
const PESSOAS_URL = `${EMULATOR_FIRESTORE}/v1/projects/${PROJECT_ID}/databases/(default)/documents/pessoas`;
const AUDIT_URL = `${EMULATOR_FIRESTORE}/v1/projects/${PROJECT_ID}/databases/(default)/documents/audit`;
const EVENTOS_BASE = `${EMULATOR_FIRESTORE}/v1/projects/${PROJECT_ID}/databases/(default)/documents/eventos`;
const SEED_EVENTO_ID = "e2e-contato-whatsapp-smoke";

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

async function seedEvento(): Promise<void> {
  const d = new Date();
  d.setDate(d.getDate() + 200);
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
  // Limpa subcoleção de reservas primeiro (emulador não faz cascade em DELETE de doc).
  const reservasUrl = `${EVENTOS_BASE}/${SEED_EVENTO_ID}/reservas`;
  await clearCollection(reservasUrl);
  await fetch(`${EVENTOS_BASE}/${SEED_EVENTO_ID}`, {
    method: "DELETE",
    headers: { Authorization: "Bearer owner" },
  });
}

async function clearAll(): Promise<void> {
  await clearEventoSemeado();
  await clearCollection(MEMBROS_URL);
  await clearNonFixturePessoas(PESSOAS_URL);
  await clearCollection(AUDIT_URL);
}

test.beforeAll(async () => {
  await clearAll();
  await seedEvento();
});
test.afterAll(clearAll);

// --- Matriz de visibilidade por role ---

test.describe("matriz de acesso", () => {
  test.describe("sem role", () => {
    test.use({ role: "sem-role" });

    test("/membros redireciona para /espera", async ({ authedPage: page }) => {
      await page.goto("/membros");
      await expect(page).toHaveURL(/\/espera/);
    });

    test("/membros/pessoas redireciona para /espera", async ({
      authedPage: page,
    }) => {
      await page.goto("/membros/pessoas");
      await expect(page).toHaveURL(/\/espera/);
    });

    test("/almoco/eventos/<id>/reservas não acessa", async ({
      authedPage: page,
    }) => {
      await page.goto(`/almoco/eventos/${SEED_EVENTO_ID}/reservas`);
      await expect(page).not.toHaveURL(/\/almoco\/eventos/);
    });
  });

  test.describe("role membros-voluntario", () => {
    test.use({ role: "membros-voluntario" });

    test("acessa /membros — visibilidade do telefone de filiação é a asserção negativa do fluxo 3", async ({
      authedPage: page,
    }) => {
      await page.goto("/membros");
      await expect(page).toHaveURL(/\/membros\/?$/);
    });

    test("acessa /membros/pessoas (gate próprio, BR-ACL-018)", async ({
      authedPage: page,
    }) => {
      await page.goto("/membros/pessoas");
      await expect(page).toHaveURL(/\/membros\/pessoas\/?$/);
    });

    test("/almoco/eventos/<id>/reservas não acessa", async ({
      authedPage: page,
    }) => {
      await page.goto(`/almoco/eventos/${SEED_EVENTO_ID}/reservas`);
      await expect(page).not.toHaveURL(/\/almoco\/eventos/);
    });
  });

  test.describe("role membros-secretario", () => {
    test.use({ role: "membros-secretario" });

    test("acessa /membros", async ({ authedPage: page }) => {
      await page.goto("/membros");
      await expect(page).toHaveURL(/\/membros\/?$/);
    });

    test("acessa /membros/pessoas", async ({ authedPage: page }) => {
      await page.goto("/membros/pessoas");
      await expect(page).toHaveURL(/\/membros\/pessoas\/?$/);
    });

    test("/almoco/eventos/<id>/reservas não acessa", async ({
      authedPage: page,
    }) => {
      await page.goto(`/almoco/eventos/${SEED_EVENTO_ID}/reservas`);
      await expect(page).not.toHaveURL(/\/almoco\/eventos/);
    });
  });

  test.describe("role almoco", () => {
    test.use({ role: "almoco" });

    test("acessa /almoco/eventos/<id>/reservas", async ({
      authedPage: page,
    }) => {
      await page.goto(`/almoco/eventos/${SEED_EVENTO_ID}/reservas`);
      await expect(page).toHaveURL(/\/reservas\/?$/);
    });

    test("/membros não acessa", async ({ authedPage: page }) => {
      await page.goto("/membros");
      await expect(page).not.toHaveURL(/\/membros\/?$/);
    });
  });
});

// --- Fluxo 1: contato username sobrevive ao round-trip e vira link ---
//
// Como almoco, no form de nova reserva: cria a Pessoa "Maria Silva" com
// contato "@maria.silva" pela PessoaPicker → submete a reserva → na lista de
// Reservas do evento, o link do contato tem href https://wa.me/maria.silva e
// title de WhatsApp. Prova a cadeia inteira: classificação (username),
// gravação (usernameKey), join `contact` no wire, e a troca waMeUrl→
// contactLink do Passo 24.
const NOME_USERNAME = "Maria Silva Contato E2E";
const USERNAME_DIGITADO = "@maria.silva.e2e";
const USERNAME_ESPERADO = "maria.silva.e2e"; // normalizado: sem @, minúsculo

test.describe("fluxo 1 — contato username vira link de WhatsApp (almoco)", () => {
  test.use({ role: "almoco" });

  test("cria reserva com contato username e vê o link na lista", async ({
    authedPage: page,
  }) => {
    await page.goto(`/almoco/eventos/${SEED_EVENTO_ID}/reservas`);
    await page.getByRole("button", { name: "Nova reserva" }).click();
    await expect(page).toHaveURL(/\/reservas\/novo\/?$/);

    // PessoaPicker: input[0]=nome, input[1]=contato (mesmo padrão de
    // reservas.test.ts/membros.test.ts — robusto ao m3-svelte, testing.md §7).
    await criarPessoaNoPicker(page, {
      nome: NOME_USERNAME,
      contato: USERNAME_DIGITADO,
    });

    // O form nasce vazio (reservas-anotacao-vagas): adicionar 1 Simples Adulto antes de submeter.
    await page
      .getByRole("button", { name: "Adicionar Simples Adulto" })
      .click();
    await page.getByRole("button", { name: "Criar reserva" }).click();
    await expect(page).toHaveURL(/\/reservas\/?$/);

    // Reserva aparece na lista com o link de WhatsApp por USERNAME — não por
    // número (é exatamente o que quebraria sem a troca waMeUrl→contactLink).
    const item = page.locator("li.item", { hasText: NOME_USERNAME });
    await expect(item).toBeVisible();
    const link = item.locator("a.contato-link");
    await expect(link).toHaveAttribute(
      "href",
      `https://wa.me/${USERNAME_ESPERADO}`,
    );
    await expect(link).toHaveAttribute("title", "Abrir no WhatsApp");
    await expect(link).toContainText(USERNAME_ESPERADO);
  });
});

// --- Fluxo 2: busca por username acha a pessoa (correção de escopo Q3) ---
//
// Como membros-secretario em /membros/pessoas, digitar "Maria.Silva.e2e" —
// SEM @, COM maiúscula — no campo de contato do picker e ver a pessoa do
// fluxo 1 sugerida. Cobre a normalização (@/caixa) da busca.
test.describe("fluxo 2 — busca por username acha a pessoa (membros-secretario)", () => {
  test.use({ role: "membros-secretario" });

  test("digitar sem @ e com maiúscula acha a pessoa gravada como @minúsculo", async ({
    authedPage: page,
  }) => {
    await page.goto("/membros/pessoas");

    // Omnibar (allowCreate=false): uma caixa só; "Maria.Silva.e2e" (sem @, com
    // maiúscula) vai para a busca de username do servidor.
    await buscarNoPicker(page, "Maria.Silva.e2e");

    const sugestao = page.getByRole("option", {
      name: new RegExp(NOME_USERNAME),
    });
    await expect(sugestao).toBeVisible();
    await sugestao.click();
    await expect(page.getByText("Vinculado ao catálogo")).toBeVisible();
  });
});

// --- Fluxo 3: telefone de Membros é restrito de verdade ---
//
// Como membros-secretario, cria Membro com telefone de filiação preenchido
// — valor DIFERENTE do contato da Pessoa (L-006/R2-N7, evita getByText
// casar dois nós). Depois, como membros-voluntario, abre o mesmo registro e
// assere que o telefone NÃO está na página — a asserção NEGATIVA é o teste
// da regra de privacidade, a única que falharia silenciosamente se o filtro
// fosse esquecido num dos caminhos de resposta.
const NOME_TELEFONE = "Roberto Filiacao E2E";
const CONTATO_PESSOA = "+14165557001";
const TELEFONE_FILIACAO = "+15145557002"; // distinto de CONTATO_PESSOA (L-006)
// A tela mostra os dois FORMATADOS (telefone-padrao-busca-final). A asserção
// negativa do voluntário precisa procurar a forma EXIBIDA: com o E.164 cru ela
// passaria sempre, depois da formatação (R2-W3).
const CONTATO_PESSOA_EXIBIDO = "+1 (416) 555-7001";
const TELEFONE_FILIACAO_EXIBIDO = "+1 (514) 555-7002";

// Estado compartilhado entre os dois testes deste fluxo — mesmo padrão de
// vinculo.test.ts (alvoPessoaId): os testes rodam em SÉRIE (workers:1,
// fullyParallel:false, playwright.config.ts), então o 2º pode ler o que o
// 1º gravou.
let membroTelefoneId = "";

test.describe("fluxo 3 — telefone de Membros restrito a secretario", () => {
  test.describe("secretario cadastra", () => {
    test.use({ role: "membros-secretario" });

    test("cria membro com telefone de filiação distinto do contato e vê os dois", async ({
      authedPage: page,
    }) => {
      await page.goto("/membros");
      await page.getByRole("button", { name: "Novo membro" }).click();
      const form = page.locator('form:has-text("Novo membro")');
      await criarPessoaNoPicker(form, {
        nome: NOME_TELEFONE,
        contato: CONTATO_PESSOA,
      });

      // Telefone (filiação) é o 3º input[type="text"] do form (a caixa única
      // da omnibar, endereço, telefone-filiação).
      const inputs = form.locator('input[type="text"]');
      await inputs.nth(2).fill(TELEFONE_FILIACAO);
      await page
        .getByRole("button", { name: "Cadastrar", exact: true })
        .click();

      const card = page.locator(".membro-card", { hasText: NOME_TELEFONE });
      await expect(card).toBeVisible();
      await card.click();
      await expect(page).toHaveURL(/\/membros\/[^/]+$/);
      membroTelefoneId = page.url().split("/").filter(Boolean).pop() ?? "";
      expect(membroTelefoneId).not.toBe("");

      // Secretario VÊ o telefone de filiação (distinto do contato).
      await expect(page.getByText("Telefone (filiação):")).toBeVisible();
      await expect(page.getByText(TELEFONE_FILIACAO_EXIBIDO)).toBeVisible();
    });
  });

  test.describe("voluntario relê — asserção negativa", () => {
    test.use({ role: "membros-voluntario" });

    test("não vê o telefone de filiação do mesmo registro", async ({
      authedPage: page,
    }) => {
      expect(membroTelefoneId).not.toBe(""); // depende do teste anterior ter rodado
      await page.goto(`/membros/${membroTelefoneId}`);
      await expect(page).toHaveURL(/\/membros\/[^/]+$/);

      // Contato da Pessoa continua visível (P8, incondicional).
      await expect(page.getByText("Contato:")).toBeVisible();
      await expect(page.getByText(CONTATO_PESSOA_EXIBIDO)).toBeVisible();

      // Telefone de filiação NÃO aparece — nem o rótulo, nem o valor. É a
      // asserção que pegaria o filtro esquecido em qualquer caminho de
      // resposta.
      await expect(page.getByText("Telefone (filiação):")).toHaveCount(0);
      await expect(page.getByText(TELEFONE_FILIACAO_EXIBIDO)).toHaveCount(0);
      await expect(page.getByText(TELEFONE_FILIACAO)).toHaveCount(0);
    });
  });
});
