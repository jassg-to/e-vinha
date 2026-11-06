import { readdirSync, readFileSync, statSync } from "node:fs";
import { join } from "node:path";
import { describe, expect, it } from "vitest";

// Sentinelas de fonte (AD-074/AD-075): travam o "toda tela", o "toda aba" e a
// ausência de Google Fonts sem depender de alguém lembrar de estender o e2e.

const ler = (p: string) => readFileSync(p, "utf8");

function arquivosSvelte(dir: string): string[] {
  return readdirSync(dir).flatMap((nome) => {
    const p = join(dir, nome);
    if (statSync(p).isDirectory()) return arquivosSvelte(p);
    return p.endsWith(".svelte") ? [p] : [];
  });
}

const norm = (s: string) => s.replace(/\s+/g, " ").trim();

describe("sentinelas do marcador de ambiente", () => {
  it("(a) layout raiz monta <MarcadorAmbiente", () => {
    expect(ler("src/routes/+layout.svelte")).toContain("<MarcadorAmbiente");
  });

  it("(b) todo <title> em src/routes passa por tituloAba", () => {
    const ruins: string[] = [];
    for (const arq of arquivosSvelte("src/routes")) {
      for (const m of ler(arq).matchAll(/<title>(?!\{tituloAba\()/g)) {
        ruins.push(`${arq}@${m.index}`);
      }
    }
    expect(ruins, "use <title>{tituloAba(...)}</title>").toEqual([]);
  });

  it("(c) app.html não referencia Google Fonts", () => {
    const html = ler("src/app.html");
    expect(html).not.toContain("fonts.googleapis.com");
    expect(html).not.toContain("fonts.gstatic.com");
  });

  it("(d) altura do componente == --ambiente-faixa-altura do global.css", () => {
    const comp = ler("src/lib/components/MarcadorAmbiente.svelte");
    // primeira ocorrência de height fora do @media print
    const semPrint = comp.split("@media print")[0];
    const h = semPrint.match(/(?<![-\w])height:\s*([^;]+);/);
    expect(h, "height não achado no componente").not.toBeNull();
    const css = ler("src/lib/styles/global.css");
    const v = css.match(
      /:root:has\(\.marcador-ambiente\)\s*\{[^}]*--ambiente-faixa-altura:\s*([^;]+);/,
    );
    expect(v, "regra :has não achada em global.css").not.toBeNull();
    expect(norm(h![1])).toBe(norm(v![1]));
  });
});
