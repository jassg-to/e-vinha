// Gate do catálogo de Pessoas no cliente — a ÚNICA cópia da disjunção.
// Guarda de rota, entrada do drawer e card do hub leem esta mesma função
// (catalogo-pessoas-crud, D6/D7); três reimplementações inline divergiriam na
// terceira superfície, que é exatamente como se cria acesso liberado sem
// navegação (ou o contrário).
//
// Espelha `requireCatalogo` do backend (`pessoas/service.go:57`), a
// implementação de BR-ACL-018: `atendimento` OU `membros` OU `almoco` OU
// `gestao` presente, QUALQUER valor — é presença de chave, não nível de papel.
//
// ATENÇÃO: ampliar o gate no backend exige ampliar aqui no mesmo passo. Se as
// duas listas divergirem, o sintoma é silencioso nos dois sentidos: mais aqui =
// tela alcançável que responde 403 em toda chamada; mais lá = permissão real
// sem nenhum caminho de navegação até ela.
const PAPEIS_DO_CATALOGO = [
  "atendimento",
  "membros",
  "almoco",
  "gestao",
] as const;

// podeAcessarCatalogo aceita o mapa de papéis da Pessoa (`$sessaoStore.roles`),
// não a sessão inteira — mantém a função pura e o teste trivial.
export function podeAcessarCatalogo(
  roles: Record<string, string> | null | undefined,
): boolean {
  if (!roles) return false;
  return PAPEIS_DO_CATALOGO.some((papel) => papel in roles);
}
