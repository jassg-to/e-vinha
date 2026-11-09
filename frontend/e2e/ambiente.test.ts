import { test, expect } from "./fixtures/index.ts";

/**
 * Smoke do marcador de ambiente + painel de identidade do login + Material
 * Symbols self-hosted (feature tela-login-e-marcador-ambiente, AD-074/AD-075).
 *
 * Não há mutação: a verificação é asserção de DOM sob DOIS valores de build.
 * `E2E_AMBIENTE_ESPERADO` (local | prod) diz com qual VITE_AMBIENTE o Vite foi
 * subido: o passe normal usa `local`; o segundo passe de scripts/e2e-ci.mjs
 * reinicia o Vite com `prod` e roda só este arquivo.
 *
 * Pré-requisito: `just all` rodando, com VITE_AMBIENTE=local em
 * frontend/.env.development.local (LOCAL_DEV.md §2).
 */

const ESPERADO = process.env.E2E_AMBIENTE_ESPERADO ?? "local";
if (ESPERADO !== "local" && ESPERADO !== "prod") {
  throw new Error(
    `E2E_AMBIENTE_ESPERADO inválido: "${ESPERADO}" (use local ou prod)`,
  );
}
const PROD = ESPERADO === "prod";
const ROTULO = "Ambiente local";
const MOBILE = { width: 390, height: 844 };
const DESKTOP = { width: 1280, height: 800 };

async function tituloVisto(page: import("@playwright/test").Page) {
  return page.title();
}

