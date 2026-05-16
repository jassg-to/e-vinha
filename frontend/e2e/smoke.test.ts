import { test as base, expect } from "@playwright/test";
import { test } from "./fixtures/index.ts";

/**
 * Smoke tests dos guards de autenticação e autorização.
 * Servem como base — copie o padrão para testar features novas.
 *
 * Pré-requisito: `just all` rodando (emulators + api + dev).
 *
 * Padrão de navegação:
 *   - Testes sem auth: usam `base` (page padrão do Playwright, sem login)
 *   - Testes com auth: usam `authedPage` do fixture, já autenticado com o role escolhido
 *   - Após page.goto(), sempre usar waitForURL() ou expect(page).toHaveURL() para aguardar
 *     redirects dos guards (auth é assíncrono — a URL muda após Firebase resolver).
 */

base.describe("sem autenticação", () => {
  base.test("/ redireciona para /login", async ({ page }) => {
    await page.goto("/");
    await expect(page).toHaveURL(/\/login/);
  });
});

test.describe("usuário sem role", () => {
  test.use({ role: "sem-role" });

  test("/ redireciona para /espera", async ({ authedPage: page }) => {
    await page.goto("/");
    await expect(page).toHaveURL(/\/espera/);
  });

  test("não acessa /almoco — redireciona fora", async ({
    authedPage: page,
  }) => {
    await page.goto("/almoco");
    await expect(page).not.toHaveURL(/\/almoco/);
  });
});

test.describe("usuário com role almoco", () => {
  test.use({ role: "almoco" });

  test("acessa hub /", async ({ authedPage: page }) => {
    await page.goto("/");
    await expect(page).not.toHaveURL(/\/login/);
    await expect(page).not.toHaveURL(/\/espera/);
  });

  test("acessa /almoco", async ({ authedPage: page }) => {
    await page.goto("/almoco");
    await expect(page).toHaveURL(/\/almoco/);
  });

  test("não acessa /admin — redireciona fora", async ({ authedPage: page }) => {
    await page.goto("/admin");
    await expect(page).not.toHaveURL(/\/admin/);
  });
});

test.describe("usuário com role gestao (admin)", () => {
  test.use({ role: "gestao" });

  test("acessa /admin", async ({ authedPage: page }) => {
    await page.goto("/admin");
    await expect(page).toHaveURL(/\/admin/);
  });

  test("acessa /almoco", async ({ authedPage: page }) => {
    await page.goto("/almoco");
    await expect(page).toHaveURL(/\/almoco/);
  });
});
