import { defineConfig, devices } from "@playwright/test";

const CI = !!process.env.CI;

export default defineConfig({
  testDir: "./e2e",
  globalSetup: "./e2e/global-setup.ts",
  fullyParallel: false,
  workers: 1,
  // Retry continua 0 mesmo em CI, e isso é deliberado: os arquivos dividem UMA sessão de
  // emulador e alguns deixam estado permanente no run (pessoas-merge tombstoneia a Pessoa
  // do fixture `sessao-viva`, vinculo reaponta o uid de `vinculo-b`). Um retry rodaria
  // contra um mundo já mutado — falharia por outro motivo, ou passaria por acidente.
  retries: 0,
  // `test.only` esquecido reduz a suíte a um teste e o job sai VERDE com o resto não
  // executado — o mesmo falso verde do skip silencioso do backend (testing.md §3).
  forbidOnly: CI,
  // Em CI o run não é reproduzível à mão: ou o artefato sai deste job, ou não existe.
  reporter: CI ? [["list"], ["html", { open: "never" }]] : "list",
  use: {
    baseURL: "http://localhost:5173",
    // O app é usado em Toronto e o backend calcula "hoje" em America/Toronto. O runner do
    // GitHub roda em UTC: sem fixar o fuso, entre 19h e 24h de Toronto o browser acha que já
    // é amanhã e os fluxos "de hoje" (lista do dia, passe avulso, renovação) falham.
    timezoneId: "America/Toronto",
    // `on-first-retry` nunca captura nada com `retries: 0` — em CI grava o trace do teste
    // que falhou, que é a única janela para o que aconteceu dentro do browser do runner.
    trace: CI ? "retain-on-failure" : "on-first-retry",
  },
  projects: [
    {
      name: "e2e",
      use: { ...devices["Desktop Chrome"] },
    },
  ],
});
