// vinculoMensagens.ts — dona única do texto de MOTIVO_PESSOA_DUPLICADA no
// frontend (P10, CriticReview R1-T2/§Risco 7 — Finding 2 do EvalReport da
// Fase 5). Mantida ancorada por `vinculoMensagens.test.ts`. Desde
// lancamento-almoco (D2) o Caixa NÃO decide mais o override por igualdade deste
// texto: decide pela presença de `estouros` no 409 (motivo "pessoa-duplicada"). O espelho Go é `almoco.MsgPessoaDuplicadaNoEvento`
// (backend/internal/almoco/service.go), ancorado por
// `TestMsgPessoaDuplicadaNoEvento_ValorTextualExato`
// (backend/internal/almoco/reserva_service_test.go).

/**
 * Mensagem do warning D6 (pessoaId duplicado no evento), espelho de
 * `MsgPessoaDuplicadaNoEvento` (Go), ainda usada pelo gate de 2 grupos e pelo
 * importador. No Caixa a confirmação vem do campo `estouros` do 409.
 */
export const MOTIVO_PESSOA_DUPLICADA =
  "já existe uma reserva vinculada a esta pessoa neste evento";
