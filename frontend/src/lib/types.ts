// UserDoc espelha o struct Go admin.UserDoc — perfil do login. Papéis NÃO
// vivem mais aqui desde a P5 (catalogo-pessoas-autorizacao, D1): pessoaId é o
// ponteiro para a Pessoa dona dos papéis (pessoas/{id}.roles).
export interface UserDoc {
  uid: string;
  displayName: string;
  email: string;
  photoURL: string;
  pessoaId: string;
  createdAt: string;
  lastLoginAt: string;
}

// LoginInfo é um login vinculado a uma Pessoa — usado dentro de PessoaUsuario
// para listar, no painel admin, quais logins pertencem a cada pessoa (P5).
export interface LoginInfo {
  uid: string;
  displayName: string;
  email: string;
  photoURL: string;
  createdAt: string;
  lastLoginAt: string;
}

// PessoaUsuario é uma linha da lista de usuários do painel admin: uma Pessoa
// com os papéis dela (fonte única, D1) e os logins vinculados a ela. Resposta
// de GET /users (lista), PATCH /pessoas/{pessoaId}/roles e POST|DELETE
// /users/{uid}/vinculo (P5).
export interface PessoaUsuario {
  pessoaId: string;
  nome: string;
  roles: Record<string, string>;
  logins: LoginInfo[];
  // versao é o UpdateTime de pessoas/{id} em µs Unix (D10,
  // realtime-painel-admin) — usado para não regredir uma linha já
  // patchada quando uma lista mais velha (GET ou stream) chega depois.
  versao: number;
}

// SessaoDoc é a resposta de POST /auth/sync — a sessão resolvida do login:
// identidade do login (uid) + identidade canônica (pessoaId, nome) + papéis
// da pessoa (P5/D9). Primeiro paint do SPA antes dos listeners encadeados
// (userDoc → pessoaDoc) assumirem.
export interface SessaoDoc {
  uid: string;
  pessoaId: string;
  nome: string;
  roles: Record<string, string>;
  createdAt: string;
  lastLoginAt: string;
}

// AuditEntry espelha o struct Go admin.AuditEntry. actorPessoaId/actorNome
// substituem actorUid desde a P5 (D8) — o ator gravado é a Pessoa, não o
// login, e o nome é snapshot no momento da ação (a tela mostra gente, não
// UID). targetId sempre foi id genérico de entidade (era targetUid).
export interface AuditEntry {
  id: string;
  actorPessoaId: string;
  actorNome: string;
  entityType?: string; // "pessoa" | "evento" | "produto" — tipo da entidade alvo
  targetId: string;
  action: string;
  timestamp: string;
}

// Produto espelha o struct Go almoco.Produto. category é fixo após criação.
// Valores monetários em centavos de CAD (int). remaining: -1 = ilimitado, >=0 = quantidade.
export interface Produto {
  id: string;
  name: string;
  category: "bebida" | "sobremesa";
  price: number; // centavos CAD
  remaining: number; // -1 (ilimitado) ou >= 0
  createdAt: string;
  createdBy: string;
  updatedAt: string;
}

// ContaDenominacoes espelha o struct Go almoco.ContaDenominacoes.
// Cada campo é a quantidade de unidades (int ≥ 0) da denominação CAD.
// Tabela canônica denominação→centavos (W1 — espelhada em Go e em fundoCaixa.ts):
//   c100=10000  c50=5000  c20=2000  c10=1000  c5=500
//   c2=200  c1=100  c025=25  c010=10  c005=5
// Não há penny ($0.01) — retirado de circulação no CAD.
export interface ContaDenominacoes {
  c100: number; // $100 cédula
  c50: number; // $50  cédula
  c20: number; // $20  cédula
  c10: number; // $10  cédula
  c5: number; // $5   cédula
  c2: number; // $2   toonie
  c1: number; // $1   loonie
  c025: number; // $0.25 moeda
  c010: number; // $0.10 moeda
  c005: number; // $0.05 moeda
}

