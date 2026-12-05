import { goto } from "$app/navigation";
import { refreshToken } from "$lib/stores/auth";
import { snackbarStore } from "$lib/stores/snackbar";
import type {
  UserDoc,
  PessoaUsuario,
  SessaoDoc,
  AuditEntry,
  RolesPayload,
  Evento,
  ContaDenominacoes,
  Compra,
  Estouro,
  Payment,
  Produto,
  Reserva,
  SplitReservaResult,
  Agendamento,
  AgendamentoSlot,
  AgendamentoStatus,
  Atendente,
  Pessoa,
  PessoaDetail,
  Membro,
  Renovacao,
  MergePessoasPayload,
  MergePreview,
  MergeResult,
  Prescricao,
  Passe,
  CheckinItem,
  CheckinItemAgendamento,
  CheckinItemPrescricao,
  CheckinItemPasseAvulso,
  ContextoPrescricao,
  ResultadoExclusaoPasse,
  HistoricoPessoa,
  TipoServicoMensal,
  ServicoMensal,
  ServicoMensalCelula,
  PeriodoJanela,
  JanelaServicosMensais,
  InscricaoView,
} from "$lib/types";

export type {
  UserDoc,
  PessoaUsuario,
  SessaoDoc,
  AuditEntry,
  RolesPayload,
  Evento,
  ContaDenominacoes,
  Compra,
  Estouro,
  Produto,
  Reserva,
  SplitReservaResult,
  Agendamento,
  AgendamentoSlot,
  AgendamentoStatus,
  Atendente,
  Pessoa,
  PessoaDetail,
  Membro,
  Renovacao,
  MergePessoasPayload,
  MergePreview,
  MergeResult,
  Prescricao,
  Passe,
  CheckinItem,
  CheckinItemAgendamento,
  CheckinItemPrescricao,
  CheckinItemPasseAvulso,
  ContextoPrescricao,
  ResultadoExclusaoPasse,
  HistoricoPessoa,
  TipoServicoMensal,
  ServicoMensal,
  ServicoMensalCelula,
  PeriodoJanela,
  JanelaServicosMensais,
  InscricaoView,
};

// Payloads de evento: preços/capacidades em centavos; campos opcionais (ausente
// → copia do mais recente no create / no-op no update).
// Ordem de preços: adulto → infantil → pote → takeout-completo.
export interface CreateEventoPayload {
  date: string;
  precoAdulto?: number;
  precoInfantil?: number;
  precoPote?: number;
  precoTakeoutCompleto?: number;
  meatCapacity?: number;
  veganCapacity?: number;
}

export interface UpdateEventoPayload {
  date?: string;
  precoAdulto?: number;
  precoInfantil?: number;
  precoPote?: number;
  precoTakeoutCompleto?: number;
  meatCapacity?: number;
  veganCapacity?: number;
}

export interface UpdatePoolsPayload {
  tradicionalWalkinRemaining?: number;
  simplesWalkinRemaining?: number;
  veganWalkinRemaining?: number;
}

// FundoCaixaPayload é o corpo de PATCH /almoco/eventos/{id}/fundo-caixa.
// Todos os campos são opcionais: ausente → no-op (mantém o valor existente — AD-031).
// Pelo menos um campo deve ser informado. NÃO inclui UpdateEventoPayload.
// fundoFinalIncluiInicial: ausente = no-op (AD-035).
export interface FundoCaixaPayload {
  fundoCaixaInicial?: ContaDenominacoes;
  fundoCaixaFinal?: ContaDenominacoes;
  fundoFinalIncluiInicial?: boolean;
}

// Payloads de produto: price/remaining em centavos/inteiro; campos ausentes = no-op no update.
export interface CreateProdutoPayload {
  name: string;
  category: "bebida" | "sobremesa";
  price: number; // centavos CAD, > 0
  remaining: number; // -1 (ilimitado) ou >= 0
}

export interface UpdateProdutoPayload {
  name?: string;
  price?: number;
  remaining?: number;
}

// RegisterPaymentPayload é o corpo de POST .../pagamentos.
// amount em centavos CAD (>0); method ∈ {dinheiro, square, etransfer}.
// O frontend filtra entradas com amount==0 antes de enviar.
export interface RegisterPaymentPayload {
  payments: Array<{
    method: "dinheiro" | "square" | "etransfer";
    amount: number; // centavos CAD, > 0
  }>;
}

// RevokePaymentPayload é o corpo de DELETE .../pagamentos/{index}.
// expected = valor que o cliente vê na posição {index}; expectedCount = payments.length visto pelo cliente.
// Ambos são detecção otimista de concorrência (409 se divergir).
export interface RevokePaymentPayload {
  expected: { method: "dinheiro" | "square" | "etransfer"; amount: number };
  expectedCount: number; // payments.length que o cliente via
}

