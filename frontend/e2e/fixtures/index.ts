import { test as base, expect, type Page } from "@playwright/test";
import { USERS, type Role } from "../users.ts";

type Fixtures = {
  /** Role do usuário autenticado. Padrão: 'almoco'. */
  role: Role;
  /**
   * Página autenticada com o role escolhido.
   *
   * O login é feito via window.__testSignIn (disponível em modo emulator) no
   * início de cada teste. O IndexedDB persiste dentro do mesmo browser context,
   * então navegações posteriores (page.goto) mantêm o auth ativo.
   *
   * Uso:
   *   test.use({ role: 'gestao' });
   *   test('...', async ({ authedPage }) => { await authedPage.goto('/admin'); });
   */
  authedPage: Page;
};

export const test = base.extend<Fixtures>({
  role: ["almoco", { option: true }],

  authedPage: async ({ browser, role }, use) => {
    const user = USERS.find((u) => u.role === role);
    if (!user) throw new Error(`Role desconhecido: ${role}`);

    const ctx = await browser.newContext();
    const page = await ctx.newPage();

    // Navega para /login para que firebase.ts inicialize e exponha __testSignIn
    await page.goto("/login");
    await page.waitForFunction(
      () =>
        typeof (window as { __testSignIn?: unknown }).__testSignIn ===
        "function",
      { timeout: 10_000 },
    );

    // Faz sign-in: Firebase persiste o token no IndexedDB deste contexto.
    await page.evaluate(
      ({ email, password }) =>
        (
          window as { __testSignIn: (e: string, p: string) => Promise<unknown> }
        ).__testSignIn(email, password),
      { email: user.email, password: user.password },
    );

    // A página de login só redireciona via botão/OAuth — navegamos manualmente.
    // Firebase lê o token do IndexedDB na nova carga e mantém o auth para todo o contexto.
    await page.goto("/");

    // Aguarda o guard de auth resolver (não estar mais em /login)
    await page.waitForFunction(
      () => !window.location.pathname.startsWith("/login"),
      { timeout: 10_000 },
    );

    await use(page);
    await ctx.close();
  },
});

export { expect };
export type { Role };
