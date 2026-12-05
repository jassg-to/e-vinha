// Helpers de formatação de moeda (CAD em centavos) e data (ISO YYYY-MM-DD),
// ancorados no fuso America/Toronto para casar com a lógica do backend.

const TORONTO_TZ = "America/Toronto";
export const EDIT_WINDOW_DAYS = 90;
const ACTIVE_WINDOW_DAYS = 15;

// formatCAD converte centavos para string monetária: 2500 → "$25.00".
export function formatCAD(cents: number): string {
  return `$${(cents / 100).toFixed(2)}`;
}

// parseCADToCents converte uma entrada em dólares ("25.00", "25") para centavos
// (2500). Arredonda ao centavo mais próximo ("25.999" → 2600). Entrada inválida
// (não-numérica) → NaN, que o chamador trata como erro de validação.
export function parseCADToCents(str: string): number {
  const trimmed = str.trim();
  if (trimmed === "") return NaN;
  const value = Number(trimmed);
  if (!Number.isFinite(value)) return NaN;
  return Math.round(value * 100);
}

// formatDateBR converte ISO YYYY-MM-DD para dd/MM/yyyy. Faz parse manual da
// string (sem new Date) para evitar deslocamento de fuso.
export function formatDateBR(iso: string): string {
  const [year, month, day] = iso.split("-");
  return `${day}/${month}/${year}`;
}

// todayTorontoISO devolve a data de hoje (YYYY-MM-DD) no fuso America/Toronto.
// en-CA formata como YYYY-MM-DD.
export function todayTorontoISO(): string {
  return new Intl.DateTimeFormat("en-CA", {
    timeZone: TORONTO_TZ,
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
  }).format(new Date());
}

// todayLocalISO devolve a data de hoje (YYYY-MM-DD) no fuso do navegador —
// aproximação aceitável para o Atendimento Fraterno (a recepção opera
// fisicamente em Toronto); o backend revalida contra America/Toronto de
// qualquer forma.
export function todayLocalISO(): string {
  const d = new Date();
  const yyyy = d.getFullYear();
  const mm = String(d.getMonth() + 1).padStart(2, "0");
  const dd = String(d.getDate()).padStart(2, "0");
  return `${yyyy}-${mm}-${dd}`;
}

// editWindowFloorISO devolve a data-piso da janela de edição (hoje-90d, Toronto).
function editWindowFloorISO(): string {
  const [y, m, d] = todayTorontoISO().split("-").map(Number);
  const dt = new Date(Date.UTC(y, m - 1, d));
  dt.setUTCDate(dt.getUTCDate() - EDIT_WINDOW_DAYS);
  return dt.toISOString().slice(0, 10);
}

// isEventoFuturo: a data é estritamente posterior a hoje (Toronto).
export function isEventoFuturo(date: string): boolean {
  return date > todayTorontoISO();
}

// isEventoEditavel: a data está dentro da janela de 90 dias (date >= hoje-90d),
// o que inclui todos os eventos futuros.
export function isEventoEditavel(date: string): boolean {
  return date >= editWindowFloorISO();
}

// activeCeilingISO devolve hoje+15d (Toronto) — teto da janela de atividade.
function activeCeilingISO(): string {
  const [y, m, d] = todayTorontoISO().split("-").map(Number);
  const dt = new Date(Date.UTC(y, m - 1, d));
  dt.setUTCDate(dt.getUTCDate() + ACTIVE_WINDOW_DAYS);
  return dt.toISOString().slice(0, 10);
}

// isEventoAtivo: a data cai na janela dos próximos 15 dias (hoje ≤ date ≤ hoje+15d).
// Define o evento "atualmente aberto a reservas".
export function isEventoAtivo(date: string): boolean {
  return date >= todayTorontoISO() && date <= activeCeilingISO();
}