// EditPaymentPayload é o corpo de PATCH .../pagamentos/{index}.
// expected/expectedCount = estado atual visto pelo cliente (concorrência); method/amount = novo valor.
export interface EditPaymentPayload {
  expected: { method: "dinheiro" | "square" | "etransfer"; amount: number };
  expectedCount: number;
  method: "dinheiro" | "square" | "etransfer";
  amount: number;
}

// Payloads de reserva: full-array replace (sem ponteiros).
// O frontend reenvia o conjunto mutável completo reconstruído do estado atual.
// Payloads de divisão de reserva.
// O backend valida conservação (Σ dos dois lados = original).
// amount ≥ 0 em Payments (zero = método não-alocado, filtrado pelo backend antes de persistir).
// name/contact SAÍRAM (P11) — identidade é derivada por join com pessoas/{id}.
export interface SplitSidePayload {
  items: ReservaItemPayload[];
  productItems: ProductItemPayload[];
  extraCharge: number;
  payments: Array<{
    method: "dinheiro" | "square" | "etransfer";
    amount: number;
  }>;
  // pessoaId: vínculo com o catálogo de Pessoas para este lado. Ausente/"" =
  // HERDA o pessoaId da reserva original (P11, revoga D7-split — nunca mais
  // desvincula); "<id>" = autoritativo.
  pessoaId?: string;
  // Anotação do lado: autoritativa, sem herança no servidor (D3) — "" = lado sem
  // anotação. OBRIGATÓRIA no tipo: ausente o servidor trata como "" e apagaria
  // a anotação em silêncio, então o compilador recusa o esquecimento (R1-W3).
  anotacao: string;
}

export interface SplitReservaPayload {
  left: SplitSidePayload; // reserva original (mantém ID)
  right: SplitSidePayload; // reserva nova (novo doc)
  checkInNova?: boolean; // true = nova recebe checkedInAt=agora (BR-RSV-022, divisão pelo caixa); ausente/false = herda da original (BR-RSV-026)
}

export interface ReservaItemPayload {
  type: "tradicional" | "simples" | "vegana";
  categoria: "adulto" | "infantil" | "pote" | "takeout-completo";
  quantidade: number;
}

export interface ProductItemPayload {
  produtoId: string;
  quantity: number;
}

// CreateReservaPayload é o corpo de POST /almoco/eventos/{id}/reservas.
// name/contact SAÍRAM (P11) — identidade é derivada por join com pessoas/{id}.
// pessoaId é obrigatório (o servidor rejeita ausente/null/"" com 400 "pessoa é
// obrigatória"), EXCETO com walkIn: true, onde ausente/"" grava um walk-in anônimo
// (lancamento-almoco D1).
export interface CreateReservaPayload {
  items: ReservaItemPayload[];
  productItems: ProductItemPayload[];
  extraCharge: number;
  force: boolean;
  // walkIn: criação pelo Caixa de quem chega sem reserva — nasce presente
  // (checkedInAt = agora). Só createReserva respeita.
  walkIn?: boolean;
  // Obrigatório fora do walk-in; com walkIn pode faltar (reserva anônima).
  pessoaId?: string;
  // Pagamentos registrados junto do pedido (D3); omitir = sem pagamento.
  payments?: Payment[];
  // Obrigatória no tipo (R1-W3): ver SplitSidePayload.anotacao. Até 500 caracteres.
  anotacao: string;
}

// CompraPayload é o corpo de POST/PATCH /almoco/eventos/{id}/compras[/{compraId}]
// (substituição completa; valor em centavos CAD, > 0).
export interface CompraPayload {
  descricao: string;
  valor: number;
}

// UpdateReservaPayload é o corpo de PATCH /almoco/eventos/{id}/reservas/{reservaId}.
// name/contact SAÍRAM (P11) — identidade é derivada por join com pessoas/{id}.
export interface UpdateReservaPayload {
  items: ReservaItemPayload[];
  productItems: ProductItemPayload[];
  extraCharge: number;
  force: boolean;
  // pessoaId (P10/P11, AD-003): ausente = no-op (preserva o vínculo atual);
  // "<id>" = vincula/troca (resolve cadeia de mesclagem no servidor). `null`
  // é uma requisição VÁLIDA no wire, mas o servidor devolve 400 "pessoa é
  // obrigatória" em reserva NÃO anônima (P11 revoga o desvínculo que a P10
  // entregava); em reserva anônima (D1) null/"" é no-op e ela segue anônima. `| null` aqui é
  // deliberado e espelha o que o wire aceita, não o que o cliente deve
  // produzir: tipar `?: string` puro contradiz patchPessoaId ($lib/vinculo.ts),
  // que devolve `string | null | undefined` — `npm run check` derrubaria. O
  // cliente NUNCA deve mandar null aqui; o guard fica na tela.
  pessoaId?: string | null;
  // Pagamentos feitos junto da edição (D3): o servidor faz APPEND aos existentes.
  payments?: Payment[];
  // true só quando a edição vem do Caixa (exceção E, D2): no período de reservas o Caixa
  // não checa carne/vegana. O servidor decide o resto da fase por data + vagas.
  caixa?: boolean;
  // Full replace (D3): obrigatória no tipo para que ninguém apague a anotação por
  // esquecimento; quem edita reenvia a anotação atual (R1-W3).
  anotacao: string;
}

