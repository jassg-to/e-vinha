import { writable } from "svelte/store";
import { authStore } from "$lib/stores/auth";
import { userDocStore } from "$lib/stores/userDoc";
import { pessoaDocStore, pessoaDocFalhaStore } from "$lib/stores/pessoaDoc";

// Estado explícito da sessão (P5/Architect Riscos §6): com dois documentos em
// cadeia (userDoc → pessoaDoc), `null` deixou de distinguir "ainda
// carregando" de "resolvido e vazio". Sem isto, o Round errado reproduz a
// trava eterna de 2026-05-31 (Quick Task) ou pisca a tela de espera pra quem
// tem acesso.
//   - "carregando": auth ainda resolvendo, ou userDoc/pessoaDoc ainda não
//     chegaram do listener.
//   - "sem-pessoa": userDoc resolveu mas pessoaId está vazio — não deveria
//     acontecer em operação normal (D1: todo login tem Pessoa, sempre), mas o
//     estado existe para não mentir "carregando" pra sempre se acontecer.
//   - "pronto": userDoc e pessoaDoc resolvidos — roles é a fonte de verdade.
//   - "irrecuperavel": a escada de recuperação do pessoaDoc (D10) esgotou as
//     tentativas — o SPA desistiu de ler a Pessoa. Diferente de "sem-pessoa"
//     (nunca teve papéis, por design), este é "não conseguimos verificar" —
//     as duas não podem se confundir (R1-B1/D11).
export type SessaoEstado =
  | "carregando"
  | "sem-pessoa"
  | "pronto"
  | "irrecuperavel";

export interface Sessao {
  uid: string | null;
  pessoaId: string | null;
  nome: string;
  roles: Record<string, string>;
  estado: SessaoEstado;
}

const inicial: Sessao = {
  uid: null,
  pessoaId: null,
  nome: "",
  roles: {},
  estado: "carregando",
};

const { subscribe, set } = writable<Sessao>(inicial);

// Cada store (auth/userDoc/pessoaDoc) empurra seu valor corrente já no
// momento do subscribe; guardamos o último de cada um em closures e
// recomputamos a sessão inteira a cada emissão de qualquer um dos três.
let latestAuthUid: string | null = null;
let latestAuthLoading = true;
let latestUserPessoaId: string | null | undefined = undefined; // undefined = userDoc ainda não emitiu
let latestUserDisplayName = "";
let latestPessoaNome: string | null = null;
let latestPessoaRoles: Record<string, string> | null = null;
let latestPessoaDocFalha = false;

function emit(): void {
  if (latestAuthLoading) {
    set({ ...inicial, estado: "carregando" });
    return;
  }
  if (!latestAuthUid) {
    // Sem usuário autenticado — guards de rota tratam o redirect pro login;
    // sessaoStore só reflete "nada resolvido ainda ou não há sessão".
    set({ ...inicial, estado: "carregando" });
    return;
  }
  if (latestUserPessoaId === undefined) {
    // userDoc ainda não emitiu nenhum valor.
    set({
      uid: latestAuthUid,
      pessoaId: null,
      nome: "",
      roles: {},
      estado: "carregando",
    });
    return;
  }
  if (latestUserPessoaId === null || latestUserPessoaId === "") {
    set({
      uid: latestAuthUid,
      pessoaId: null,
      nome: latestUserDisplayName,
      roles: {},
      estado: "sem-pessoa",
    });
    return;
  }
  if (latestPessoaDocFalha) {
    // Checagem ANTES do ramo "carregando" abaixo (R1-B1) — senão o estado
    // terminal fica escondido atrás de "carregando" pra sempre.
    set({
      uid: latestAuthUid,
      pessoaId: latestUserPessoaId,
      nome: latestUserDisplayName,
      roles: {},
      estado: "irrecuperavel",
    });
    return;
  }
  if (latestPessoaRoles === null) {
    // pessoaId presente, mas o listener de pessoas/{pessoaId} ainda não
    // entregou o snapshot.
    set({
      uid: latestAuthUid,
      pessoaId: latestUserPessoaId,
      nome: latestUserDisplayName,
      roles: {},
      estado: "carregando",
    });
    return;
  }
  set({
    uid: latestAuthUid,
    pessoaId: latestUserPessoaId,
    nome: latestPessoaNome || latestUserDisplayName,
    roles: latestPessoaRoles,
    estado: "pronto",
  });
}

authStore.subscribe((authState) => {
  const novoUid = authState.user?.uid ?? null;
  if (novoUid !== latestAuthUid) {
    // uid mudou (login novo ou logout): o que latestUserPessoaId/
    // latestPessoaRoles tinham é de uma sessão anterior — ou, no primeiro
    // carregamento, é o `null` inicial de userDocStore que antecede o
    // listener resolver, indistinguível de "resolveu e não tem pessoaId".
    // Sem este reset, essa janela é lida como "sem-pessoa" (Object.keys(
    // {}).length === 0) e o guard do (app)/+layout.svelte manda pra
    // /espera, que depois volta pra "/" quando os papéis chegam — bounce
    // via /espera em toda navegação fresca (pego pelos e2e do Step 46).
    latestUserPessoaId = undefined;
    latestPessoaRoles = null;
    latestPessoaDocFalha = false; // troca de uid não pode carregar a falha da sessão anterior
  }
  latestAuthLoading = authState.loading;
  latestAuthUid = novoUid;
  emit();
});

// O reset acima só cobre transições de uid que acontecem DEPOIS que este
// módulo assinou. Se ele é avaliado tarde — rota carregada sob demanda: o
// grafo da página (ex.: /almoco/caixa, /espera, que importam auth/api) avalia
// antes do do (app)/+layout, e o Firebase Auth já resolveu quando sessao.ts
// roda —, o reset roda primeiro e a chamada SÍNCRONA inicial do subscribe
// abaixo traz o `null` de partida do userDocStore, de novo indistinguível de
// "resolveu sem pessoaId". Resultado era "sem-pessoa" → guard manda pra
// /espera → papéis chegam → "/" (deep link perdido). Provado no browser
// contra o emulador atrasando o módulo sessao.ts (Quick Task 2026-10-12).
// Por isso o `null` da chamada inicial conta como "ainda não emitiu";
// `null` posterior é emissão de verdade (doc removido, detach). Um doc
// inexistente nunca emite a partir do `null` inicial (writable não notifica
// set(null) sobre null), então isto não cria espera nova: é o mesmo
// "carregando" do caminho normal.
let userDocAssinado = false;
userDocStore.subscribe((userDoc) => {
  latestUserPessoaId = userDoc
    ? userDoc.pessoaId
    : userDocAssinado
      ? null
      : undefined;
  latestUserDisplayName = userDoc?.displayName ?? "";
  emit();
});
userDocAssinado = true;

pessoaDocStore.subscribe((pessoaDoc) => {
  latestPessoaNome = pessoaDoc?.name ?? null;
  latestPessoaRoles = pessoaDoc?.roles ?? null;
  emit();
});

pessoaDocFalhaStore.subscribe((falha) => {
  latestPessoaDocFalha = falha;
  emit();
});

export const sessaoStore = { subscribe };
