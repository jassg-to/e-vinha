// vinculoMensagens.ts — dona única do texto de MOTIVO_PESSOA_DUPLICADA no
// frontend (P10, CriticReview R1-T2/§Risco 7 — Finding 2 do EvalReport da
// Fase 5). Exportada para que `caixa/+page.svelte` e
// `vinculoMensagens.test.ts` compartilhem a MESMA constante em vez de cópias
// locais — importar (não copiar) é o que faz mudar o texto aqui quebrar o
// teste. O espelho Go é `almoco.MsgPessoaDuplicadaNoEvento`
// (backend/internal/almoco/service.go), ancorado por
// `TestMsgPessoaDuplicadaNoEvento_ValorTextualExato`
// (backend/internal/almoco/reserva_service_test.go).

/**
 * Mensagem do warning D6 (pessoaId duplicado no evento) — só esse 409 ganha
 * override no Caixa (walk-in e edição inline); os demais (capacidade,
 * estoque, nome/contato) mantêm o snackbar atual (R2-B2, evita overbooking
 * não aprovado).
 */
export const MOTIVO_PESSOA_DUPLICADA =
  "já existe uma reserva vinculada a esta pessoa neste evento";