// CreateAgendamentoPayload é o corpo de POST /atendimento/agendamentos.
// walkin=true: ignora slot, data em [hoje-15d, hoje], qualquer dia da semana.
// walkin=false (regular): date deve ser quarta-feira, slot um dos 4 fixos.
// emergency=true: qualquer data, slot proibido, nasce realizado.
export interface CreateAgendamentoPayload {
  date: string;
  slot?: AgendamentoSlot;
  walkin: boolean;
  notes?: string;
  // pessoaId obrigatório: vínculo com o catálogo (catalogo-pessoas). Todo agendamento nasce vinculado.
  pessoaId: string;
  // emergency é mutuamente exclusivo com walkin (400 se ambos). O campo se
  // chama `emergency` no payload e `isEmergency` na resposta — assimetria
  // deliberada, para espelhar o par walkin/status.
  emergency?: boolean;
  // Voluntário planejado: aceito em qualquer criação.
  plannedVolunteerPessoaId?: string;
  // Voluntário efetivo: só aceito com emergency=true (é o único ramo que nasce
  // realizado); nos outros o backend responde 400.
  actualVolunteerPessoaId?: string;
}

// CreatePessoaPayload é o corpo de POST /pessoas (catalogo-pessoas).
// uids não é aceito nesta fatia (nasce []).
export interface CreatePessoaPayload {
  name: string;
  contact?: string;
  nicknames?: string[];
}

// UpdatePessoaPayload é o corpo de PATCH /pessoas/{id} (catalogo-pessoas-crud).
// Semântica AD-003 por campo: ausente (chave omitida) = no-op; null = limpa;
// valor = seta. Duas assimetrias que valem lembrar:
//   - name: null é 400 no servidor — nome é obrigatório, como já é na criação.
//   - contact: null limpa contact E phoneKey/usernameKey; valor não-canonizável
//     é preservado cru com as duas chaves vazias, igual à criação.
// nameFold/phoneKey/usernameKey nunca são entrada — o servidor os recalcula.
// nicknames, uids e roles não têm caminho de escrita nesta fatia.
export interface UpdatePessoaPayload {
  name?: string | null;
  contact?: string | null;
}

// CreateMembroPayload é o corpo de POST /membros. dataRegistro ausente =
// default hoje (America/Toronto); passada é permitida (transcrição do papel).
export interface CreateMembroPayload {
  pessoaId: string;
  endereco?: string;
  telefone?: string;
  dataRegistro?: string;
  autorizaImagem?: boolean;
}

// RenovacaoPayload é o corpo de POST /membros/{id}/renovacoes. data ausente =
// default hoje. ano: retroativa livre até o ano de registro, antecipada
// limitada a ano corrente + 1 (BR-MBR-004).
export interface RenovacaoPayload {
  ano: number;
  data?: string;
}

// UpdateMembroPayload é o corpo de PATCH /membros/{id}. endereco/telefone:
// ausente = no-op; null = limpa; string = seta (AD-003). pessoaId/
// dataRegistro/renovacoes não são editáveis por PATCH.
export interface UpdateMembroPayload {
  endereco?: string | null;
  telefone?: string | null;
  autorizaImagem?: boolean;
}

// UpdateAgendamentoPayload é o corpo de PATCH /atendimento/agendamentos/{id}.
// slot/notes: ausente (chave omitida) = no-op; null = limpa; valor = seta (AD-003).
// date/status: ausente = no-op; sem caso de null.
// Os dois campos de voluntário seguem a mesma semântica AD-003 — e a distinção
// importa: sair de `realizado` com actualVolunteerPessoaId AUSENTE faz o
// backend auto-limpar o campo, enquanto mandá-lo com valor no mesmo patch é
// 400. isEmergency não existe aqui: é imutável pós-criação.
export interface UpdateAgendamentoPayload {
  slot?: AgendamentoSlot | null;
  date?: string;
  status?: AgendamentoStatus;
  notes?: string | null;
  plannedVolunteerPessoaId?: string | null;
  actualVolunteerPessoaId?: string | null;
  // pessoaId (P10): a EXCEÇÃO entre os campos AD-003 deste payload — ausente =
  // no-op (troca de Pessoa); null é uma requisição VÁLIDA no wire, mas o
  // servidor sempre devolve 400 "pessoa é obrigatória" (pessoaId é obrigatório
  // desde a P7). `| null` aqui é deliberado e espelha o que o wire aceita, não
  // o que o cliente deve produzir: tipar `?: string` puro contradiz
  // patchPessoaId ($lib/vinculo.ts), que devolve `string | null | undefined` e
  // alimenta este campo (rota de agendamentos) — `npm run check` derrubaria.
  // O cliente NUNCA deve mandar null aqui; o guard fica na tela (rota de
  // agendamentos), não no tipo.
  pessoaId?: string | null;
}

