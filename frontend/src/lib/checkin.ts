import type { CheckinItem, Prescricao } from "$lib/types";

// Derivações PURAS da lista de check-in unificada (af-passes-prescricoes,
// Passo 23) — ficam em $lib (não no componente) porque o coverage do Vitest
// é src/lib/** (vitest.config.ts exclui src/lib/components/**). Sem import
// de componente nem de store — só tipos e lógica.

// SLOT_ORDER espelha slotOrder (backend/internal/atendimento/service.go):
// vazio/walk-in ao fim.
const SLOT_ORDER: Record<string, number> = {
  "18:10": 0,
  "18:35": 1,
  "19:00": 2,
  "19:30": 3,
  "": 4,
};

function slotOrder(slot: string): number {
  return SLOT_ORDER[slot] ?? 4;
}

// ordenarCheckinItems replica a ordenação que GET /checkin já devolve
// (agendamentos por slot, depois prescrições e avulsos por nome) — ORDENAÇÃO
// DE FALLBACK: o backend é a fonte da ordem; isto existe para o cliente
// reordenar sem round-trip depois de mesclar/filtrar a lista localmente
// (ex.: o filtro por nome da Recepção, Passo 27).
export function ordenarCheckinItems(itens: CheckinItem[]): CheckinItem[] {
  const agendamentos = itens.filter((i) => i.tipo === "agendamento");
  const nomeados = itens.filter((i) => i.tipo !== "agendamento");

  agendamentos.sort((a, b) => {
    if (a.tipo !== "agendamento" || b.tipo !== "agendamento") return 0;
    const oa = slotOrder(a.agendamento.slot);
    const ob = slotOrder(b.agendamento.slot);
    if (oa !== ob) return oa - ob;
    return a.agendamento.createdAt.localeCompare(b.agendamento.createdAt);
  });
  nomeados.sort((a, b) => a.name.localeCompare(b.name, "pt-BR"));

  return [...agendamentos, ...nomeados];
}

// progressoLabel: "1 de 2 passes" — singular ("passe") só quando o TOTAL
// prescrito é 1, independente de quantos já foram recebidos ("0 de 1 passe").
export function progressoLabel(prescricao: Prescricao): string {
  const unidade = prescricao.totalPrescrito === 1 ? "passe" : "passes";
  return `${prescricao.passesRecebidos} de ${prescricao.totalPrescrito} ${unidade}`;
}

// AcoesCheckinItem: quais ações uma entrada de check-in oferece — derivado do
// tipo e do estado (recebeuPasseHoje, status da prescrição). Decide QUE
// AÇÃO aparece; quem executa é o componente/página.
export interface AcoesCheckinItem {
  podeReceberPasse: boolean;
  podeDesfazerPasseHoje: boolean;
  podeCancelarPrescricao: boolean;
}

export function acoesDoItem(item: CheckinItem): AcoesCheckinItem {
  switch (item.tipo) {
    case "agendamento":
      return {
        podeReceberPasse: !item.recebeuPasseHoje,
        podeDesfazerPasseHoje: item.recebeuPasseHoje,
        podeCancelarPrescricao: false,
      };
    case "prescricao":
      return {
        // Gate por STATUS da série E por recebeuPasseHoje — corrigido no
        // achado F1 da Fase 5 (sdd-avaliador, af-passes-prescricoes): a
        // versão anterior gateava só por status, deixando "Recebeu passe"
        // visível na entrada de prescrição mesmo depois de a pessoa já ter
        // recebido um passe hoje (por AGENDAMENTO ou por outra entrada),
        // assimétrico com o gate de agendamento. Analyst.md diz três vezes
        // que a ação deve sumir de TODAS as entradas da pessoa no dia após
        // o 1º passe — decisão da dona: Analyst vence. Para uma série
        // totalPrescrito > 1 receber MAIS de um passe no mesmo dia, o
        // caminho deixou de ser a lista de check-in: excluir o passe do dia
        // e registrar de novo, ou usar o fluxo avulso ("Nova pessoa para
        // passe" em /atendimento/passes, que não passa por este gate).
        podeReceberPasse:
          item.prescricao.status === "ativo" && !item.recebeuPasseHoje,
        podeDesfazerPasseHoje: item.recebeuPasseHoje,
        // PSS-018: só uma prescrição status=ativo pode ser cancelada — a
        // entrada "concluída hoje" (R1-B2, série que o último passe acabou
        // de fechar) não oferece cancelar.
        podeCancelarPrescricao: item.prescricao.status === "ativo",
      };
    case "passeAvulso":
      // O item JÁ É o passe de hoje — só desfazer, nunca "receber" de novo
      // (não há como um avulso "receber" um segundo passe pela lista; isso
      // duplicaria o dia — a duplicata, se existir, só é visível no histórico).
      return {
        podeReceberPasse: false,
        podeDesfazerPasseHoje: true,
        podeCancelarPrescricao: false,
      };
  }
}

// jaRecebeuHoje: alias semântico de item.recebeuPasseHoje, para os
// componentes não lerem o campo cru direto e ficarem simétricos às outras
// derivações testadas aqui.
export function jaRecebeuHoje(item: CheckinItem): boolean {
  return item.recebeuPasseHoje;
}