// Evento espelha o struct Go almoco.Evento. Datas em ISO YYYY-MM-DD;
// valores monetários em centavos de CAD (int).
// Campos de preço na convenção preco+CamelCase(categoria), ordem: adulto → infantil → pote → takeout-completo.
export interface Evento {
  id: string;
  date: string; // ISO YYYY-MM-DD
  precoAdulto: number; // centavos
  precoInfantil: number; // centavos, independente (não derivado de adulto)
  precoPote: number; // centavos
  precoTakeoutCompleto: number; // centavos
  meatCapacity: number;
  veganCapacity: number;
  meatRemaining: number;
  veganRemaining: number;
  createdAt: string;
  createdBy: string;
  updatedAt: string;
  // Walk-in pools: null = véspera (gate de modo BR-ALM-CXA-003); ≥0 = modo dia.
  tradicionalWalkinRemaining: number | null;
  simplesWalkinRemaining: number | null;
  veganWalkinRemaining: number | null;
  // Fundo de caixa: contagens físicas de dinheiro do dia (BR-CXA-012).
  // null = não contado (≠ contagem com total $0,00 — BR-CXA-013).
  // Gravado via PATCH /fundo-caixa (AD-031); NÃO em UpdateEventoPayload.
  fundoCaixaInicial: ContaDenominacoes | null;
  fundoCaixaFinal: ContaDenominacoes | null;
  // fundoFinalIncluiInicial: indica se o fundo final inclui o fundo inicial na gaveta.
  // false (default/ausente) = "não inclui"; Diferença = total final − Σ dinheiro (AD-035).
  fundoFinalIncluiInicial: boolean;
}

// ReservaItem espelha o struct Go almoco.ReservaItem.
export interface ReservaItem {
  type: "tradicional" | "simples" | "vegana";
  categoria: "adulto" | "infantil" | "pote" | "takeout-completo";
  quantidade: number;
}

// ProductItem espelha o struct Go almoco.ProductItem.
// name e price são snapshot preenchidos pelo servidor (PRD-008).
export interface ProductItem {
  produtoId: string;
  name: string; // snapshot
  price: number; // centavos CAD, snapshot
  quantity: number;
}

// Payment espelha o struct Go almoco.Payment.
export interface Payment {
  method: "dinheiro" | "square" | "etransfer";
  amount: number; // centavos CAD
}

// Reserva espelha o struct Go almoco.Reserva. aPagar é derivado, não persistido.
// checkedInAt: null = não chegou; payments: sempre vazio nesta mordida.
export interface Reserva {
  id: string;
  // name/contact são DERIVADOS por join com pessoas/{id} no backend (P11) —
  // nunca persistidos no documento Firestore. Preenchidos pelo backend em
  // toda resposta que carrega uma Reserva; nas duas telas que consomem
  // onSnapshot (Caixa, folha de takeout), a resolução é por HTTP separada
  // (ver $lib/identidadeReservas.ts) — pessoaId continua vindo ao vivo pelo
  // snapshot, name/contact não.
  name: string;
  contact: string; // "" = sem contato; se preenchido, E.164 — derivado de pessoas/{id}.contact
  items: ReservaItem[];
  productItems: ProductItem[];
  extraCharge: number; // centavos CAD, >= 0
  payments: Payment[];
  checkedInAt: string | null;
  aPagar: number; // derivado: valor líquido a pagar
  createdAt: string;
  createdBy: string;
  updatedAt: string;
  pessoaId: string; // vínculo com o catálogo de Pessoas; "" = anônimo (anonimo true) ou órfã legada — mutável via PATCH (P10)
  // Walk-in registrado pelo Caixa sem pessoa (lancamento-almoco D1). Invariante:
  // anonimo ⇒ pessoaId "". Ausente no servidor = false; distingue o anônimo da órfã legada.
  anonimo: boolean;
  // Texto livre opcional (até 500 caracteres depois do trim); "" = sem anotação.
  // Substitui o antigo items[].notes (reservas-anotacao-vagas, D1/D5).
  anotacao: string;
}

