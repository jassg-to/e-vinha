import { test, expect } from "./fixtures/index.ts";

/**
 * Smoke E2E do filtro de auditoria por pessoa (catalogo-pessoas-autorizacao,
 * P5 / Step 43 — fecha AU1/AUD2).
 *
 * O que este teste existe para pegar: a tela pode renderizar, o `svelte-check`
 * passar e a unit do componente passar, e mesmo assim o filtro nunca chegar ao
 * backend — foi exatamente o gap que o EvalReport encontrou (a página lia a
 * coleção inteira com `getAudit({})` e filtrava por substring no cliente).
 * Por isso a asserção central é sobre a REQUISIÇÃO que sai: o `actorPessoaId`
 * precisa viajar na query string de `GET /api/v1/audit`.
 *
 * Roda como "gestao" (admin) — `GET /audit` exige `gestao == "admin"`, e o
 * PessoaPicker exige o gate alargado de `requireCatalogo` (D12), que passou a
 * aceitar `gestao` presente justamente para este caminho.
 *
 * Só leitura: não cria nem muta nada, então é idempotente por construção.
 * Pré-requisito: `just all` rodando.
 */

test.use({ role: "gestao" });

test.describe("auditoria — filtro por pessoa", () => {
  test("escolher o autor no catálogo envia actorPessoaId ao backend", async ({
    authedPage: page,
  }) => {
    // Captura as chamadas ao endpoint de audit para inspecionar a query string.
    const auditRequests: string[] = [];
    page.on("request", (req) => {
      const url = req.url();
      if (url.includes("/api/v1/audit")) auditRequests.push(url);
    });

    await page.goto("/admin/auditoria");
    await expect(
      page.getByRole("heading", { name: /log de auditoria/i }),
    ).toBeVisible();

    // A carga inicial traz tudo (sem filtro de ator).
    await expect.poll(() => auditRequests.length).toBeGreaterThan(0);
    expect(auditRequests[0]).not.toContain("actorPessoaId");

    // O campo do autor é o PessoaPicker — busca no catálogo, não texto livre.
    const autor = page.getByLabel(/autor/i);
    await expect(autor).toBeVisible();

    // Busca no catálogo pelo prefixo do nome das Pessoas fixture ("Teste …",
    // semeadas por global-setup.ts) e escolhe a primeira sugestão — o que
    // prova que a seleção vem do catálogo, não do texto digitado.
    await autor.fill("Teste");
    const sugestao = page.getByRole("option").first();
    await expect(sugestao).toBeVisible({ timeout: 10_000 });
    await sugestao.click();

    const antes = auditRequests.length;
    await page.getByRole("button", { name: "Filtrar" }).click();

    // A asserção que importa: a nova requisição carrega actorPessoaId.
    await expect.poll(() => auditRequests.length).toBeGreaterThan(antes);
    expect(auditRequests[auditRequests.length - 1]).toContain("actorPessoaId=");
  });

  test("não existe campo de identificador técnico na tela", async ({
    authedPage: page,
  }) => {
    await page.goto("/admin/auditoria");
    await expect(
      page.getByRole("heading", { name: /log de auditoria/i }),
    ).toBeVisible();
    // AU1/AUD2: o operador nunca precisa conhecer nem digitar um uid/id.
    await expect(page.getByLabel(/uid/i)).toHaveCount(0);
  });
});
