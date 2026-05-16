export interface UserDoc {
  uid: string;
  displayName: string;
  email: string;
  photoURL: string;
  roles: Record<string, string>;
  createdAt: string;
  lastLoginAt: string;
}

export interface AuditEntry {
  id: string;
  actorUid: string;
  entityType?: string; // "user" | "evento" | "produto" — tipo da entidade alvo
  targetUid: string;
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
  notes: string;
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
  name: string;
  contact: string; // "" = sem contato; se preenchido, E.164
  items: ReservaItem[];
  productItems: ProductItem[];
  extraCharge: number; // centavos CAD, >= 0
  payments: Payment[];
  checkedInAt: string | null;
  aPagar: number; // derivado: valor líquido a pagar
  createdAt: string;
  createdBy: string;
  updatedAt: string;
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
}