// SplitReservaResult espelha o struct Go almoco.SplitReservaResult.
// original = reserva com ID pré-existente (lado esquerdo, atualizada).
// nova = reserva recém-criada (lado direito, checkedInAt = agora).
export interface SplitReservaResult {
  original: Reserva;
  nova: Reserva;
}

export interface RolesPayload {
  gestao?: string | null;
  almoco?: string | null;
  atendimento?: string | null;
  membros?: string | null;
}

// AgendamentoStatus espelha as constantes Status* do Go atendimento.types.go (BR-AF-AGD-007).
export type AgendamentoStatus =
  | "agendado"
  | "confirmado"
  | "walk-in"
  | "realizado"
  | "cancelado"
  | "remarcado"
  | "no-show";

// Slot espelha as constantes Slot* do Go atendimento.types.go (BR-AF-AGD-002).
export type AgendamentoSlot = "18:10" | "18:35" | "19:00" | "19:30" | "";

// Agendamento espelha o struct Go atendimento.Agendamento.
// contact/notes: "" = vazio; slot: "" = walk-in/emergencial/sem slot.
//
// name, contact, plannedVolunteerName, actualVolunteerName e locked são
// DERIVADOS pelo servidor (join com pessoas/{id} e cálculo de fuso) e nunca
// são persistidos nem enviados de volta em nenhum payload — mandar qualquer um
// deles no PATCH é no-op silencioso. A fronteira da trava vive só no backend:
// a UI usa `locked` e não recalcula fuso em TypeScript.
export interface Agendamento {
  id: string;
  name: string;
  contact: string;
  date: string; // ISO YYYY-MM-DD
  slot: AgendamentoSlot;
  status: AgendamentoStatus;
  notes: string;
  // referência à Pessoa do catálogo (catalogo-pessoas). Obrigatório na criação
  // desde a P7 — "" só ocorre em dado legado pré-lançamento, não em registros novos.
  pessoaId: string;
  createdAt: string;
  createdBy: string;
  updatedAt: string;
  // Emergencial (BR-AF-AGD-005): qualquer data, sem slot, nasce realizado.
  // Imutável pós-criação.
  isEmergency: boolean;
  // Voluntários: referenciam Pessoas com roles.atendimento === "atendente".
  // "" = ausente. O planejado é preferência de continuidade e não trava
  // (BR-AF-AGD-011); o efetivo registra quem realizou e é a origem da trava
  // (BR-AF-AGD-012/013).
  plannedVolunteerPessoaId: string;
  actualVolunteerPessoaId: string;
  // DERIVADOS — join vivo com pessoas/{id}. "" quando não há voluntário.
  plannedVolunteerName: string;
  actualVolunteerName: string;
  // DERIVADO — true quando a janela de correção fechou (ou é emergencial com
  // voluntário efetivo). Travado ≠ imutável: quem tem
  // pessoaId === actualVolunteerPessoaId continua editando. Pode ficar obsoleto
  // com a tela aberta; o 403 do backend é a autoridade.
  locked: boolean;
}

// Atendente espelha o struct Go atendimento.Atendente — item de
// GET /atendimento/atendentes, que alimenta os selects de voluntário.
export interface Atendente {
  pessoaId: string;
  nome: string;
}

// PrescricaoStatus espelha as constantes PrescricaoStatus* do Go
// atendimento.passes_types.go — grafia FEMININA ("concluida", não
// "concluido"), concordando com "prescrição".
export type PrescricaoStatus = "ativo" | "concluida" | "cancelado";

