import { expect } from "@playwright/test";
import { test } from "./fixtures/index.ts";

/**
 * Smoke tests de acesso à página /almoco/cozinha.
 * Espelha o padrão de smoke.test.ts.
 *
 * Pré-requisito: `just all` rodando (emulators + api + dev).
 */

test.describe("usuário sem role", () => {
  test.use({ role: "sem-role" });

  test("não acessa /almoco/cozinha — redireciona fora", async ({
    authedPage: page,
  }) => {
    await page.goto("/almoco/cozinha");
    await expect(page).not.toHaveURL(/\/almoco/);
  });
});

test.describe("usuário com role almoco", () => {
  test.use({ role: "almoco" });

  test("acessa /almoco/cozinha", async ({ authedPage: page }) => {
    await page.goto("/almoco/cozinha");
    await expect(page).toHaveURL(/\/almoco\/cozinha/);
  });
});

test.describe("usuário com role gestao", () => {
  test.use({ role: "gestao" });

  test("acessa /almoco/cozinha", async ({ authedPage: page }) => {
    await page.goto("/almoco/cozinha");
    await expect(page).toHaveURL(/\/almoco\/cozinha/);
  });
});
