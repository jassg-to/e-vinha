# Delta: Fundo de Caixa

> Delta de especificação — o que muda em relação ao sistema atual.
> Existe apenas quando esta feature modifica comportamento existente.

## ADICIONADO

- Novo tipo de valor `ContaDenominacoes`: contagem por 10 denominações CAD
  (`c100, c50, c20, c10, c5, c2, c1, c025, c010, c005`), com total derivado (BR-CXA-013/014).
- Dois campos novos no documento `Evento`: `fundoCaixaInicial` e `fundoCaixaFinal`, ambos
  `ContaDenominacoes` opcionais (ausente = não contado) — BR-CXA-012.
- Diferença do caixa derivada na tela de caixa: `(total final − total inicial) − Σ pagamentos
  method="dinheiro"`, reativa ao store realtime, com indicador zero × não-zero + direção +
  componentes (BR-CXA-015/016).
- Seção/painel de fundo de caixa na tela de caixa para contar inicial/final e ver a Diferença.
- Rota/endpoint dedicado `PATCH /almoco/eventos/{id}/fundo-caixa` + `api.updateFundoCaixa` no SPA.

## MODIFICADO

- **Documento `Evento`** (`backend/internal/almoco/types.go`): ganha `fundoCaixaInicial` e
  `fundoCaixaFinal`. A normalização do `Evento` no boundary do snapshot
  ([realtime/evento.ts](../../frontend/src/lib/realtime/evento.ts)) e o tipo `Evento`
  ([frontend/src/lib/types.ts](../../frontend/src/lib/types.ts)) passam a incluir esses campos.
- **Endpoint dedicado novo** `PATCH /almoco/eventos/{id}/fundo-caixa` (`FundoCaixaPayload`,
  `Service.UpdateFundoCaixa` em `fundo_caixa_service.go`): aceita as duas contagens como campos
  opcionais (ponteiros → ausente = no-op), gravadas em `RunTransaction` com audit
  `"fundo de caixa contado"` na mesma tx. *(Fase 2 decidiu endpoint dedicado, não estender
  `UpdateEventoPayload` — segue AD-031, que separou estado intra-dia das pools pelo mesmo motivo;
  decisão da dona do domínio no harden Round 2.)* `Service.UpdateEvento` em si **não muda**.
- **Tela de caixa** ([caixa/+page.svelte](../../frontend/src/routes/(app)/almoco/caixa/+page.svelte)):
  passa a exibir e editar o fundo de caixa e a Diferença, derivando do `evento` e `reservasRaw`
  já assinados via `subscribeEvento`/`subscribeReservas`.

## REMOVIDO

- Nada. Feature puramente aditiva; nenhum comportamento existente é retirado.
