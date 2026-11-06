# Delta: Importação modular por fonte

> Delta de especificação — o que muda em relação ao importador atual
> (`specs/archive/2026-09-05-importacao-dados-reais-2026/`, `specs/archive/2026-09-27-importador-fonte-google-sheets/`).
> Decisões da dona de 2026-09-24 (Q1-Q10) incorporadas.

## ADICIONADO

- A operadora escolhe **uma fonte** por execução (Almoço, Atendimento ou Membros), em qualquer ordem.
- **Reset do módulo da fonte** antes de escrever — todo dado do módulo sai, inclusive o criado no app.
- **Recarga de fonte** permitida, quantas vezes a dona quiser; pessoas preservadas.
- Correspondência de pessoas lidas contra **pessoas existentes no banco** pela mesma escada de
  hoje, seguindo cadeia de mesclagem até a canônica.
- `Membro.Telefone` usado como evidência de correspondência (só comparação).
- **Preenchimento de contato vazio** de pessoa existente ligada, a partir de Almoço/Atendimento,
  com audit.
- **Conferência com aprovação item a item** por candidato; mostra nomes dos dois lados só nessa
  tela; execução real aplica as decisões e recusa se o banco ou a planilha mudaram desde o ensaio.
- Registro de execução por fonte: apagados, criados, ligados, contatos preenchidos, candidatos
  aprovados/recusados/sem decisão.

## MODIFICADO

- **Barreira 5:** "cinco coleções vazias; em produção, nenhuma coleção de topo fora de
  `users`/`audit`/`importacoes`" → "só o módulo da fonte é resetado e escrito; `pessoas` e os
  outros módulos podem ter conteúdo e não são tocados (exceto contato vazio)".
- **Garantia de produção:** "nunca escreve num banco vivo" → "apaga e reescreve só o módulo da
  fonte; nunca apaga pessoa; nunca toca outro módulo".
- **Caminho de volta:** reset completo do banco → recarregar a fonte.
- **Resolução de identidade (§D6):** só entre ocorrências da execução → também contra o banco.
- **Escrita de pessoas:** sempre cria → cria só sem correspondência; havendo, liga (e preenche
  contato vazio).
- **Atendentes do AF:** criados por nome fora da escada → passam pela correspondência.
- **Ator sintético:** um novo por execução → um só por destino, reaproveitado.
- **Privacidade (§D8):** "coordenada, nunca conteúdo" sem exceção → exceção só na tela de
  conferência (nomes); relatório final e registro de execução inalterados.
- **Identidade do registro de execução e Barreira 3:** hash das três fontes + destino → por fonte,
  amarrado também ao estado do catálogo e às decisões item a item.
- **Barreira 4 (desafio):** cita `ultimo evento <data>` → existe para qualquer fonte e nomeia
  quanto do módulo será apagado.
- **Q4 da spec do Google Sheets** ("carga pontual; rodar de novo está fora") → recarga por fonte
  permitida.
- **Runbook** `.claude/procedures/IMPORTACAO_DADOS_REAIS.md`: §1 (garantia), §4-§7 (fluxo por fonte,
  conferência com decisões), §R6/reset, §11.

## REMOVIDO

- **Modo de carga das três fontes juntas.**
- A exigência de `pessoas` vazia (e de banco vazio em produção).
- A premissa de §D6 de que as três fontes precisam estar na mesma execução para não duplicar.
- A proibição de reexecução (§D7) — substituída por recarga com reset do módulo.
- Reset completo do banco como caminho de volta em produção.
