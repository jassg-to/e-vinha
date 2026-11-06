# Delta: Catálogo de Pessoas — Merge de duplicatas (P4)

> Specification delta — o que muda em relação ao sistema atual.

## ADDED

- Endpoint de merge de `Pessoa` (target + duplicate → target atualizado, duplicate
  tombstoned), transaction única, audit no mesmo commit.
- Campos `mergedInto string` e `mergedAt *time.Time` no documento `pessoas/{id}` (ambos
  `""`/`nil` para pessoas nunca mescladas).
- Re-apontamento em cascata de `pessoaId` em `Reserva` (incluindo `Left`/`Right` de
  split), `Agendamento` e `Membro`.
- Consolidação de dois `Membro`s num só quando ambas as pessoas têm registro:
  `dataRegistro` mais antigo, `renovacoes` unidas e dedupadas por `ano`,
  `endereco`/`autorizaImagem` escolhidos pelo operador, o segundo `Membro` absorvido.
- Resolução de tombstone: um `pessoaId` informado que já foi mesclado é seguido até o
  registro canônico antes de qualquer decisão.
- Passo de **comparação** dos dois registros antes da confirmação, que antecipa se a
  mesclagem consolida dois `Membro`s e se o ator tem papel para concluí-la.
- Tela administrativa (`roles.gestao`) de busca + comparação + confirmação de merge.

## MODIFIED

- **`Service.SearchByNome` / `Service.SearchByTelefone`** — hoje retornam todo
  documento que casa o predicado (`backend/internal/pessoas/service.go:204`,
  `:236`) → passam a excluir documentos com `mergedInto != ""` do resultado.
- **`Pessoa` (types.go)** — hoje tem `ID, Name, NameFold, Phone, PhoneKey, Nicknames,
  UIDs, CreatedAt, CreatedBy, UpdatedAt` → ganha `MergedInto string` e
  `MergedAt *time.Time`.
- **Autorização do catálogo** — hoje toda escrita/leitura de `Pessoa` usa
  `requireCatalogo` (qualquer de `atendimento`/`membros`/`almoco`,
  `backend/internal/pessoas/service.go:34`) → o merge introduz uma checagem de
  autorização **mais restrita** (`roles.gestao`), específica desta operação; as
  demais rotas (`CreatePessoa`, `SearchBy*`) continuam com `requireCatalogo` sem
  mudança. A consolidação de dois `Membro`s exige, adicionalmente,
  `roles.membros = "secretario"` (`BR-MBR-008`/`009` — `endereco` é campo restrito).
- **`Membro` — quem pode alterar** — hoje só `secretario` edita `endereco` e só
  `secretario` exclui (`BR-MBR-008`), sempre via endpoints do módulo Membros → passa a
  existir um segundo caminho de escrita sobre `Membro`, no merge do catálogo, que
  altera `dataRegistro`/`renovacoes`/`endereco`/`autorizaImagem` e absorve um registro.
  Continua exigindo `secretario`; muda o endpoint por onde a escrita entra.
- **Visibilidade da *existência* de `Membro`** — hoje `requireMembros`
  (`backend/internal/membros/service.go:43`) nega tudo do módulo a quem não tem
  nenhum `roles.membros`, então um ator só-`gestao` não sabe sequer quem é membro →
  na comparação do merge, esse ator passa a ver que as duas pessoas têm registro de
  membro (e que precisa de `secretario` para concluir). Divulgação deliberada e
  restrita à existência: `endereco` continua invisível para ele, `BR-MBR-009` intacta.
  **Correção R1-W6:** o telefone **não** entra nessa restrição. `Pessoa.Phone` sai na
  comparação para qualquer ator com `roles.gestao` — escolher qual telefone sobrevive é
  o núcleo da operação, e esse ator já enxerga o campo pelas buscas do catálogo
  (`BR-ACL-018`). O que `BR-MBR-009` protege aqui é só o `endereco` do `Membro`.
- **`Membro.dataRegistro` e `Membro.renovacoes`** — hoje imutáveis após a criação
  (`UpdateMembroPayload` não os aceita, `backend/internal/membros/types.go:83-85`;
  `renovacoes` só cresce via `POST /membros/{id}/renovacoes`) → passam a poder mudar
  **exclusivamente** pela consolidação do merge. Nenhum endpoint do módulo Membros
  ganha essa capacidade.

## REMOVED

Nenhuma. `BR-MBR-001` (uma `Pessoa`, no máximo um `Membro`) e `BR-MBR-004` (uma
renovação por ano) continuam valendo — a consolidação existe justamente para preservá-las
quando duas pessoas duplicadas se tornam uma. Nenhum comportamento hoje em produção é
removido; a busca do catálogo é apenas restringida (tombstoned fora dos resultados).
