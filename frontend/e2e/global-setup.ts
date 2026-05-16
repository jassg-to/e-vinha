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

async function seedUserDoc(
  uid: string,
  email: string,
  displayName: string,
  roles: Record<string, string>,
) {
  const now = new Date().toISOString();
  const rolesFields = Object.fromEntries(
    Object.entries(roles).map(([k, v]) => [k, { stringValue: v }]),
  );
  await fetch(
    `${EMULATOR_FIRESTORE}/v1/projects/${PROJECT_ID}/databases/(default)/documents/users/${uid}`,
    {
      method: "PATCH",
      // 'Bearer owner' bypassa as security rules no emulator (equivale ao Admin SDK)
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
          roles: { mapValue: { fields: rolesFields } },
          createdAt: { timestampValue: now },
          lastLoginAt: { timestampValue: now },
        },
      }),
    },
  );
}

// Roda uma vez antes de todos os testes (sem browser).
// Cria/confirma usuários de teste no Auth emulator e semeia Firestore.
export default async function globalSetup() {
  for (const user of USERS) {
    const uid = await getOrCreateAuthUser(user.email, user.password);
    await seedUserDoc(uid, user.email, user.displayName, user.firestoreRoles);
  }

  // Conta Google de conveniência para teste manual no browser (ver MANUAL_ADMIN).
  // Não é usada por nenhum teste — só deixa um login admin pronto após o e2e.
  const adminUid = await getOrCreateGoogleUser(
    MANUAL_ADMIN.email,
    MANUAL_ADMIN.displayName,
    MANUAL_ADMIN.googleSub,
  );
  await seedUserDoc(
    adminUid,
    MANUAL_ADMIN.email,
    MANUAL_ADMIN.displayName,
    MANUAL_ADMIN.firestoreRoles,
  );
}
