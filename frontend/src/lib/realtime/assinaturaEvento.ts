// assinaturaEvento.ts — troca de listeners por evento (Caixa e Cozinha).
// Puro: não importa `firebase/*`; a página passa as assinaturas prontas.
//
// Duas garantias de "nenhum dado de um evento chega depois da troca":
// (a) os `unsubscribe` da troca anterior são chamados ANTES de assinar o novo;
// (b) cada troca tem uma geração; a página embrulha todo callback com
//     `if (!vivo()) return;` e o `vivo` antigo vira false na troca/encerrar.

export interface AssinaturaPorEvento {
  trocar(iniciar: (vivo: () => boolean) => Array<() => void>): () => boolean;
  encerrar(): void;
}

export function criarAssinaturaPorEvento(): AssinaturaPorEvento {
  let geracao = 0;
  let unsubscribes: Array<() => void> = [];

  function desligar(): void {
    const atuais = unsubscribes;
    unsubscribes = [];
    for (const u of atuais) u();
  }

  return {
    trocar(iniciar) {
      desligar();
      geracao += 1;
      const minha = geracao;
      const vivo = (): boolean => minha === geracao;
      unsubscribes = iniciar(vivo);
      return vivo;
    },
    encerrar() {
      desligar();
      geracao += 1;
    },
  };
}
