# Delta: Painel admin em tempo real

> Delta de especificação: o que muda em relação ao sistema atual.
> Reflete as decisões Q1–Q9 do `Analyst.md` (2026-09-24).

## ADICIONADO

- Com o Painel Administrativo aberto e em primeiro plano, **contas novas** (pessoa que passa a ter ≥1 login) aparecem na lista sozinhas, em no máximo ~5s, com realce breve e discreto na linha.
- *(stretch, decisão do Architect pelo custo)* A lista também reflete sozinha as demais mudanças visíveis: papel, nome, vínculo/desvínculo e mesclagem.
- Pausa do tempo real com a aba em segundo plano, e ressincronização para o estado atual ao voltar.
- Reconexão e ressincronização automáticas após queda de rede, deploy ou timeout de infra. Aviso discreto e persistente em pt-BR quando a reconexão falha.
- Encerramento do fluxo de dados, em no máximo ~5s, para um viewer que perde `roles.gestao` (ou cujo login deixa de resolver para uma pessoa com `roles.gestao`) com o painel aberto.
- Primeiro canal de dados de longa duração servido pelo backend. Ganha AD própria e entrada em `.claude/conventions/backend-go.md`.

## MODIFICADO

- **A lista do painel é carregada uma vez no `onMount`; ver contas novas exige recarregar a página** → **contas novas aparecem sem recarregar, em no máximo ~5s.** Outras mudanças de terceiros aparecem em tempo real se o stretch entrar; se não entrar, aparecem na próxima ressincronização (volta de segundo plano ou reconexão) ou ao recarregar.
- **Depois de vincular ou desvincular um login, o painel chama `reload()` explicitamente** → o requisito de a lista refletir a mudança continua. Se o `reload()` explícito continua ou é absorvido pelo tempo real é decisão da Fase 2. O comportamento visível não pode regredir.
- **Depois de alterar papel pelo painel, a linha é trocada pela resposta do `PATCH`** → continua assim do ponto de vista do usuário. Uma atualização ou ressincronização posterior não pode fazer a linha piscar nem voltar ao valor antigo.

## REMOVIDO

- Nada. O `GET /api/v1/users` continua existindo com o mesmo contrato, gate e recorte. Se ele continua sendo a carga inicial é decisão da Fase 2.
