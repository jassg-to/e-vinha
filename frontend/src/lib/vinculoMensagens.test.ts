import { describe, it, expect } from "vitest";
import { MOTIVO_PESSOA_DUPLICADA } from "./vinculoMensagens";

// Ancora o valor textual exato de MOTIVO_PESSOA_DUPLICADA nos dois lados
// (P10, CriticReview R1-T2/§Risco 7). A constante Go de origem é
// almoco.MsgPessoaDuplicadaNoEvento (backend/internal/almoco/service.go).
// Importa a MESMA constante exportada por ./vinculoMensagens (também
// consumida por frontend/src/routes/(app)/almoco/caixa/+page.svelte, walk-in
// e edição inline — decide qual 409 ganha OverrideConfirm) em vez de
// declarar uma cópia local: mudar o texto real do componente sem mudar aqui
// agora derruba este teste, em vez de deixá-lo verde por comparar consigo
// mesmo (Finding 2 do EvalReport da Fase 5 — a versão anterior comparava uma
// cópia local com ela mesma e não pegava esse drift).
// O anexo Go é TestMsgPessoaDuplicadaNoEvento_ValorTextualExato
// (backend/internal/almoco/reserva_service_test.go).

describe("MOTIVO_PESSOA_DUPLICADA (espelho de almoco.MsgPessoaDuplicadaNoEvento)", () => {
  it("mantém o valor textual exato usado para decidir o OverrideConfirm no Caixa", () => {
    expect(MOTIVO_PESSOA_DUPLICADA).toBe(
      "já existe uma reserva vinculada a esta pessoa neste evento",
    );
  });
});
