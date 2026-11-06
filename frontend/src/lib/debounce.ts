// debounce agrupa chamadas rápidas: só executa `fn` após `delayMs` sem novas
// chamadas. Usado na busca incremental do catálogo de pessoas (catalogo-pessoas)
// para não disparar uma requisição por tecla. A função devolvida expõe `.cancel()`
// para descartar uma execução pendente (ex.: ao desmontar o componente ou ao
// selecionar uma sugestão antes do timer disparar).
export interface Debounced<A extends unknown[]> {
  (...args: A): void;
  cancel(): void;
}

export function debounce<A extends unknown[]>(
  fn: (...args: A) => void,
  delayMs: number,
): Debounced<A> {
  let timer: ReturnType<typeof setTimeout> | undefined;

  const debounced = (...args: A): void => {
    if (timer !== undefined) clearTimeout(timer);
    timer = setTimeout(() => {
      timer = undefined;
      fn(...args);
    }, delayMs);
  };

  debounced.cancel = (): void => {
    if (timer !== undefined) {
      clearTimeout(timer);
      timer = undefined;
    }
  };

  return debounced;
}