// Prescricao espelha o struct Go atendimento.Prescricao (af-passes-prescricoes).
// name/contact/prescritoPorNome são DERIVADOS (join vivo com pessoas/{id} no
// momento da resposta) — nunca persistidos, nunca enviados de volta.
// mergedInto/mergedAt existem para o ramo de CONSOLIDAÇÃO da mesclagem: uma
// série absorvida mantém o status que tinha (normalmente "ativo") — filtrar
// por status NÃO substitui filtrar mergedInto === "" para achar "a série
// ativa desta pessoa".
export interface Prescricao {
  id: string;
  appointmentId: string;
  pessoaId: string;
  name: string; // DERIVADO
  contact: string; // DERIVADO
  totalPrescrito: number;
  passesRecebidos: number;
  // ultimoPasseEm é "" (nenhum passe) ou "YYYY-MM-DD" — a DATA DA SESSÃO do
  // último passe vinculado, não o instante da escrita (divergência
  // deliberada de BR-AF-PSS-012, Architect.md §A4).
  ultimoPasseEm: string;
  status: PrescricaoStatus;
  mergedInto: string; // "" = série viva; senão, id da série sobrevivente
  mergedAt: string | null;
  createdAt: string;
  createdBy: string;
  prescritoPorNome: string; // DERIVADO — join com pessoas/{createdBy}
  updatedAt: string;
}

// Passe espelha o struct Go atendimento.Passe — uma ocorrência individual de
// passe numa data de sessão, avulsa ou vinculada a uma prescrição.
// name/contact são DERIVADOS, mesma disciplina de Prescricao.
export interface Passe {
  id: string;
  pessoaId: string;
  name: string; // DERIVADO
  contact: string; // DERIVADO
  sessionDate: string; // "YYYY-MM-DD" — janela [hoje-15d, hoje] na escrita
  prescricaoId: string; // "" = avulso
  appointmentId: string; // "" = nenhum
  createdAt: string;
  createdBy: string;
  updatedAt: string;
}

// CheckinItem espelha o struct Go atendimento.CheckinItem — uma entrada da
// lista de check-in unificada (GET /checkin). UNIÃO DISCRIMINADA por `tipo`
// (Passo 21, tasks.md): cada variante só carrega o payload do próprio tipo —
// mais preciso que o `?: T | null` do Go (que usa omitempty no wire), e deixa
// o TypeScript estreitar `item.agendamento`/`item.prescricao`/`item.passe`
// automaticamente a partir de `item.tipo` sem checagem de null redundante.
interface CheckinItemBase {
  pessoaId: string;
  name: string; // identidade resolvida por join; placeholder se órfã
  contact: string;
  // recebeuPasseHoje: a pessoa tem algum passe com sessionDate === a data da
  // lista — derivado sobre as três fontes (decisão do bônus).
  recebeuPasseHoje: boolean;
  // passeHojeId: "" se recebeuPasseHoje === false; senão o id do passe do dia
  // (alvo do "desfazer"). Com dois passes do dia para a mesma pessoa, é o
  // mais recente por createdAt (R1-W1).
  passeHojeId: string;
}
export interface CheckinItemAgendamento extends CheckinItemBase {
  tipo: "agendamento";
  agendamento: Agendamento;
}
export interface CheckinItemPrescricao extends CheckinItemBase {
  tipo: "prescricao";
  prescricao: Prescricao;
}
export interface CheckinItemPasseAvulso extends CheckinItemBase {
  tipo: "passeAvulso";
  passe: Passe;
}
export type CheckinItem =
  | CheckinItemAgendamento
  | CheckinItemPrescricao
  | CheckinItemPasseAvulso;

// ContextoPrescricao espelha o struct Go atendimento.ContextoPrescricao — a
// resposta de GET /prescricoes/contexto, que alimenta o formulário ANTES do
// submit para que os dois avisos de BR sejam possíveis sem inventar
// semântica de 409: prescricaoAtiva preenchida avisa que ela será concluída
// ao prescrever (PSS-007); passeAvulsoHoje preenchido oferece a vinculação
// (PSS-015/016).
export interface ContextoPrescricao {
  pessoaId: string;
  name: string;
  contact: string;
  podePrescrever: boolean;
  motivo: string; // "" quando podePrescrever === true
  prescricaoAtiva: Prescricao | null;
  passeAvulsoHoje: Passe | null;
}

