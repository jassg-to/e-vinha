import type { TipoServicoMensal } from "$lib/types";

// Helpers PUROS de apresentação de af-servicos-mensais — ficam em $lib (não
// no componente) porque o coverage do Vitest é src/lib/** (vitest.config.ts
// exclui src/lib/components/**). Os derivados de regra de negócio
// (inscritos/lotado/excedido) vêm SEMPRE do backend — nada aqui recalcula
// política de limite (Architect.md §Semântica dos campos).

// rotuloTipo traduz o valor de wire (minúsculo, sem acento — entra no id do
// documento no backend) para o rótulo pt-BR exibido na tela.
export function rotuloTipo(tipo: TipoServicoMensal): string {
  return tipo === "aed" ? "AED" : "Irradiação";
}

const MESES_PT_BR = [
  "janeiro",
  "fevereiro",
  "março",
  "abril",
  "maio",
  "junho",
  "julho",
  "agosto",
  "setembro",
  "outubro",
  "novembro",
  "dezembro",
];

// formatarPeriodo converte "2026-09" (YYYY-MM, o formato de wire) em
// "setembro/2026" — o rótulo que a tela mostra no picker e na administração.
// Entrada malformada (fora de YYYY-MM) devolve o valor cru: não há caso de
// uso em que o backend manda algo assim, e um rótulo estranho é mais fácil
// de notar do que uma exceção não tratada.
export function formatarPeriodo(periodo: string): string {
  const [ano, mes] = periodo.split("-");
  const indice = Number(mes) - 1;
  const nomeMes = MESES_PT_BR[indice];
  if (!ano || !nomeMes) return periodo;
  return `${nomeMes}/${ano}`;
}

// CelulaVagas é o recorte mínimo que textoVagas precisa — serve tanto
// ServicoMensal quanto ServicoMensalCelula sem acoplar ao tipo inteiro.
export interface CelulaVagas {
  vagasRestantes: number;
  lotado: boolean;
  excedido: boolean;
}

// textoVagas monta o rótulo de disponibilidade exibido no picker/
// administração. lotado (só AED) e excedido (só Irradiação, soft cap) são
// mutuamente exclusivos por construção no backend — a ordem do if aqui não
// decide entre os dois, só cobre o caso em que nenhum se aplica.
export function textoVagas(celula: CelulaVagas): string {
  if (celula.lotado) return "Lotado";
  if (celula.excedido) {
    const excesso = -celula.vagasRestantes;
    const unidade = excesso === 1 ? "vaga" : "vagas";
    return `${excesso} ${unidade} acima da capacidade`;
  }
  const unidade =
    celula.vagasRestantes === 1 ? "vaga restante" : "vagas restantes";
  return `${celula.vagasRestantes} ${unidade}`;
}
