import {
  EMULATOR_AUTH,
  EMULATOR_FIRESTORE,
  EMULATOR_API_KEY,
  PROJECT_ID,
  USERS,
  MANUAL_ADMIN,
} from "./users.ts";

async function getOrCreateAuthUser(
  email: string,
  password: string,
): Promise<string> {
  const signUpRes = await fetch(
    `${EMULATOR_AUTH}/identitytoolkit.googleapis.com/v1/accounts:signUp?key=${EMULATOR_API_KEY}`,
    {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ email, password, returnSecureToken: true }),
    },
  );
  const signUpData = await signUpRes.json();
  if (signUpData.localId) return signUpData.localId;

  const signInRes = await fetch(
    `${EMULATOR_AUTH}/identitytoolkit.googleapis.com/v1/accounts:signInWithPassword?key=${EMULATOR_API_KEY}`,
    {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ email, password, returnSecureToken: true }),
    },
  );
  const { localId } = await signInRes.json();
  return localId;
}

/**
 * Cria (ou reusa) uma conta provider `google.com` no Auth emulator via
 * `accounts:signInWithIdp`. O `sub` estável torna a operação idempotente:
 * o emulador chaveia a conta federada por (providerId, sub), então re-rodar
 * retorna o mesmo `localId`. É a única forma de ter uma conta que aparece no
 * popup do `signInWithPopup(GoogleAuthProvider)` que o app usa para login.
 */
async function getOrCreateGoogleUser(
  email: string,
  displayName: string,
  sub: string,
): Promise<string> {
  const claims = JSON.stringify({
    sub,
    email,
    email_verified: true,
    name: displayName,
  });
  const res = await fetch(
    `${EMULATOR_AUTH}/identitytoolkit.googleapis.com/v1/accounts:signInWithIdp?key=${EMULATOR_API_KEY}`,
    {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        postBody: `id_token=${claims}&providerId=google.com`,
        requestUri: "http://localhost",
        returnIdpCredential: true,
        returnSecureToken: true,
      }),
    },
  );
  const { localId } = await res.json();
  return localId;
}

// Espelha pessoas.FoldName (backend/internal/pessoas/service.go): trim +
// lowercase + accent-fold via NFD. Sem isto, o PessoaPicker do vínculo
// (Step 47) não encontraria as pessoas seedadas aqui por prefixo de nome.
// Exportada (af-passes-prescricoes, Passo 36) para os testes que seedam via
// seedPessoa (deliberadamente SEM nameFold, ver o docstring dela) e depois
// precisam achar a pessoa pelo PessoaPicker — sem isto, GET /pessoas?nome=
// devolve [] porque a busca do backend filtra por nameFold, não por name.
export function foldName(s: string): string {
  return s
    .trim()
    .toLowerCase()
    .normalize("NFD")
    .replace(/[\u0300-\u036f]/g, "");
}

// Prefixo estável dos ids de Pessoa criados por este seed — permite que os
// `clearAll`/`clearPessoas` dos outros arquivos e2e (membros, pessoas-merge,
// catalogo-pessoas, reservas) preservem as Pessoas dos fixture users ao
// limpar `pessoas` entre testes, em vez de apagar a coleção inteira e
// orfanizar `users/{uid}.pessoaId` de todo mundo (ver `clearNonFixturePessoas`).
export const FIXTURE_PESSOA_PREFIX = "pessoa-";

/**
 * P5 (catalogo-pessoas-autorizacao, D1): papéis não vivem mais em
 * `users/{uid}.roles` — vivem em `pessoas/{pessoaId}.roles`, e `users/{uid}`
 * só aponta pra lá via `pessoaId`. Semear os dois documentos, espelhando o
 * shape que `SyncUser` cria no bootstrap (`createdBy` autorreferente ao
 * `pessoaId`, ver `admin/service.go:127`) — não mais um PATCH único em
 * `users/{uid}.roles`.
 */
async function seedPessoaEUsuario(
  uid: string,
  email: string,
  displayName: string,
  roles: Record<string, string>,
) {
  const now = new Date().toISOString();
  const pessoaId = `${FIXTURE_PESSOA_PREFIX}${uid}`;
  const rolesFields = Object.fromEntries(
    Object.entries(roles).map(([k, v]) => [k, { stringValue: v }]),
  );

  await fetch(
    `${EMULATOR_FIRESTORE}/v1/projects/${PROJECT_ID}/databases/(default)/documents/pessoas/${pessoaId}`,
    {
      method: "PATCH",
      // 'Bearer owner' bypassa as security rules no emulator (equivale ao Admin SDK)
      headers: {
        "Content-Type": "application/json",
        Authorization: "Bearer owner",
      },
      body: JSON.stringify({
        fields: {
          name: { stringValue: displayName },
          nameFold: { stringValue: foldName(displayName) },
          contact: { stringValue: "" },
          phoneKey: { stringValue: "" },
          nicknames: { arrayValue: {} },
          uids: { arrayValue: { values: [{ stringValue: uid }] } },
          roles: { mapValue: { fields: rolesFields } },
          createdAt: { timestampValue: now },
          createdBy: { stringValue: pessoaId },
          updatedAt: { timestampValue: now },
          mergedInto: { stringValue: "" },
          mergedAt: { nullValue: null },
        },
      }),
    },
  );

  await fetch(
    `${EMULATOR_FIRESTORE}/v1/projects/${PROJECT_ID}/databases/(default)/documents/users/${uid}`,
    {
      method: "PATCH",
      headers: {
        "Content-Type": "application/json",
        Authorization: "Bearer owner",
      },
      body: JSON.stringify({
        fields: {
          uid: { stringValue: uid },
          displayName: { stringValue: displayName },
          email: { stringValue: email },
          photoURL: { stringValue: "" },
          pessoaId: { stringValue: pessoaId },
          createdAt: { timestampValue: now },
          lastLoginAt: { timestampValue: now },
        },
      }),
    },
  );

  return pessoaId;
}