// ResultadoExclusaoPasse espelha o struct Go atendimento.ResultadoExclusaoPasse
// — corpo de DELETE /passes/{id} (200, não 204): quando a reversão de
// PSS-014 é SUPRIMIDA pela precedência de PSS-007 (a pessoa já tem outra
// série ativa), motivo explica por que a série não voltou a "ativo".
export interface ResultadoExclusaoPasse {
  prescricaoId: string; // "" se o passe excluído era avulso
  revertidaParaAtiva: boolean;
  motivo: string; // preenchido só quando a reversão foi SUPRIMIDA
}

// HistoricoPessoa espelha o struct Go atendimento.HistoricoPessoa — corpo de
// GET /historico/{pessoaId}: leitura completa, SEM janela de 28 dias e SEM
// filtro de status/mergedInto — o único lugar onde uma prescrição oculta
// pela janela ou uma série absorvida pela consolidação aparecem.
export interface HistoricoPessoa {
  pessoaId: string;
  name: string;
  contact: string;
  prescricoes: Prescricao[]; // mais recente primeiro
  passes: Passe[]; // mais recente primeiro
}

// Pessoa espelha o struct Go pessoas.Pessoa — registro de identidade
// compartilhada do catálogo (catalogo-pessoas). contact/phoneKey/usernameKey:
// "" = sem contato/sem chave; nicknames/uids: [] = nenhum. phoneKey/
// usernameKey são derivados, nunca entrada — mutuamente exclusivos (um
// contato classifica como telefone OU como username, nunca os dois).
// mergedInto: "" = registro vivo; senão, ID da Pessoa canônica que absorveu
// este registro (tombstone — catalogo-pessoas-merge). mergedAt: null quando vivo.
export interface Pessoa {
  id: string;
  name: string;
  nameFold: string;
  contact: string;
  phoneKey: string;
  usernameKey: string;
  nicknames: string[];
  uids: string[];
  createdAt: string;
  createdBy: string;
  updatedAt: string;
  mergedInto: string;
  mergedAt: string | null;
}

// PessoaDetail espelha o struct Go pessoas.PessoaDetail — a resposta de
// GET/PATCH /pessoas/{id} (catalogo-pessoas-crud). Estende Pessoa porque o Go
// EMBUTE *Pessoa, então os campos inlinam no JSON.
// redirectedFrom: "" na leitura direta; preenchido com o id PEDIDO quando ele
// era tombstone e a cadeia resolveu para outra Pessoa — a tela precisa dizer
// "essa pessoa foi mesclada", não trocar o registro em silêncio.
// roles NÃO vem no wire (json:"-" no Go): o gate destas rotas é amplo e expor
// papéis diria a qualquer voluntária quem é admin.
export interface PessoaDetail extends Pessoa {
  redirectedFrom: string;
}

// Renovacao espelha o struct Go membros.Renovacao — fato aditivo (BR-MBR-003),
// nunca valor/forma de pagamento.
export interface Renovacao {
  ano: number;
  data: string; // ISO YYYY-MM-DD
  registradaPor: string;
}

// Membro espelha membros.MembroView. endereco/telefone ficam ausentes
// (undefined, não "") quando o caller é voluntario — filtro por papel
// aplicado no backend (BR-MBR-009); o frontend nunca recebe o que o papel
// não vê. contact (o contato da Pessoa) é incondicional — visível a
// qualquer papel com roles.membros (P8). telefone (feature
// contato-whatsapp-pessoa, D4) é o telefone de FILIAÇÃO/ONCA, dado
// restrito, distinto e sem relação com contact.
export interface Membro {
  id: string;
  pessoaId: string;
  name: string;
  nicknames: string[];
  contact?: string;
  endereco?: string;
  telefone?: string;
  dataRegistro: string; // ISO YYYY-MM-DD
  renovacoes: Renovacao[];
  emDia: boolean;
  autorizaImagem: boolean;
  createdAt: string;
  createdBy: string;
  updatedAt: string;
}

