import { test, expect } from "./fixtures/index.ts";
import {
  EMULATOR_AUTH,
  EMULATOR_FIRESTORE,
  EMULATOR_API_KEY,
  PROJECT_ID,
} from "./users.ts";

/**
 * Smoke E2E do painel admin em tempo real (realtime-painel-admin, Passo 26).
 *
 * Happy-path crítico do Architect.md §Smoke: logado como gestao, cria-se uma
 * conta nova de verdade FORA do browser (accounts:signUp no emulador de
 * Auth + POST /api/v1/auth/sync com o idToken — o caminho real do primeiro
 * login, que o SyncUser usa pra criar `pessoas` + `users` na mesma
 * transação) e verifica que ela aparece no /admin JÁ ABERTO, sem reload,
 * dentro da janela do requisito (~5s, aqui com folga de 10s pro relógio de
 * CI — testing.md §7).
 *
 * API do backend em :5172 (scripts/e2e-ci.mjs); cross-origin com o dev
 * server em :5173, sem proxy do Vite (R2-N1 do CriticReview).
 *
 * A página SEMPRE renderiza os dois layouts (.desktop-only e .mobile-only,
 * só um visível por vez via CSS) — getByText(displayName) casaria com os
 * DOIS e violaria o modo estrito do Playwright, então os locators aqui são
 * escopados a `.desktop-only` (o visível no viewport padrão do Chrome
 * Desktop, 1280×720 — bem acima do breakpoint de 599px).
 *
 * Limpeza (afterAll): apaga users/{uid} e pessoas/{pessoaId} criados via
 * REST com Bearer owner, e a conta do Auth via accounts:delete com o
 * idToken (DELETE .../emulator/v1/projects/{p}/accounts apagaria TODOS os
 * usuários do emulador). Nome único por execução (timestamp) evita colisão
 * mesmo se a limpeza falhar numa execução anterior.
 */

const API_BASE_URL = "http://localhost:5172";
const USERS_URL = `${EMULATOR_FIRESTORE}/v1/projects/${PROJECT_ID}/databases/(default)/documents/users`;
const PESSOAS_URL = `${EMULATOR_FIRESTORE}/v1/projects/${PROJECT_ID}/databases/(default)/documents/pessoas`;

test.use({ role: "gestao" });

let contaUid = "";
let contaPessoaId = "";
let contaIdToken = "";

test.afterAll(async () => {
  if (contaUid) {
    await fetch(`${USERS_URL}/${contaUid}`, {
      method: "DELETE",
      headers: { Authorization: "Bearer owner" },
    });
  }
  if (contaPessoaId) {
    await fetch(`${PESSOAS_URL}/${contaPessoaId}`, {
      method: "DELETE",
      headers: { Authorization: "Bearer owner" },
    });
  }
  if (contaIdToken) {
    await fetch(
      `${EMULATOR_AUTH}/identitytoolkit.googleapis.com/v1/accounts:delete?key=${EMULATOR_API_KEY}`,
      {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ idToken: contaIdToken }),
      },
    );
  }
});

test("conta nova aparece sozinha no painel, com realce, sem recarregar", async ({
  authedPage: page,
}) => {
  await page.goto("/admin");
  await expect(page.locator(".desktop-only table")).toBeVisible();

  // A faixa de indisponível não deve estar visível de saída — o stream
  // conectou e entregou a lista inicial.
  await expect(
    page.getByText("Atualização automática indisponível"),
  ).toHaveCount(0);

  const unico = Date.now();
  const email = `realtime-e2e-${unico}@example.test`;
  const displayName = `Realtime E2E ${unico}`;

  // (1) Fora do browser: caminho real do primeiro login. Conta google.com
  // (signInWithIdp), não e-mail/senha: o /auth/sync lê nome e e-mail dos
  // claims do token, então eles têm de estar no token como no login real.
  const claims = JSON.stringify({
    sub: `realtime-e2e-${unico}`,
    email,
    email_verified: true,
    name: displayName,
  });
  const signInRes = await fetch(
    `${EMULATOR_AUTH}/identitytoolkit.googleapis.com/v1/accounts:signInWithIdp?key=${EMULATOR_API_KEY}`,
    {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        postBody: `id_token=${claims}&providerId=google.com`,
        requestUri: "http://localhost",
        returnIdpCredential: true,
        returnSecureToken: true,
      }),
    },
  );
  const signInData = await signInRes.json();
  contaUid = signInData.localId;
  contaIdToken = signInData.idToken;
  expect(
    contaUid,
    "accounts:signInWithIdp deveria devolver localId",
  ).toBeTruthy();

  const syncRes = await fetch(`${API_BASE_URL}/api/v1/auth/sync`, {
    method: "POST",
    headers: { Authorization: `Bearer ${contaIdToken}` },
  });
  expect(syncRes.status, "POST /auth/sync deveria devolver 200").toBe(200);
  const syncData = await syncRes.json();
  contaPessoaId = syncData.pessoaId;

  // (2) Sem reload: a conta aparece via o listener do backend (users) + o
  // recálculo do hub, empurrados pelo stream SSE já aberto.
  // `.nome-text`: o card mostra o nome da pessoa E o displayName do login —
  // numa conta nova os dois são iguais (strict mode violation sem o escopo).
  const linhaNaTabela = page
    .locator(".desktop-only .nome-text")
    .getByText(displayName, { exact: true });
  await expect(linhaNaTabela).toBeVisible({ timeout: 10_000 });

  // (3) A linha nasce realçada (D11) — alvo transitório (4s de exibição +
  // esmaecimento), então a asserção usa uma janela curta logo depois de
  // aparecer (mesma disciplina de margem do snackbar, testing.md §7). Se
  // piscar no CI, remover só esta asserção — a de cima já prova o requisito
  // real (a conta aparece sem reload).
  const linhaTr = page
    .locator(".desktop-only tbody tr")
    .filter({ hasText: displayName });
  await expect(linhaTr).toHaveClass(/realcado/, { timeout: 2_000 });

  await expect(
    page.getByText("Atualização automática indisponível"),
  ).toHaveCount(0);
});
