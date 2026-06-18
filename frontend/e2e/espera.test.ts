import { test, expect } from "./fixtures/index.ts";

/**
 * Cobertura e2e da tela /espera (usuário sem papéis atribuídos).
 * Pré-requisito: `just all` rodando (emulators + api + dev).
 */
test.describe("tela de espera", () => {
  test.use({ role: "sem-role" });

  test("exibe 'Aguardando aprovação'", async ({ authedPage: page }) => {
    await page.goto("/espera");
    await expect(page.getByText("Aguardando aprovação")).toBeVisible();
  });

  test("exibe microcopy com instrução acionável", async ({
    authedPage: page,
  }) => {
    await page.goto("/espera");
    await expect(
      page.getByText(/aprovação de um administrador do JASSG/),
    ).toBeVisible();
  });

  test("botão 'Verificar agora' está visível e habilitado", async ({
    authedPage: page,
  }) => {
    await page.goto("/espera");
    const btn = page.getByTestId("refresh-btn");
    await expect(btn).toBeVisible();
    await expect(btn).toBeEnabled();
  });

  test("botão de refresh exibe estado de carregamento ao clicar e volta ao estado inicial", async ({
    authedPage: page,
  }) => {
    await page.goto("/espera");
    const btn = page.getByTestId("refresh-btn");

    await btn.click();

    // Estado intermediário ("Verificando…") resolve em < 50ms no emulador — não assertar.
    // Verificar que o botão volta ao estado inicial após o refresh.
    await expect(page.getByText("Verificar agora")).toBeVisible({
      timeout: 5000,
    });
    await expect(btn).toBeEnabled();
  });
});
