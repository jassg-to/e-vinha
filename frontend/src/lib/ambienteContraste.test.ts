import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";

// Teto de opacidade da marca-d'água (videira) no painel escuro do login.
// Citado no comentário do CSS de login/+page.svelte. Com 0.12 o tema escuro
// dá 4.10:1 e reprova; com 0.06 dá 4.63:1 (R1-B1).
const OPACIDADE_MAX_VIDEIRA = 0.06;

const tokens = readFileSync("src/lib/styles/tokens.css", "utf8");

function bloco(seletor: string): string {
  const ini = tokens.indexOf(seletor);
  if (ini < 0) throw new Error(`bloco não achado: ${seletor}`);
  const abre = tokens.indexOf("{", ini);
  const fecha = tokens.indexOf("\n}", abre);
  return tokens.slice(abre, fecha);
}

function parse(css: string): Record<string, string> {
  const out: Record<string, string> = {};
  for (const m of css.matchAll(
    /--m3c-([a-z0-9-]+):\s*(#[0-9a-fA-F]{6})\s*;/g,
  )) {
    out[m[1]] = m[2];
  }
  return out;
}

const temas: Record<string, Record<string, string>> = {
  claro: parse(bloco(':root[data-theme="light"]')),
  escuro: parse(bloco(':root[data-theme="dark"]')),
};

type RGB = [number, number, number];
const hex = (h: string): RGB => [
  parseInt(h.slice(1, 3), 16),
  parseInt(h.slice(3, 5), 16),
  parseInt(h.slice(5, 7), 16),
];

function luminancia([r, g, b]: RGB): number {
  const lin = (c: number) => {
    const s = c / 255;
    return s <= 0.03928 ? s / 12.92 : ((s + 0.055) / 1.055) ** 2.4;
  };
  return 0.2126 * lin(r) + 0.7152 * lin(g) + 0.0722 * lin(b);
}

function contraste(a: RGB, b: RGB): number {
  const [l1, l2] = [luminancia(a), luminancia(b)].sort((x, y) => y - x);
  return (l1 + 0.05) / (l2 + 0.05);
}

describe("contraste do marcador de ambiente", () => {
  const pares = [
    ["tertiary", "on-tertiary"],
    ["inverse-surface", "inverse-on-surface"],
    ["error", "on-error"],
  ];
  for (const [tema, t] of Object.entries(temas)) {
    for (const [bg, fg] of pares) {
      it(`${bg}/${fg} no tema ${tema} >= 4.5`, () => {
        expect(t[bg], bg).toBeDefined();
        expect(t[fg], fg).toBeDefined();
        expect(contraste(hex(t[bg]), hex(t[fg]))).toBeGreaterThanOrEqual(4.5);
      });
    }
  }
});

describe("pior caso da marca-d'água no painel escuro do login", () => {
  for (const [tema, t] of Object.entries(temas)) {
    it(`texto branco sólido >= 4.5 no tema ${tema}`, () => {
      // .panel-dark: color-mix(primary 55%, black)
      const bg = hex(t["primary"]).map((c) => c * 0.55);
      // screen com branco a opacidade máxima: c' = c + (255 - c) * a
      const bgMarca = bg.map(
        (c) => c + (255 - c) * OPACIDADE_MAX_VIDEIRA,
      ) as RGB;
      expect(contraste([255, 255, 255], bgMarca)).toBeGreaterThanOrEqual(4.5);
    });
  }

  it(".dark-sub declara color: white sólido (sem alfa)", () => {
    const src = readFileSync("src/routes/login/+page.svelte", "utf8");
    const m = src.match(/\.dark-sub\s*\{([^}]*)\}/);
    expect(m, ".dark-sub não encontrado").not.toBeNull();
    const corpo = m![1];
    expect(corpo).toMatch(/color:\s*white\s*;/);
    expect(corpo).not.toMatch(/color-mix|rgba|opacity/);
  });
});