// CreatePrescricaoPayload é o corpo de POST /atendimento/prescricoes.
// appointmentId é a ÚNICA origem possível de identidade (PSS-004): pessoaId,
// name/contact e o voluntário efetivo saem dele no backend — não há campo
// pessoaId aqui de propósito. vincularPasseId ausente/"" = não vincular;
// presente = confirmação EXPLÍCITA de PSS-016 de que o passe avulso do dia
// conta como o primeiro da série nova.
export interface CreatePrescricaoPayload {
  appointmentId: string;
  totalPrescrito: number;
  vincularPasseId?: string;
}

// CreatePassePayload é o corpo de POST /atendimento/passes — três formas de
// chamada, distinguidas pelo que vem preenchido (Architect.md §Contrato de
// API): pessoaId+sessionDate ("Nova pessoa para passe", tombstone REJEITADO);
// prescricaoId+sessionDate ("Recebeu passe" numa prescrição); appointmentId+
// sessionDate ("Recebeu passe" num agendamento, tombstone RESOLVIDO). Corpo
// sem nenhum dos três discriminadores → 400.
export interface CreatePassePayload {
  pessoaId?: string;
  prescricaoId?: string;
  appointmentId?: string;
  sessionDate: string;
}

// --- af-servicos-mensais ---

// CreateServicoMensalPayload é o corpo de POST /atendimento/servicos-mensais
// (criação manual, SVC-015/016). capacidade deve ser > 0; periodo não pode
// ser passado (Q8).
export interface CreateServicoMensalPayload {
  tipo: TipoServicoMensal;
  periodo: string; // YYYY-MM
  capacidade: number;
}

// PatchServicoMensalPayload é o corpo de PATCH
// /atendimento/servicos-mensais/{id} — só a capacidade é ajustável
// (SVC-014); tipo/período de um mês existente não mudam.
export interface PatchServicoMensalPayload {
  capacidade: number;
}

// CreateInscricaoPayload é o corpo de POST /atendimento/inscricoes. A
// inscrição é criada por (tipo, periodo), NUNCA por servicoMensalId — o
// servidor deriva o mês sozinho e decide "existe/não existe" dentro da
// própria transação; é o que torna o mês virtual do picker implementável
// sem o cliente escolher entre "inscrever" e "criar mês e inscrever".
export interface CreateInscricaoPayload {
  appointmentId: string;
  tipo: TipoServicoMensal;
  periodo: string;
}

// API_BASE_URL exportado (Passo 16, realtime-painel-admin): o módulo de
// stream ($lib/realtime/usuariosStream.ts) monta a URL do SSE com o mesmo
// valor, sem duplicar a leitura de import.meta.env.
export const API_BASE_URL = import.meta.env.VITE_API_BASE_URL ?? "";

async function apiFetch<T>(
  path: string,
  options: RequestInit = {},
): Promise<T> {
  const token = await refreshToken();

  const response = await fetch(`${API_BASE_URL}${path}`, {
    ...options,
    headers: {
      "Content-Type": "application/json",
      Authorization: `Bearer ${token}`,
      ...(options.headers ?? {}),
    },
  });

  if (response.status === 401) {
    snackbarStore.show({
      text: "Sessão expirada. Faça login novamente.",
      severity: "error",
    });
    goto("/login");
    throw new Error("unauthenticated");
  }

  if (!response.ok) {
    const body = await response
      .json()
      .catch(() => ({ error: response.statusText }));
    // `estouros` (lancamento-almoco D2): só no 409 confirmável do gate de 3 tipos; é o
    // discriminador que abre a confirmação. Aditivo: demais chamadores ignoram.
    throw Object.assign(new Error(body.error ?? "api error"), {
      status: response.status,
      estouros: body.estouros as Estouro[] | undefined,
    });
  }

  if (response.status === 204) {
    return undefined as T;
  }

  return response.json() as Promise<T>;
}