test.describe("/login", () => {
  test("1: marcador e título conforme o ambiente", async ({ page }) => {
    await page.goto("/login");
    const marcador = page.locator(".marcador-ambiente");
    if (PROD) {
      await expect(marcador).toHaveCount(0);
      expect(
        await tituloVisto(page),
        "título em prod não leva prefixo",
      ).not.toMatch(/^\[/);
    } else {
      await expect(marcador).toBeVisible();
      await expect(marcador).toHaveAttribute("data-ambiente", "local");
      await expect(
        marcador,
        `rótulo visto: "${await marcador.textContent()}"; título: "${await tituloVisto(page)}". Falta VITE_AMBIENTE=local em .env.development.local?`,
      ).toHaveText(ROTULO);
      await expect(page).toHaveTitle("[Local] e-vinha");
    }
  });

  for (const [nome, vp] of [
    ["mobile", MOBILE],
    ["desktop", DESKTOP],
  ] as const) {
    test(`2: identidade do painel escuro (${nome})`, async ({ page }) => {
      await page.setViewportSize(vp);
      await page.goto("/login");
      const titulo = page.getByRole("heading", {
        name: "Você chegou no lugar certo.",
      });
      await expect(titulo).toBeVisible();
      const apoio = page.getByText(
        "Os dados de trabalho das atividades da casa ficam aqui.",
      );
      await expect(apoio).toBeVisible();
      // Ordem no DOM: título antes da linha de apoio.
      const ordem = await page.evaluate(() => {
        const h = document.querySelector(".dark-title");
        const p = document.querySelector(".dark-sub");
        return !!h && !!p && !!(h.compareDocumentPosition(p) & 4);
      });
      expect(ordem, "h1 deve vir antes de .dark-sub").toBe(true);
      await expect(page.getByText("Sistema de gestão")).toHaveCount(0);
      await expect(page.getByText("Reservas.")).toHaveCount(0);
      await expect(page.locator(".orb")).toHaveCount(0);
      const deco = page.locator(".panel-dark [data-decorativo]");
      await expect(deco).toHaveCount(1);
      await expect(deco).toHaveAttribute("alt", "");
      await expect(deco).toHaveAttribute("aria-hidden", "true");
      // A marca-d'água não passa sob o rodapé (R1-W4).
      const img = await page.locator(".videira").boundingBox();
      const rodape = await page.locator(".dark-footer").boundingBox();
      expect(img, "videira sem bounding box").not.toBeNull();
      expect(rodape, "rodapé sem bounding box").not.toBeNull();
      expect(
        img!.y + img!.height,
        `borda inferior da videira (${img!.y + img!.height}) deve ficar acima do topo do rodapé (${rodape!.y})`,
      ).toBeLessThanOrEqual(rodape!.y);
    });
  }

  test("2b: nenhuma requisição para terceiros ao carregar", async ({
    page,
  }) => {
    const urls: string[] = [];
    page.on("request", (r) => urls.push(r.url()));
    await page.goto("/login");
    await page.waitForLoadState("networkidle");
    const ofensoras = urls.filter((u) => {
      if (u.startsWith("data:") || u.startsWith("blob:")) return false;
      const host = new URL(u).hostname;
      return (
        !["localhost", "127.0.0.1"].includes(host) ||
        /fonts\.googleapis\.com|fonts\.gstatic\.com|ceallankardec/.test(u)
      );
    });
    expect(
      ofensoras,
      `requests fora da origem: ${ofensoras.join(", ")}`,
    ).toEqual([]);
    expect(
      urls.some((u) => u.endsWith("/videira-kardec.png")),
      "a videira deve ser pedida à própria origem",
    ).toBe(true);
  });
});

test.describe("telas internas", () => {
  test.describe("almoco", () => {
    test.use({ role: "almoco" });

    test("3: /almoco não é coberto pela faixa", async ({
      authedPage: page,
    }) => {
      await page.setViewportSize(DESKTOP);
      await page.goto("/almoco");
      const bar = page.locator(".app-bar");
      await expect(bar).toBeVisible();
      const barBox = await bar.boundingBox();
      if (PROD) {
        await expect(page.locator(".marcador-ambiente")).toHaveCount(0);
        expect(barBox!.y).toBe(0);
      } else {
        const marcador = page.locator(".marcador-ambiente");
        await expect(marcador).toBeVisible();
        const m = await marcador.boundingBox();
        expect(
          barBox!.y,
          `AppBar y=${barBox!.y} deve começar abaixo da faixa (${m!.y + m!.height})`,
        ).toBeGreaterThanOrEqual(m!.y + m!.height);
      }
    });

    test("5: folha de takeout — título e impressão", async ({
      authedPage: page,
    }) => {
      await page.goto("/almoco/folha-takeout");
      if (PROD) {
        await expect(page.locator(".marcador-ambiente")).toHaveCount(0);
        await expect(page).toHaveTitle("Folha de takeout");
        await page.emulateMedia({ media: "print" });
        await expect(page.locator(".marcador-ambiente")).toHaveCount(0);
      } else {
        await expect(page.locator(".marcador-ambiente")).toBeVisible();
        await expect(page).toHaveTitle("[Local] Folha de takeout");
        await page.emulateMedia({ media: "print" });
        const marcador = page.locator(".marcador-ambiente");
        await expect(marcador).toBeVisible();
        await expect(marcador).toHaveCSS("color", "rgb(0, 0, 0)");
      }
    });

    test("7: ícones Material Symbols renderizam (self-hosted)", async ({
      authedPage: page,
    }) => {
      await page.setViewportSize(DESKTOP);
      await page.goto("/almoco");
      await page.evaluate(() => document.fonts.ready);
      const icone = page
        .locator(".app-bar .material-symbols-outlined")
        .locator("visible=true")
        .first();
      await expect(icone).toBeVisible();
      const box = await icone.boundingBox();
      const texto = await icone.textContent();
      expect(
        box!.width,
        `ícone "${texto}" com largura ${box!.width}: a ligature não resolveu`,
      ).toBeLessThanOrEqual(32);
      const carregada = await page.evaluate(() =>
        Array.from(document.fonts).some(
          (f) =>
            f.family.replace(/["']/g, "") === "Material Symbols Outlined" &&
            f.status === "loaded",
        ),
      );
      expect(
        carregada,
        "FontFace Material Symbols Outlined não carregada",
      ).toBe(true);
    });
  });

  test.describe("sem-role", () => {
    test.use({ role: "sem-role" });

    test("4: /espera mostra (ou não) o marcador", async ({
      authedPage: page,
    }) => {
      await page.goto("/espera");
      await expect(page.locator(".marcador-ambiente")).toHaveCount(
        PROD ? 0 : 1,
      );
    });

    for (const [nome, vp] of [
      ["mobile", MOBILE],
      ["desktop", DESKTOP],
    ] as const) {
      test(`6: /espera sem rolagem nova (${nome})`, async ({
        authedPage: page,
      }) => {
        await page.setViewportSize(vp);
        await page.goto("/espera");
        // Espera o estado FINAL da sessão, não o primeiro render de
        // `main .page`: na carga fria o (app)/+layout pode mostrar /espera
        // com userDoc ainda nulo ("sem-pessoa"), cair no splash "Carregando
        // perfil…" (sem <main>) quando o userDoc chega com pessoaId, e só
        // então voltar a /espera em "pronto". Medir na janela do splash deu
        // `getComputedStyle(null)` no passe prod do CI (run 38204933358).
        // `.user-meta` ("Cadastrado em …") só existe com userDoc carregado.
        await expect(page.locator("main .page .user-meta")).toBeVisible();
        // Material Symbols é `font-display: swap`: antes da fonte chegar o ícone
        // é o nome em texto, e `hourglass_empty` no tamanho do ícone dá 424px num
        // viewport de 390 (run 42553295393, passe prod).
        await page.evaluate(() => document.fonts.ready);
        const m = await page.evaluate(() => {
          const main = document.querySelector("main")!;
          const cs = getComputedStyle(main);
          return {
            sw: document.documentElement.scrollWidth,
            cw: document.documentElement.clientWidth,
            sh: document.documentElement.scrollHeight,
            ih: window.innerHeight,
            pad: parseFloat(cs.paddingTop) + parseFloat(cs.paddingBottom),
          };
        });
        expect(m.sw).toBeLessThanOrEqual(m.cw);
        // Transbordo preexistente do padding do main tolerado (R1-B2).
        expect(m.sh).toBeLessThanOrEqual(m.ih + m.pad);
      });
    }
  });
});

test.describe("/login sem rolagem nova", () => {
  for (const [nome, vp] of [
    ["mobile", MOBILE],
    ["desktop", DESKTOP],
  ] as const) {
    test(`6: /login (${nome})`, async ({ page }) => {
      await page.setViewportSize(vp);
      await page.goto("/login");
      await page.waitForLoadState("networkidle");
      const m = await page.evaluate(() => ({
        sw: document.documentElement.scrollWidth,
        cw: document.documentElement.clientWidth,
        sh: document.documentElement.scrollHeight,
        ih: window.innerHeight,
      }));
      expect(m.sw).toBeLessThanOrEqual(m.cw);
      expect(m.sh).toBeLessThanOrEqual(m.ih);
    });
  }
});