// Origem espelha pessoasmerge.Origem — o único vocabulário aceito para campo
// em conflito na mesclagem (D2). Nunca um valor literal digitado: o servidor
// lê o valor CORRENTE do lado escolhido dentro da transaction.
export type Origem = "target" | "duplicate";

// MergePessoasPayload é o corpo de POST /pessoas/merge.
// endereco/telefoneMembro/autorizaImagem só são lidos quando a operação
// consolida Membro; ignorados caso contrário. telefoneMembro é NOMEADO
// distinto de contact de propósito (D1 aplicado à mesclagem): contact é o
// contato aberto da Pessoa, telefoneMembro é o telefone restrito de
// filiação — confundir os dois no payload seria o mesmo erro de
// nomenclatura que o rename phone→contact eliminou no resto do wire.
export interface MergePessoasPayload {
  targetId: string;
  duplicateId: string;
  name: Origem;
  contact: Origem;
  endereco: Origem;
  telefoneMembro: Origem;
  autorizaImagem: Origem;
}

// Referencias conta vínculos apontando para uma Pessoa, com o mesmo shape
// servindo três papéis: o que existe antes de mesclar (MergePreview.referencias),
// o que foi efetivamente movido (MergeResult.reapontadas) e o que sobrou
// depois da varredura (MergeResult.residuo).
//
// voluntariosPrevistos/voluntariosEfetivos, mesclagensAnteriores
// (catalogo-pessoas-consistencia, P12), prescricoes/passes
// (af-passes-prescricoes) e inscricoesServicoMensal (af-servicos-mensais)
// são ACRÉSCIMOS — nenhum campo renomeado ou removido, espelhando
// backend/internal/pessoasmerge/types.go.
// mesclagensAnteriores conta os tombstones que já apontavam para a duplicata
// absorvida e passam a apontar para o alvo (F10); numa mesclagem comum — duas
// Pessoas que nunca absorveram ninguém — vale 0 nas três exibições.
// passes e inscricoesServicoMensal são vínculo simples (família uniforme);
// prescricoes pode envolver CONSOLIDAÇÃO de duas séries ativas em uma só
// quando as duas pessoas têm série ativo (Architect.md §A9) — o número aqui
// é sempre "quantas prescrições da duplicata foram tocadas", não "quantas
// sobreviveram". Nenhuma vaga de serviço mensal é recalculada pela
// mesclagem — re-apontar pessoaId não muda quantas inscrições existem nem
// em que mês.
export interface Referencias {
  reservas: number;
  agendamentos: number;
  membros: number;
  logins: number;
  voluntariosPrevistos: number;
  voluntariosEfetivos: number;
  mesclagensAnteriores: number;
  prescricoes: number;
  passes: number;
  inscricoesServicoMensal: number;
}

// MembroResumo é o recorte de Membro que a comparação expõe. endereco/
// telefone ficam ausentes (undefined, não "") quando o chamador não é
// secretario — mesmo padrão de Membro.endereco/telefone (BR-MBR-009): a
// chave nem chega no wire.
export interface MembroResumo {
  id: string;
  dataRegistro: string; // ISO YYYY-MM-DD
  renovacoes: Renovacao[];
  autorizaImagem: boolean;
  endereco?: string;
  telefone?: string;
}

// MergePreview é a resposta de GET /pessoas/merge/preview — a comparação
// informativa que precede a escolha campo a campo. O gate real continua no
// POST (defesa em profundidade); motivoBloqueio é "" quando podeConcluir.
export interface MergePreview {
  target: Pessoa;
  duplicate: Pessoa;
  resolvedTargetId: string;
  resolvedDuplicateId: string;
  consolidaMembro: boolean;
  podeConcluir: boolean;
  motivoBloqueio: string;
  referencias: Referencias;
  membroTarget?: MembroResumo;
  membroDuplicate?: MembroResumo;
}

