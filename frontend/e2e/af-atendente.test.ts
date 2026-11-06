import { test, expect } from "./fixtures/index.ts";
import { EMULATOR_FIRESTORE, PROJECT_ID } from "./users.ts";
import { clearNonFixturePessoas } from "./global-setup.ts";

/**
 * Smoke E2E do #8b (af-agendamentos-atendente): emergencial com voluntário
 * efetivo trava o registro na hora; a atendente semeada (dona da trava) edita
 * sem obstáculo; voluntário previsto não trava.
 *
 * Happy-path (Architect.md §Smoke):
 *  1. Voluntária (`atendimento@e2e.test`, roles.atendimento=="voluntario") na
 *     Recepção: atalho "Emergencial" → PessoaPicker (1º input do form — R1-B1)
 *     + voluntário efetivo = atendente semeada → aviso inline → confirma →
 *     item na lista com chip Emergencial + nome do voluntário. Na gerência, o
 *     mesmo item aparece travado para ela (sem Editar).
 *  2. Atendente (`atendente@e2e.test`, roles.atendimento=="atendente", dona da
 *     trava): o mesmo registro tem Editar na gerência; edita a observação com
 *     sucesso.
 *  3. Voluntária de novo: cria regular com plannedVolunteerPessoaId → nome no
 *     item, sem trava (voluntário previsto não trava — BR-AF-AGD-011).
 *
 * Estrutura (R2-Wd): `authedPage` é single-role por teste (`test.use({role})`)
 * — três describes sequenciais por role compartilhando o estado do emulador
 * (workers: 1, fullyParallel: false — mesmo padrão do resto do repo, sem
 * `.serial` explícito), não um teste linear com re-login.
 *
 * Cleanup (R1-W3, corrigido): `agendamentos` pode ser zerada; `pessoas` não —
 * usa o helper preservador dos fixture users (`clearNonFixturePessoas`,
 * mesmo padrão de `reservas.test.ts`/`membros`/`pessoas-merge`/
 * `catalogo-pessoas`). Desde AD-041 os papéis moram em `pessoas/{id}`: apagar
 * a coleção inteira derruba a sessão de todos os fixture users, porque o
 * listener encadeado `userDoc → pessoaDoc` deixa de resolver.
 *
 * Pré-requisito: `just all` rodando (emulators + api + dev). Rodar com `just e2e`.
 */

const AGENDAMENTOS_URL = `${EMULATOR_FIRESTORE}/v1/projects/${PROJECT_ID}/databases/(default)/documents/agendamentos`;
const PESSOAS_URL = `${EMULATOR_FIRESTORE}/v1/projects/${PROJECT_ID}/databases/(default)/documents/pessoas`;

