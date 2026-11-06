import { test, expect } from "./fixtures/index.ts";

/**
 * E2E de ALCANCE da tela de catálogo (catalogo-pessoas-crud, D6/D7).
 *
 * Prova fim-a-fim a primeira exceção ao guard-por-layout do repo: a subrota
 * /membros/pessoas tem guarda PRÓPRIA que ALARGA a do layout hospedeiro
 * (roles.membros) para o gate do catálogo (BR-ACL-018).
 *
 * Três asserções, cada uma um papel diferente do espectro:
 *   1. `gestao` (SEM roles.membros) alcança a tela E vê o painel de mesclagem.
 *      É o caso que motivou o guard próprio: sem ele, a saída de /admin/pessoas
 *      teria tirado a mesclagem de uma admin sem papel de Membros.
 *   2. `almoco` alcança a tela e NÃO vê o painel de mesclagem (BR-ACL-019).
 *   3. `sem-role` não alcança a tela — mandada embora como qualquer rota
 *      guardada.
 *
 * Usa só fixtures que JÁ existem (users.ts) — nenhum user novo é semeado, e
 * nenhuma Pessoa é criada, então este arquivo não precisa de cleanup próprio.
 * Nota sobre o fixture `gestao`: ele é { gestao: "admin", almoco: "voluntario" }
 * (users.ts:47). A spec o chamava de "só-gestao", o que não descreve nenhum
 * fixture do repo — o que importa aqui é ele NÃO ter roles.membros, que é a
 * condição que o D6 endereça, e isso ele satisfaz.
 */

const PAINEL_MESCLAGEM = "Mesclar duplicatas";

test.describe("alcance do catálogo — gestao sem roles.membros", () => {
  test.use({ role: "gestao" });

  test("alcança /membros/pessoas e vê o painel de mesclagem", async ({
    authedPage: page,
  }) => {
    await page.goto("/membros/pessoas");

    // Não foi redirecionada para "/" pela guarda.
    await expect(
      page.getByRole("heading", { name: "Catálogo de pessoas" }),
    ).toBeVisible();
    expect(new URL(page.url()).pathname).toBe("/membros/pessoas");

    // roles.gestao → o painel de mesclagem é renderizado.
    await expect(
      page.getByRole("heading", { name: PAINEL_MESCLAGEM }),
    ).toBeVisible();
  });
});

test.describe("alcance do catálogo — voluntária só de almoco", () => {
  test.use({ role: "almoco" });

  test("alcança a tela mas NÃO vê o painel de mesclagem", async ({
    authedPage: page,
  }) => {
    await page.goto("/membros/pessoas");

    await expect(
      page.getByRole("heading", { name: "Catálogo de pessoas" }),
    ).toBeVisible();
    expect(new URL(page.url()).pathname).toBe("/membros/pessoas");

    // Sem roles.gestao: esconder é usabilidade; o gate real segue no servidor.
    await expect(
      page.getByRole("heading", { name: PAINEL_MESCLAGEM }),
    ).toHaveCount(0);
  });
});

test.describe("alcance do catálogo — sem nenhum papel do gate", () => {
  test.use({ role: "sem-role" });

  test("NÃO alcança a tela", async ({ authedPage: page }) => {
    await page.goto("/membros/pessoas");

    // A guarda manda embora. Quem não tem Pessoa/papel nenhum cai na tela de
    // espera pelo (app)/+layout; o que importa é não ficar no catálogo.
    await expect
      .poll(() => new URL(page.url()).pathname, { timeout: 5000 })
      .not.toBe("/membros/pessoas");
    await expect(
      page.getByRole("heading", { name: "Catálogo de pessoas" }),
    ).toHaveCount(0);
  });
});
