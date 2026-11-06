# Delta: catalogo-pessoas-almoco (P2)

> Specification delta — what changes relative to the current system.

## ADDED

- Campo `pessoaId string` em `Reserva` (`backend/internal/almoco/reserva_types.go`), em
  `ReservaPayload` e em `SplitSide` — `json:"pessoaId"`, `""` = sem vínculo.
- Validação em transação: `CreateReserva` valida a existência da `Pessoa` referenciada antes de
  commitar, mesmo padrão de `CreateAgendamento` (`backend/internal/atendimento/service.go:264-275`).
  `SplitReserva` valida a existência de `Left.PessoaID` e `Right.PessoaID` (quando preenchidos)
  na mesma transação que já lê a reserva original, antes de qualquer `tx.Set`/`tx.Create`.
- `PessoaPicker.svelte` embutido em:
  - `frontend/src/routes/(app)/almoco/eventos/[id]/reservas/novo/+page.svelte`
  - `frontend/src/routes/(app)/almoco/caixa/+page.svelte` (form inline de encaixe walk-in)
  - `frontend/src/routes/(app)/almoco/eventos/[id]/reservas/[reservaId]/dividir/+page.svelte`
    (**dois** pickers independentes — coluna esquerda/original e direita/nova)
- `roles.almoco` somado à lista de papéis aceitos por `requireCatalogo`
  (`backend/internal/pessoas/service.go`).

## MODIFIED

- **`reservas/novo/+page.svelte`** — os dois `TextField` livres (Nome, Contato) →
  `<PessoaPicker bind:name bind:phone bind:pessoaId />`. `phone` do picker mapeia para
  `contact` do payload (mesmo nome semântico, campo diferente no wire — precedente já existe:
  picker usa `phone`, `Agendamento` usa `phone`, `Reserva` usa `contact`).
- **`caixa/+page.svelte`** — form inline de encaixe walk-in (`wiNome`/`wiContato`) ganha o
  picker do mesmo jeito; `adicionarWalkIn()` passa a enviar `pessoaId` no payload de
  `createReserva(..., { walkIn: true })`.
- **`dividir/+page.svelte`** — os `TextField` livres de `leftName`/`leftContact` e
  `rightName`/`rightContact` (duas ocorrências, colunas Original/Nova) → dois `PessoaPicker`
  independentes (`leftPessoaId`/`rightPessoaId`, ambos `$state` inicializados com
  `found.pessoaId ?? ""` no `onMount`, mesmo padrão de `leftName = found.name`). `onConfirmar`
  passa a enviar `pessoaId` em `payload.left` e `payload.right`.
- **`requireCatalogo`** (`backend/internal/pessoas/service.go`) — de `roles.atendimento OU
  roles.membros` para `roles.atendimento OU roles.membros OU roles.almoco`.
- **`CreateReserva`** (`backend/internal/almoco/reserva_service.go`) — ganha o passo de
  validação de `pessoaId` dentro da transação existente que decrementa
  `meat_remaining`/`vegan_remaining` (BR-ALM-RSV-006), leitura antes de escrita.
- **`SplitReserva`** (`backend/internal/almoco/split_service.go`) — ganha a validação de
  `Left.PessoaID`/`Right.PessoaID` junto da leitura de `rSnap` (linha ~127, antes de qualquer
  escrita), e propaga `PessoaID` para `leftReserva`/`rightReserva` na montagem dos dois
  documentos (linhas ~324/~384).
- **`api.createReserva`** / **`api.splitReserva`** (`frontend/src/lib/api.ts`) — payloads
  aceitam `pessoaId?: string` (criação) e `left.pessoaId?`/`right.pessoaId?` (divisão).

## REMOVED

- Nenhuma. Mudança é estritamente aditiva/opcional — reservas e chamadas existentes sem
  `pessoaId` continuam funcionando (campo ausente ⇒ `""`, sem vínculo).