async function clearAgendamentos(): Promise<void> {
  const list = await fetch(AGENDAMENTOS_URL, {
    headers: { Authorization: "Bearer owner" },
  });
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

test.describe("#8b — emergencial trava, atendente edita, voluntário previsto não trava", () => {
  test.beforeAll(clearAgendamentos);
  test.afterAll(async () => {
    await clearAgendamentos();
    await clearNonFixturePessoas(PESSOAS_URL);
  });

  test.describe("1. voluntária registra emergencial na Recepção", () => {
    test.use({ role: "atendimento" });

    test("cria emergencial apontando a atendente — aviso inline, trava imediata, travado na gerência", async ({
      authedPage: page,
    }) => {
      await page.goto("/atendimento/recepcao");
      await page
        .getByRole("button", { name: "Emergencial", exact: true })
        .click();

      // 1º input de texto é o campo "Nome" do PessoaPicker (mesmo padrão do
      // smoke reconciliado da #8a) — pessoaId é obrigatório desde a P7.
      await page
        .locator('input[type="text"]')
        .first()
        .fill("Emergencial Teste AF");
      await page.getByRole("button", { name: /^Criar/ }).click();
      await expect(page.getByText("Vinculado ao catálogo")).toBeVisible();

      // Voluntário efetivo = atendente semeada (Teste Atendente).
      await page.locator("select").selectOption({ label: "Teste Atendente" });

      // Primeiro submit dispara o aviso inline (BR-AF-AGD-012/013); segundo confirma.
      await page
        .getByRole("button", { name: "Registrar", exact: true })
        .click();
      await expect(
        page.getByText(/ficará travado assim que for salvo/),
      ).toBeVisible();
      await page
        .getByRole("button", { name: "Confirmar e salvar", exact: true })
        .click();

      const card = page.locator(".agendamento-card", {
        hasText: "Emergencial Teste AF",
      });
      await expect(card).toBeVisible();
      await expect(card.locator(".emergencial")).toBeVisible();
      await expect(
        card.getByText(/Realizado por Teste Atendente/),
      ).toBeVisible();

      // Trava real (não só ausência de Editar por variant recepcao): confere
      // na gerência, onde Editar normalmente aparece para item não-travado.
      await page.goto("/atendimento/agendamentos");
      const cardGerencia = page.locator(".agendamento-card", {
        hasText: "Emergencial Teste AF",
      });
      await expect(cardGerencia).toBeVisible();
      await expect(
        cardGerencia.getByRole("button", { name: "Editar", exact: true }),
      ).toHaveCount(0);
      await expect(
        cardGerencia.getByRole("button", { name: "Cancelar", exact: true }),
      ).toHaveCount(0);
      await expect(cardGerencia.locator(".travado")).toContainText(
        "Teste Atendente",
      );
      // af-passes-prescricoes (Passo 38): "Prescrever passes" é invisível
      // para quem NÃO é o actualVolunteer, mesmo com status=realizado — o
      // mesmo eixo que já esconde Editar/Cancelar aqui.
      await expect(
        cardGerencia.getByRole("button", { name: "Prescrever passes" }),
      ).toHaveCount(0);
    });
  });

  test.describe("2. atendente (dona da trava) edita o registro", () => {
    test.use({ role: "atendente" });

    test("vê Editar na gerência e edita a observação com sucesso", async ({
      authedPage: page,
    }) => {
      await page.goto("/atendimento/agendamentos");
      const card = page.locator(".agendamento-card", {
        hasText: "Emergencial Teste AF",
      });
      await expect(card).toBeVisible();
      // Dona da trava: sem aviso de travado, com Editar.
      await expect(card.locator(".travado")).toHaveCount(0);
      // af-passes-prescricoes (Passo 38, Passo 29): "Prescrever passes"
      // aparece para o card na gerência quando status===realizado E o ator
      // é o actualVolunteer — a atendente é as duas coisas aqui (emergencial
      // nasce realizado).
      await expect(
        card.getByRole("button", { name: "Prescrever passes" }),
      ).toBeVisible();
      await card.getByRole("button", { name: "Editar", exact: true }).click();

      const editForm = page.locator('form:has-text("Editar agendamento")');
      await expect(editForm).toBeVisible();
      // Localizar por getByRole (label "Observação"), não mais por posição
      // (P10): o form de edição ganhou o bloco de identidade da Pessoa antes
      // da Data, com os próprios TextField "Nome da pessoa"/"Telefone" — o
      // 1º input[type="text"] deixou de ser univocamente a Observação.
      await editForm
        .getByRole("textbox", { name: "Observação" })
        .fill("Editado pela atendente dona da trava.");
      await editForm
        .getByRole("button", { name: "Salvar", exact: true })
        .click();

      // Asserção sobre o estado persistido, não sobre o snackbar transitório
      // (auto-close de 5s — testing.md §7 avisa do risco de corrida em CI).
      await expect(
        card.getByText("Editado pela atendente dona da trava."),
      ).toBeVisible();
    });
  });

  test.describe("3. voluntária cria regular com voluntário previsto (sem trava)", () => {
    test.use({ role: "atendimento" });

    test("plannedVolunteerPessoaId aparece no item e não trava a criadora", async ({
      authedPage: page,
    }) => {
      await page.goto("/atendimento/agendamentos");
      await page
        .getByRole("button", { name: "Novo agendamento", exact: true })
        .click();

      await page
        .locator('input[type="text"]')
        .first()
        .fill("Regular Planejado AF");
      await page
        .getByRole("button", { name: 'Criar "Regular Planejado AF"' })
        .click();
      await expect(page.getByText("Vinculado ao catálogo")).toBeVisible();

      // Próxima quarta-feira (hoje, se hoje já for quarta) — BR-AF-AGD-001.
      const d = new Date();
      d.setDate(d.getDate() + ((3 - d.getDay() + 7) % 7));
      const wedISO = `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
      await page.getByRole("button", { name: /^Data/ }).click();
      await expect(page.getByRole("dialog")).toBeVisible();
      await page.locator(`button[data-iso="${wedISO}"]`).click();
      await expect(page.getByRole("dialog")).toBeHidden();
      await page.locator("select").first().selectOption("18:10");

      // Select "Voluntário previsto" — segundo <select> do form (o primeiro é
      // o horário, acima).
      await page
        .locator("select")
        .nth(1)
        .selectOption({ label: "Teste Atendente" });

      await page
        .getByRole("button", { name: "Criar agendamento", exact: true })
        .click();

      const card = page.locator(".agendamento-card", {
        hasText: "Regular Planejado AF",
      });
      await expect(card).toBeVisible();
      await expect(
        card.getByText(/Voluntário previsto: Teste Atendente/),
      ).toBeVisible();
      // Voluntário previsto (não efetivo) não trava — a própria criadora
      // continua com Editar (BR-AF-AGD-011).
      await expect(
        card.getByRole("button", { name: "Editar", exact: true }),
      ).toBeVisible();
      await expect(card.locator(".travado")).toHaveCount(0);
    });
  });
});
