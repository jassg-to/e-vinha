# Estado de maturidade — sem usuários reais

O e-vinha está em estágio embrionário e **não tem usuários reais** em nenhum ambiente (prod/staging/dev). Estado verificado em 2026-05-27.

**Por quê importa:** muda a postura de engenharia pra mudanças no modelo de dados. Não exige migração de produção, backfill idempotente, backup prévio, janela de transição, nem tolerância a formato misto. Dados de dev/emulator podem ser apagados e recriados (re-seed) livremente.

**Como aplicar:** ao planejar mudanças de schema/modelo em Firestore, propor reset + re-seed no formato novo em vez de script de migração. **Reavaliar este arquivo quando o projeto ganhar usuários reais** (go-live para o JASSG) — nesse momento, virar L-NNN em [`specs/STATE.md`](../../specs/STATE.md) e deletar este arquivo.

Relacionado: [[baseline]].
