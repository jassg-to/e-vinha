/**
 * Marcador de ambiente (AD-074). Único ponto do código que lê
 * `import.meta.env.VITE_AMBIENTE`. Comparação exata após `trim()`, sem
 * normalizar caixa: só `prod` suprime o marcador; qualquer outra coisa
 * (ausente, vazia, "PROD", "production") resolve para `desconhecido`.
 */

export type AmbienteId = "prod" | "test" | "local" | "desconhecido";

export interface Ambiente {
  id: AmbienteId;
  /** Rótulo exibido na faixa; `null` só em prod. */
  rotulo: string | null;
  /** Prefixo do `<title>`; `null` só em prod. */
  prefixoTitulo: string | null;
}

const AMBIENTES: Record<AmbienteId, Ambiente> = {
  prod: { id: "prod", rotulo: null, prefixoTitulo: null },
  test: {
    id: "test",
    rotulo: "Ambiente de teste",
    prefixoTitulo: "[Teste] ",
  },
  local: {
    id: "local",
    rotulo: "Ambiente local",
    prefixoTitulo: "[Local] ",
  },
  desconhecido: {
    id: "desconhecido",
    rotulo: "Ambiente não identificado",
    prefixoTitulo: "[Não identificado] ",
  },
};

export function resolverAmbiente(raw: string | undefined): Ambiente {
  const valor = (raw ?? "").trim();
  if (valor === "prod" || valor === "test" || valor === "local") {
    return AMBIENTES[valor];
  }
  return AMBIENTES.desconhecido;
}

export function ambienteAtual(): Ambiente {
  return resolverAmbiente(import.meta.env.VITE_AMBIENTE);
}

export function tituloAba(
  base: string,
  amb: Ambiente = ambienteAtual(),
): string {
  return amb.prefixoTitulo === null ? base : `${amb.prefixoTitulo}${base}`;
}