// MergeResult é o corpo de POST /pessoas/merge. NÃO é Pessoa: informa qual
// registro foi de fato usado quando um dos IDs era tombstone, e reporta
// honestamente o resíduo que a varredura de reconciliação não convergiu.
export interface MergeResult {
  target: Pessoa;
  resolvedTargetId: string;
  resolvedDuplicateId: string;
  reapontadas: Referencias;
  consolidouMembro: boolean;
  // Discriminado por tipo — medido pelo estado real após a varredura, nunca
  // deduzido, independentemente de por que ela parou.
  residuo: Referencias;
}

// --- af-servicos-mensais ---

// TipoServicoMensal espelha as constantes Tipo* do Go
// atendimento.servicos_types.go — MINÚSCULO e sem acento, porque o valor
// entra no id determinístico do documento no backend.
export type TipoServicoMensal = "irradiacao" | "aed";

// ServicoMensal espelha o struct Go atendimento.ServicoMensal. inscritos/
// lotado/excedido são DERIVADOS pelo servidor (nunca recalculados em
// TypeScript — são regra de negócio, SVC-002/003).
export interface ServicoMensal {
  id: string;
  tipo: TipoServicoMensal;
  periodo: string; // YYYY-MM
  capacidade: number;
  // vagasRestantes pode ser NEGATIVO em Irradiação (soft cap, SVC-002);
  // nunca negativo em AED (hard cap, SVC-003).
  vagasRestantes: number;
  createdAt: string;
  updatedAt: string;
  createdBy: string;
  // criadoAutomaticamente: true quando o mês nasceu de uma inscrição
  // (SVC-005) — rastro para a auditoria, não regra de negócio.
  criadoAutomaticamente: boolean;
  inscritos: number;
  lotado: boolean; // só true para AED
  excedido: boolean; // só true para Irradiação — acende o [+]
}

// ServicoMensalCelula espelha o struct Go atendimento.ServicoMensalCelula —
// o item do picker de encaminhamento e da tela de administração. id === ""
// quando virtual: o período não tem documento por trás (R1-W3) — mesma
// aparência e mesmas informações de um mês já criado (SVC-008/011).
export interface ServicoMensalCelula {
  id: string;
  tipo: TipoServicoMensal;
  periodo: string;
  capacidade: number;
  vagasRestantes: number;
  inscritos: number;
  virtual: boolean;
  lotado: boolean;
  excedido: boolean;
}

// PeriodoJanela agrupa as duas células (Irradiação + AED) de um mesmo
// período — o picker único de SVC-011, os dois tipos lado a lado.
export interface PeriodoJanela {
  periodo: string;
  celulas: ServicoMensalCelula[]; // sempre 2: irradiacao, aed
}

// JanelaServicosMensais é a resposta de GET /atendimento/servicos-mensais.
export interface JanelaServicosMensais {
  periodos: PeriodoJanela[];
}

// InscricaoView espelha o struct Go atendimento.InscricaoView — nome/
// contact são JOIN VIVO com o catálogo no momento da resposta (Q1), nunca
// persistidos, nunca enviados de volta em nenhum payload.
export interface InscricaoView {
  id: string;
  servicoMensalId: string;
  tipo: TipoServicoMensal;
  periodo: string;
  pessoaId: string;
  nome: string; // DERIVADO
  contact: string; // DERIVADO
  appointmentId: string;
  createdAt: string;
  createdBy: string;
}

// Estouro espelha almoco.Estouro (lancamento-almoco D2): motivo estruturado do 409 de
// confirmação do gate de 3 tipos. motivo ∈ vaga | estoque | pessoa-duplicada; nome = tipo de
// vaga, nome do produto ou "".
export interface Estouro {
  motivo: "vaga" | "estoque" | "pessoa-duplicada";
  nome: string;
}

// Compra espelha almoco.Compra: compra de emergência paga com o fundo de caixa (D5).
export interface Compra {
  id: string;
  descricao: string;
  valor: number; // centavos CAD, > 0
  createdAt: string;
  createdBy: string;
  updatedAt: string;
}
