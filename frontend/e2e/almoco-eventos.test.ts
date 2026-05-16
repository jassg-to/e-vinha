import { test, expect } from "./fixtures/index.ts";
import { EMULATOR_FIRESTORE, PROJECT_ID } from "./users.ts";

/**
 * Smoke E2E do fluxo de eventos do Almoço Fraterno (feature almoco-evento).
 *
 * Exercita o caminho feliz ponta-a-ponta no browser: admin autenticado abre a
 * lista vazia, cria o primeiro evento (todos os campos obrigatórios) e confirma
 * que ele aparece na lista.
 *
 * Pré-requisito: `just all` rodando (emulators + api + dev).
 *
 * Idempotência: a regra de proximidade ±14 dias (BR) faz re-execuções colidirem
 * em 409 se a coleção acumular eventos. Por isso limpamos `eventos` no emulator
 * antes e depois — o `Bearer owner` bypassa as security rules (igual ao Admin
 * SDK), mesmo padrão do global-setup.ts.
 */

const EVENTOS_URL = `${EMULATOR_FIRESTORE}/v1/projects/${PROJECT_ID}/databases/(default)/documents/eventos`;

async function clearEventos(): Promise<void> {
  const list = await fetch(EVENTOS_URL, {
    headers: { Authorization: "Bearer owner" },
  });
  if (!list.ok) return; // coleção ainda não existe → nada a limpar
  const { documents } = (await list.json()) as {
    documents?: Array<{ name: string }>;
  };
  for (const doc of documents ?? []) {
    // doc.name é o caminho completo do recurso: projects/.../documents/eventos/{id}
    await fetch(`${EMULATOR_FIRESTORE}/v1/${doc.name}`, {
      method: "DELETE",
      headers: { Authorization: "Bearer owner" },
    });
  }
}

test.describe("almoço — fluxo de eventos", () => {
  test.use({ role: "gestao" }); // gestao tem almoco:admin → cria eventos

  test.beforeAll(clearEventos);
  test.afterAll(clearEventos);

  test("admin cria primeiro evento e vê na lista", async ({
    authedPage: page,
  }) => {
    // Data ~200 dias à frente: sempre futura (passa validação hoje-ou-futura,
    // TZ Toronto) e independente da data de execução.
    const d = new Date();
    d.setDate(d.getDate() + 200);
    const iso = d.toISOString().slice(0, 10); // YYYY-MM-DD
    const [y, m, day] = iso.split("-");
    const dataBR = `${day}/${m}/${y}`; // dd/MM/yyyy — como a lista renderiza

    // Lista começa vazia (coleção limpa no beforeAll).
    await page.goto("/almoco/eventos");
    await expect(page).toHaveURL(/\/almoco\/eventos\/?$/);
    await expect(
      page.getByText("Nenhum evento ainda. Crie o primeiro."),
    ).toBeVisible();

    // Vai ao formulário de criação.
    await page.getByRole("button", { name: "Novo evento" }).click();
    await expect(page).toHaveURL(/\/almoco\/eventos\/novo\/?$/);

    // Primeiro evento → todos os campos obrigatórios. Localizamos por tipo de
    // input (robusto à fiação de label do m3-svelte): data, 4 preços (decimal),
    // 2 capacidades (numeric). Ordem decimal: adulto(0) · infantil(1) · pote(2) · takeout-completo(3).
    // Infantil (10.00) ≠ metade do adulto (12.50) — prova que não é mais derivado.
    await page.locator('input[type="date"]').fill(iso);
    const precos = page.locator('input[inputmode="decimal"]');
    await precos.nth(0).fill("25.00"); // adulto
    await precos.nth(1).fill("10.00"); // infantil (≠ 12.50 = metade do adulto)
    await precos.nth(2).fill("15.00"); // só o pote
    await precos.nth(3).fill("30.00"); // takeout completo
    const capacidades = page.locator('input[inputmode="numeric"]');
    await capacidades.nth(0).fill("100"); // carne
    await capacidades.nth(1).fill("20"); // vegana

    await page.getByRole("button", { name: "Criar evento" }).click();

    // Sucesso → redireciona de volta à lista e o evento aparece.
    await expect(page).toHaveURL(/\/almoco\/eventos\/?$/);
    await expect(page.getByText(dataBR)).toBeVisible();
  });

  test("admin exclui evento pela lista", async ({ authedPage: page }) => {
    // Slate limpa: este teste cria seu único evento e o exclui, então pode
    // asserir o estado vazio ao final. Limpa o que o teste anterior deixou.
    await clearEventos();

    const d = new Date();
    d.setDate(d.getDate() + 200);
    const iso = d.toISOString().slice(0, 10);
    const [y, m, day] = iso.split("-");
    const dataBR = `${day}/${m}/${y}`;

    // Cria o evento que será excluído (mesmos campos obrigatórios do teste acima).
    await page.goto("/almoco/eventos/novo");
    await page.locator('input[type="date"]').fill(iso);
    const precos = page.locator('input[inputmode="decimal"]');
    await precos.nth(0).fill("25.00");
    await precos.nth(1).fill("10.00");
    await precos.nth(2).fill("15.00");
    await precos.nth(3).fill("30.00");
    const capacidades = page.locator('input[inputmode="numeric"]');
    await capacidades.nth(0).fill("100");
    await capacidades.nth(1).fill("20");
    await page.getByRole("button", { name: "Criar evento" }).click();

    // De volta à lista, com o evento visível.
    await expect(page).toHaveURL(/\/almoco\/eventos\/?$/);
    await expect(page.getByText(dataBR)).toBeVisible();

    // Excluir pela lista: a confirmação abre SEM navegar para a tela de edição.
    await page.getByRole("button", { name: "Excluir", exact: true }).click();
    await expect(page).toHaveURL(/\/almoco\/eventos\/?$/);
    await expect(page.getByText("Nenhuma reserva será afetada.")).toBeVisible();

    // Confirmar → evento some e o estado vazio reaparece (era o único).
    await page.getByRole("button", { name: "Confirmar exclusão" }).click();
    await expect(
      page.getByText("Nenhum evento ainda. Crie o primeiro."),
    ).toBeVisible();
    await expect(page.getByText(dataBR)).toBeHidden();
  });
});