// classificarAPagar classifica o valor a pagar em três estados:
// "devendo" (> 0), "quitado" (== 0), "doação" (< 0, excesso = doação implícita, RSV-010).
export type EstadoPagamento = "devendo" | "quitado" | "doação";

export function classificarAPagar(cents: number): EstadoPagamento {
  if (cents > 0) return "devendo";
  if (cents === 0) return "quitado";
  return "doação";
}

// formatCapacity formata um valor de capacidade remaining (float64 do backend):
// inteiro → sem decimal ("90"); fracionário → uma casa decimal com ponto ("89.5").
// Ponto como separador decimal (canadense). Sem arredondamento — exibe o valor exato.
export function formatCapacity(n: number): string {
  if (n % 1 === 0) return String(Math.round(n));
  return n.toFixed(1);
}

// formatDateTimeBR formata um instante como "dd/MM/yyyy HH:mm" em America/Toronto,
// 24h. Monta a string a partir de formatToParts com hourCycle "h23": `hour12: false`
// pode render a meia-noite como "24:05" em alguns motores ICU, e o format() de
// pt-BR insere ", " entre data e hora.
export function formatDateTimeBR(d: Date): string {
  const parts = new Intl.DateTimeFormat("pt-BR", {
    timeZone: TORONTO_TZ,
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
    hourCycle: "h23",
  }).formatToParts(d);
  const get = (type: Intl.DateTimeFormatPartTypes): string =>
    parts.find((p) => p.type === type)?.value ?? "";
  return `${get("day")}/${get("month")}/${get("year")} ${get("hour")}:${get("minute")}`;
}

// formatDiaMesHoraBR formata um instante como "dd/MM HH:mm" (sem ano) em
// America/Toronto, 24h. Mesmo formatToParts/h23 de formatDateTimeBR (evita
// "24:05" na meia-noite). Usado no carimbo "Atualizada" da lista de reservas.
export function formatDiaMesHoraBR(d: Date): string {
  const parts = new Intl.DateTimeFormat("pt-BR", {
    timeZone: TORONTO_TZ,
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
    hourCycle: "h23",
  }).formatToParts(d);
  const get = (type: Intl.DateTimeFormatPartTypes): string =>
    parts.find((p) => p.type === type)?.value ?? "";
  return `${get("day")}/${get("month")} ${get("hour")}:${get("minute")}`;
}

// idadeRelativa descreve há quanto tempo uma reserva foi criada (lancamento-almoco D1):
// a célula Nome do walk-in anônimo no Caixa. Função pura: `agoraMs` vem do chamador, que o
// avança a cada 30 s. < 60 s (ou relógio adiantado, futuro) → "há menos de 1 minuto";
// 1 min → "há 1 minuto"; N < 60 → "há N minutos"; ≥ 60 → "há H h MM min".
export function idadeRelativa(createdAtISO: string, agoraMs: number): string {
  const t = new Date(createdAtISO).getTime();
  const minutos = Math.floor((agoraMs - t) / 60000);
  if (!Number.isFinite(minutos) || minutos < 1) return "há menos de 1 minuto";
  if (minutos === 1) return "há 1 minuto";
  if (minutos < 60) return `há ${minutos} minutos`;
  const h = Math.floor(minutos / 60);
  const m = String(minutos % 60).padStart(2, "0");
  return `há ${h} h ${m} min`;
}

// formatHoraBR formata um instante como "HH:mm" em America/Toronto, 24h (h23, mesmo
// motivo de formatDateTimeBR).
export function formatHoraBR(d: Date): string {
  const parts = new Intl.DateTimeFormat("pt-BR", {
    timeZone: TORONTO_TZ,
    hour: "2-digit",
    minute: "2-digit",
    hourCycle: "h23",
  }).formatToParts(d);
  const get = (type: Intl.DateTimeFormatPartTypes): string =>
    parts.find((p) => p.type === type)?.value ?? "";
  return `${get("hour")}:${get("minute")}`;
}