// Roda uma vez antes de todos os testes (sem browser).
// Cria/confirma usuários de teste no Auth emulator e semeia Firestore.
export default async function globalSetup() {
  for (const user of USERS) {
    const uid = await getOrCreateAuthUser(user.email, user.password);
    await seedPessoaEUsuario(
      uid,
      user.email,
      user.displayName,
      user.firestoreRoles,
    );
  }

  // Conta Google de conveniência para teste manual no browser (ver MANUAL_ADMIN).
  // Não é usada por nenhum teste — só deixa um login admin pronto após o e2e.
  const adminUid = await getOrCreateGoogleUser(
    MANUAL_ADMIN.email,
    MANUAL_ADMIN.displayName,
    MANUAL_ADMIN.googleSub,
  );
  await seedPessoaEUsuario(
    adminUid,
    MANUAL_ADMIN.email,
    MANUAL_ADMIN.displayName,
    MANUAL_ADMIN.firestoreRoles,
  );
}

/**
 * Limpa a coleção `pessoas` preservando os documentos dos fixture users
 * (id `pessoa-{uid}`, ver `FIXTURE_PESSOA_PREFIX`). Usado pelos `clearAll`
 * de `membros.test.ts`, `pessoas-merge.test.ts`, `catalogo-pessoas.test.ts`
 * e `reservas.test.ts` no lugar de um `clearCollection(PESSOAS_URL)` cego —
 * apagar a coleção inteira orfaniza `users/{uid}.pessoaId` de TODOS os
 * fixture users (não só o role do teste corrente), travando a matriz de
 * acesso de qualquer teste que rode depois em "carregando" pra sempre (D9:
 * o listener encadeado nunca resolve um `pessoas/{pessoaId}` que não
 * existe). As Pessoas que o próprio teste cria (ids gerados pelo Firestore,
 * sem esse prefixo) continuam limpas normalmente — inclusive para os testes
 * que fazem contagem exata (`catalogo-pessoas.test.ts`'s `countPessoas`).
 */
/**
 * seedPessoa grava uma Pessoa direto no emulador (P11, vínculo obrigatório
 * no Almoço) — o único jeito de semear uma reserva pós-P11 é apontar para
 * uma Pessoa real, já que o backend valida existência na mesma transação.
 * O documento carrega SÓ name/contact — é tudo que `pessoaIdentity` lê no
 * backend e que `api.getPessoa` devolve ao SPA. nameFold/phoneKey ficam de
 * fora de propósito: nenhum seed de e2e exercita busca por nome, e
 * canonizar à mão aqui criaria uma segunda implementação da recanonização
 * da P9, que divergiria em silêncio.
 *
 * Helper EXPORTADO, nunca ação do próprio globalSetup (R1-N5) — cada arquivo
 * de teste semeia a sua Pessoa no PRÓPRIO beforeAll, depois de qualquer
 * clearNonFixturePessoas daquele arquivo (seis arquivos chamam
 * clearNonFixturePessoas no beforeAll deles; uma Pessoa semeada uma vez no
 * globalSetup seria apagada no meio da execução). Seguro porque
 * playwright.config.ts fixa workers:1 + fullyParallel:false — os arquivos
 * rodam em série, um clear de arquivo posterior nunca alcança um arquivo já
 * concluído.
 *
 * Ids semeados NUNCA começam com "pessoa-" (FIXTURE_PESSOA_PREFIX) — usar
 * "e2e-pessoa-<slug>". clearNonFixturePessoas os limpa; uma Pessoa de
 * fixture mutada permanece mutada pelo resto da execução (retries:0, sem
 * re-seed entre arquivos).
 */
export async function seedPessoa(
  id: string,
  name: string,
  contact: string,
): Promise<void> {
  await fetch(
    `${EMULATOR_FIRESTORE}/v1/projects/${PROJECT_ID}/databases/(default)/documents/pessoas/${id}`,
    {
      method: "PATCH",
      // 'Bearer owner' bypassa as security rules no emulator (equivale ao Admin SDK)
      headers: {
        "Content-Type": "application/json",
        Authorization: "Bearer owner",
      },
      body: JSON.stringify({
        fields: {
          name: { stringValue: name },
          contact: { stringValue: contact },
        },
      }),
    },
  );
}

export async function clearNonFixturePessoas(
  pessoasUrl: string,
): Promise<void> {
  const list = await fetch(pessoasUrl, {
    headers: { Authorization: "Bearer owner" },
  });
  if (!list.ok) return; // coleção ainda não existe → nada a limpar
  const { documents } = (await list.json()) as {
    documents?: Array<{ name: string }>;
  };
  for (const doc of documents ?? []) {
    const id = doc.name.split("/").pop() ?? "";
    if (id.startsWith(FIXTURE_PESSOA_PREFIX)) continue;
    await fetch(`${EMULATOR_FIRESTORE}/v1/${doc.name}`, {
      method: "DELETE",
      headers: { Authorization: "Bearer owner" },
    });
  }
}