export const api = {
  // Sem corpo: o backend lê nome/e-mail/foto do ID token verificado — um
  // perfil mandado pelo cliente seria forjável.
  syncUser(): Promise<SessaoDoc> {
    return apiFetch("/api/v1/auth/sync", { method: "POST" });
  },

  // reresolverSessao cura o ponteiro obsoleto do login sem registrar isso
  // como um novo login (D6) — usado pela escada de recuperação do
  // pessoaDoc e pelo botão "Verificar agora" da tela de espera.
  reresolverSessao(): Promise<SessaoDoc> {
    return apiFetch("/api/v1/auth/reresolve", { method: "POST" });
  },

  // listUsers devolve uma linha por Pessoa (não por login) — os logins
  // vinculados vêm agrupados dentro de cada PessoaUsuario (P5/D1).
  listUsers(): Promise<PessoaUsuario[]> {
    return apiFetch("/api/v1/users");
  },

  // patchRoles muta os papéis da Pessoa — a mudança vale, estruturalmente,
  // para todos os logins vinculados a ela (P5/D1).
  patchRoles(pessoaId: string, payload: RolesPayload): Promise<PessoaUsuario> {
    return apiFetch(`/api/v1/pessoas/${pessoaId}/roles`, {
      method: "PATCH",
      body: JSON.stringify(payload),
    });
  },

  // vincularLogin anexa um login (uid) a uma Pessoa existente do catálogo —
  // ação privativa de admin (D4). A pessoa resultante ganha a união (D5) dos
  // papéis dos dois lados.
  vincularLogin(uid: string, pessoaId: string): Promise<PessoaUsuario> {
    return apiFetch(`/api/v1/users/${uid}/vinculo`, {
      method: "POST",
      body: JSON.stringify({ pessoaId }),
    });
  },

  // desvincularLogin devolve o login à condição de identidade separada e sem
  // acesso — devolve a Pessoa NOVA que o login passa a apontar (D6).
  desvincularLogin(uid: string): Promise<PessoaUsuario> {
    return apiFetch(`/api/v1/users/${uid}/vinculo`, {
      method: "DELETE",
    });
  },

  getAudit(params?: {
    actorPessoaId?: string;
    targetId?: string;
  }): Promise<AuditEntry[]> {
    const qs = new URLSearchParams();
    if (params?.actorPessoaId) qs.set("actorPessoaId", params.actorPessoaId);
    if (params?.targetId) qs.set("targetId", params.targetId);
    const query = qs.toString() ? `?${qs.toString()}` : "";
    return apiFetch(`/api/v1/audit${query}`);
  },

  listEventos(): Promise<Evento[]> {
    return apiFetch("/api/v1/almoco/eventos");
  },

  createEvento(payload: CreateEventoPayload): Promise<Evento> {
    return apiFetch("/api/v1/almoco/eventos", {
      method: "POST",
      body: JSON.stringify(payload),
    });
  },

  updateEvento(id: string, payload: UpdateEventoPayload): Promise<Evento> {
    return apiFetch(`/api/v1/almoco/eventos/${id}`, {
      method: "PATCH",
      body: JSON.stringify(payload),
    });
  },

  updatePools(eventoId: string, payload: UpdatePoolsPayload): Promise<Evento> {
    return apiFetch(`/api/v1/almoco/eventos/${eventoId}/pools`, {
      method: "PATCH",
      body: JSON.stringify(payload),
    });
  },

  updateFundoCaixa(
    eventoId: string,
    payload: FundoCaixaPayload,
  ): Promise<Evento> {
    return apiFetch(`/api/v1/almoco/eventos/${eventoId}/fundo-caixa`, {
      method: "PATCH",
      body: JSON.stringify(payload),
    });
  },

  deleteEvento(id: string): Promise<{
    eventoId: string;
    reservasRemovidas: number;
    produtosRemovidos: number;
    comprasRemovidas: number;
  }> {
    return apiFetch(`/api/v1/almoco/eventos/${id}`, {
      method: "DELETE",
    });
  },

  listCompras(eventoId: string): Promise<Compra[]> {
    return apiFetch(`/api/v1/almoco/eventos/${eventoId}/compras`);
  },

  createCompra(eventoId: string, payload: CompraPayload): Promise<Compra> {
    return apiFetch(`/api/v1/almoco/eventos/${eventoId}/compras`, {
      method: "POST",
      body: JSON.stringify(payload),
    });
  },

  updateCompra(
    eventoId: string,
    compraId: string,
    payload: CompraPayload,
  ): Promise<Compra> {
    return apiFetch(`/api/v1/almoco/eventos/${eventoId}/compras/${compraId}`, {
      method: "PATCH",
      body: JSON.stringify(payload),
    });
  },

  deleteCompra(
    eventoId: string,
    compraId: string,
  ): Promise<{ compraId: string; eventoId: string }> {
    return apiFetch(`/api/v1/almoco/eventos/${eventoId}/compras/${compraId}`, {
      method: "DELETE",
    });
  },

  listProdutos(eventoId: string): Promise<Produto[]> {
    return apiFetch(`/api/v1/almoco/eventos/${eventoId}/produtos`);
  },

  createProduto(
    eventoId: string,
    payload: CreateProdutoPayload,
  ): Promise<Produto> {
    return apiFetch(`/api/v1/almoco/eventos/${eventoId}/produtos`, {
      method: "POST",
      body: JSON.stringify(payload),
    });
  },

  updateProduto(
    eventoId: string,
    produtoId: string,
    payload: UpdateProdutoPayload,
  ): Promise<Produto> {
    return apiFetch(
      `/api/v1/almoco/eventos/${eventoId}/produtos/${produtoId}`,
      {
        method: "PATCH",
        body: JSON.stringify(payload),
      },
    );
  },

  deleteProduto(
    eventoId: string,
    produtoId: string,
  ): Promise<{ produtoId: string }> {
    return apiFetch(
      `/api/v1/almoco/eventos/${eventoId}/produtos/${produtoId}`,
      {
        method: "DELETE",
      },
    );
  },

  listReservas(eventoId: string): Promise<Reserva[]> {
    return apiFetch(`/api/v1/almoco/eventos/${eventoId}/reservas`);
  },

  createReserva(
    eventoId: string,
    payload: CreateReservaPayload,
  ): Promise<Reserva> {
    return apiFetch(`/api/v1/almoco/eventos/${eventoId}/reservas`, {
      method: "POST",
      body: JSON.stringify(payload),
    });
  },

  updateReserva(
    eventoId: string,
    reservaId: string,
    payload: UpdateReservaPayload,
  ): Promise<Reserva> {
    return apiFetch(
      `/api/v1/almoco/eventos/${eventoId}/reservas/${reservaId}`,
      {
        method: "PATCH",
        body: JSON.stringify(payload),
      },
    );
  },

  deleteReserva(
    eventoId: string,
    reservaId: string,
  ): Promise<{ reservaId: string; eventoId: string }> {
    return apiFetch(
      `/api/v1/almoco/eventos/${eventoId}/reservas/${reservaId}`,
      {
        method: "DELETE",
      },
    );
  },

  registerPayment(
    eventoId: string,
    reservaId: string,
    payload: RegisterPaymentPayload,
  ): Promise<Reserva> {
    return apiFetch(
      `/api/v1/almoco/eventos/${eventoId}/reservas/${reservaId}/pagamentos`,
      {
        method: "POST",
        body: JSON.stringify(payload),
      },
    );
  },

  revokePayment(
    eventoId: string,
    reservaId: string,
    index: number,
    payload: RevokePaymentPayload,
  ): Promise<Reserva> {
    return apiFetch(
      `/api/v1/almoco/eventos/${eventoId}/reservas/${reservaId}/pagamentos/${index}`,
      {
        method: "DELETE",
        body: JSON.stringify(payload),
      },
    );
  },

  editPayment(
    eventoId: string,
    reservaId: string,
    index: number,
    payload: EditPaymentPayload,
  ): Promise<Reserva> {
    return apiFetch(
      `/api/v1/almoco/eventos/${eventoId}/reservas/${reservaId}/pagamentos/${index}`,
      {
        method: "PATCH",
        body: JSON.stringify(payload),
      },
    );
  },

  checkIn(eventoId: string, reservaId: string): Promise<Reserva> {
    return apiFetch(
      `/api/v1/almoco/eventos/${eventoId}/reservas/${reservaId}/checkin`,
      {
        method: "POST",
      },
    );
  },

  undoCheckIn(eventoId: string, reservaId: string): Promise<Reserva> {
    return apiFetch(
      `/api/v1/almoco/eventos/${eventoId}/reservas/${reservaId}/checkin`,
      {
        method: "DELETE",
      },
    );
  },

  splitReserva(
    eventoId: string,
    reservaId: string,
    payload: SplitReservaPayload,
  ): Promise<SplitReservaResult> {
    return apiFetch(
      `/api/v1/almoco/eventos/${eventoId}/reservas/${reservaId}/divisao`,
      {
        method: "POST",
        body: JSON.stringify(payload),
      },
    );
  },

  listAgendamentos(date?: string): Promise<Agendamento[]> {
    const qs = date ? `?date=${date}` : "";
    return apiFetch(`/api/v1/atendimento/agendamentos${qs}`);
  },

  createAgendamento(payload: CreateAgendamentoPayload): Promise<Agendamento> {
    return apiFetch("/api/v1/atendimento/agendamentos", {
      method: "POST",
      body: JSON.stringify(payload),
    });
  },

  updateAgendamento(
    id: string,
    payload: UpdateAgendamentoPayload,
  ): Promise<Agendamento> {
    return apiFetch(`/api/v1/atendimento/agendamentos/${id}`, {
      method: "PATCH",
      body: JSON.stringify(payload),
    });
  },

  // Pessoas com roles.atendimento === "atendente", ordenadas por nome —
  // alimenta os selects de voluntário planejado/efetivo. Lista pode vir vazia
  // (nenhuma atendente cadastrada): os selects ficam sem opções e a criação
  // segue possível sem voluntário.
  listAtendentes(): Promise<Atendente[]> {
    return apiFetch("/api/v1/atendimento/atendentes");
  },

  // --- Passes e prescrições (af-passes-prescricoes) ---

  // Lista de check-in unificada: as três fontes (agendamentos do dia,
  // prescrições ativas dentro da janela de 28 dias + concluídas hoje, passes
  // avulsos do dia) numa resposta só, já ordenada. date ausente = hoje em
  // America/Toronto (mesmo default de listAgendamentos).
  listCheckin(date?: string): Promise<CheckinItem[]> {
    const qs = date ? `?date=${date}` : "";
    return apiFetch(`/api/v1/atendimento/checkin${qs}`);
  },

  // Cria uma prescrição a partir de um agendamento realizado (PSS-004/006).
  // Conclui a série ativa anterior da mesma pessoa na mesma transação
  // (PSS-007) — sem aviso extra no cliente; o formulário mostra o aviso
  // ANTES via contextoPrescricao.
  criarPrescricao(payload: CreatePrescricaoPayload): Promise<Prescricao> {
    return apiFetch("/api/v1/atendimento/prescricoes", {
      method: "POST",
      body: JSON.stringify(payload),
    });
  },

  // Alimenta o formulário de prescrição ANTES do submit — os dois avisos de
  // BR (série ativa que será concluída, passe avulso do dia vinculável) sem
  // inventar semântica de 409.
  contextoPrescricao(appointmentId: string): Promise<ContextoPrescricao> {
    return apiFetch(
      `/api/v1/atendimento/prescricoes/contexto?appointmentId=${encodeURIComponent(appointmentId)}`,
    );
  },

  // Único patch aceito é {"status":"cancelado"} (PSS-018) — corpo fixo, sem
  // payload próprio: não há outro campo editável nesta rota.
  cancelarPrescricao(id: string): Promise<Prescricao> {
    return apiFetch(`/api/v1/atendimento/prescricoes/${id}`, {
      method: "PATCH",
      body: JSON.stringify({ status: "cancelado" }),
    });
  },

  // Registra um passe — três formas de chamada distinguidas pelo que vem
  // preenchido em CreatePassePayload (ver comentário do tipo).
  registrarPasse(payload: CreatePassePayload): Promise<Passe> {
    return apiFetch("/api/v1/atendimento/passes", {
      method: "POST",
      body: JSON.stringify(payload),
    });
  },

  // Exclui um passe (PSS-013/014) — 200 com corpo, NÃO 204: quando a
  // reversão de concluida→ativo é suprimida pela precedência de PSS-007
  // (a pessoa já tem outra série ativa), o motivo explica por quê.
  excluirPasse(id: string): Promise<ResultadoExclusaoPasse> {
    return apiFetch(`/api/v1/atendimento/passes/${id}`, {
      method: "DELETE",
    });
  },

  // Histórico completo de uma pessoa — SEM janela de 28 dias e SEM filtro de
  // status/mergedInto: o único lugar onde uma prescrição oculta pela janela
  // ou uma série absorvida pela consolidação da mesclagem aparecem.
  historico(pessoaId: string): Promise<HistoricoPessoa> {
    return apiFetch(
      `/api/v1/atendimento/historico/${encodeURIComponent(pessoaId)}`,
    );
  },

  // --- Catálogo de pessoas (catalogo-pessoas) ---

  // Busca única do PessoaPicker (telefone-padrao-busca-final): o SERVIDOR
  // decide a estratégia a partir do texto — nome (prefixo), telefone completo
  // (igualdade), final do telefone (4+ dígitos) ou username. Entrada que a
  // estratégia não casa → [] (sem erro); vazia → 400.
  searchPessoas(q: string): Promise<Pessoa[]> {
    return apiFetch(`/api/v1/pessoas?q=${encodeURIComponent(q)}`);
  },

  createPessoa(payload: CreatePessoaPayload): Promise<Pessoa> {
    return apiFetch("/api/v1/pessoas", {
      method: "POST",
      body: JSON.stringify(payload),
    });
  },

  // Leitura por id (catalogo-pessoas-crud). Atravessa a cadeia de mesclagem:
  // pedir um id que virou tombstone devolve a Pessoa canônica com
  // redirectedFrom preenchido, não um 404 mudo nem um registro morto.
  // 404 = não existe (ou elo da cadeia sumiu); 500 = cadeia corrompida.
  getPessoa(id: string): Promise<PessoaDetail> {
    return apiFetch(`/api/v1/pessoas/${encodeURIComponent(id)}`);
  },

  // Correção de identidade (catalogo-pessoas-crud). O servidor recanoniza
  // nameFold/phoneKey na mesma escrita — sem isso a Pessoa editada sumiria da
  // busca. Corpo vazio devolve o estado atual sem gravar nada (nem audit).
  // 409 = a Pessoa foi mesclada; buscar de novo.
  updatePessoa(
    id: string,
    payload: UpdatePessoaPayload,
  ): Promise<PessoaDetail> {
    return apiFetch(`/api/v1/pessoas/${encodeURIComponent(id)}`, {
      method: "PATCH",
      body: JSON.stringify(payload),
    });
  },

  // --- Mesclagem de duplicatas (catalogo-pessoas-merge) ---

  // Comparação informativa que precede a escolha campo a campo — o gate real
  // continua no POST (defesa em profundidade).
  previewMergePessoas(
    targetId: string,
    duplicateId: string,
  ): Promise<MergePreview> {
    return apiFetch(
      `/api/v1/pessoas/merge/preview?targetId=${encodeURIComponent(targetId)}&duplicateId=${encodeURIComponent(duplicateId)}`,
    );
  },

  mergePessoas(payload: MergePessoasPayload): Promise<MergeResult> {
    return apiFetch("/api/v1/pessoas/merge", {
      method: "POST",
      body: JSON.stringify(payload),
    });
  },

  // --- Membros anuais ---

  listMembros(): Promise<Membro[]> {
    return apiFetch("/api/v1/membros");
  },

  getMembro(id: string): Promise<Membro> {
    return apiFetch(`/api/v1/membros/${id}`);
  },

  createMembro(payload: CreateMembroPayload): Promise<Membro> {
    return apiFetch("/api/v1/membros", {
      method: "POST",
      body: JSON.stringify(payload),
    });
  },

  registrarRenovacao(id: string, payload: RenovacaoPayload): Promise<Membro> {
    return apiFetch(`/api/v1/membros/${id}/renovacoes`, {
      method: "POST",
      body: JSON.stringify(payload),
    });
  },

  updateMembro(id: string, payload: UpdateMembroPayload): Promise<Membro> {
    return apiFetch(`/api/v1/membros/${id}`, {
      method: "PATCH",
      body: JSON.stringify(payload),
    });
  },

  deleteMembro(id: string): Promise<void> {
    return apiFetch(`/api/v1/membros/${id}`, {
      method: "DELETE",
    });
  },

  // --- Serviços mensais (af-servicos-mensais) ---

  // Janela do picker/administração: os dois tipos agrupados por período,
  // pelo menos o mês atual e os dois seguintes, com um período extra quando
  // o último já tem alguma inscrição (SVC-007). Meses ainda não criados
  // vêm como células virtuais (id === "") com a mesma aparência das reais.
  listarServicosMensais(): Promise<JanelaServicosMensais> {
    return apiFetch("/api/v1/atendimento/servicos-mensais");
  },

  // Criação manual de um mês (SVC-015) — privativa de atendente. periodo no
  // passado é recusado (Q8); (tipo, periodo) duplicado é 409 (SVC-016).
  criarServicoMensal(
    payload: CreateServicoMensalPayload,
  ): Promise<ServicoMensal> {
    return apiFetch("/api/v1/atendimento/servicos-mensais", {
      method: "POST",
      body: JSON.stringify(payload),
    });
  },

  // Ajuste de capacidade (SVC-004/014) — privativo de atendente. Reduzir
  // abaixo do número de inscritos é 409 informando o mínimo aceitável.
  ajustarCapacidadeServicoMensal(
    id: string,
    payload: PatchServicoMensalPayload,
  ): Promise<ServicoMensal> {
    return apiFetch(`/api/v1/atendimento/servicos-mensais/${id}`, {
      method: "PATCH",
      body: JSON.stringify(payload),
    });
  },

  // Lista somente-leitura de quem está inscrito num mês (Q2) — nome/telefone
  // são join vivo com o catálogo no momento da resposta.
  listarInscritosDoServico(servicoMensalId: string): Promise<InscricaoView[]> {
    return apiFetch(
      `/api/v1/atendimento/servicos-mensais/${servicoMensalId}/inscricoes`,
    );
  },

  // Encaminha a pessoa do agendamento realizado para um serviço mensal
  // (SVC-009) — privativo do próprio voluntário efetivo daquele
  // agendamento. AED sem vaga é 409; Irradiação sem vaga aceita e o
  // contador fica negativo (soft cap, SVC-002).
  criarInscricao(payload: CreateInscricaoPayload): Promise<InscricaoView> {
    return apiFetch("/api/v1/atendimento/inscricoes", {
      method: "POST",
      body: JSON.stringify(payload),
    });
  },

  // Cancela uma inscrição — remove o registro e devolve a vaga na mesma
  // operação atômica (Q3). Qualquer atendente pode cancelar (SVC-013,
  // assimetria deliberada em relação a criarInscricao).
  cancelarInscricao(id: string): Promise<void> {
    return apiFetch(`/api/v1/atendimento/inscricoes/${id}`, {
      method: "DELETE",
    });
  },

  // Inscrições vinculadas a um agendamento — a lista que o detalhe do
  // agendamento exibe, alcançável também para cancelar a partir de lá.
  listarInscricoesDoAgendamento(
    appointmentId: string,
  ): Promise<InscricaoView[]> {
    return apiFetch(
      `/api/v1/atendimento/agendamentos/${appointmentId}/inscricoes`,
    );
  },
};
