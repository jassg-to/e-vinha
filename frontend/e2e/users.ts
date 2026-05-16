import path from "node:path";

export type Role = "sem-role" | "almoco" | "gestao";

export const EMULATOR_AUTH = "http://localhost:9099";
export const EMULATOR_FIRESTORE = "http://localhost:8080";
export const PROJECT_ID = "test-evinha";
export const EMULATOR_API_KEY = "emulator-api-key";

export type UserSpec = {
  role: Role;
  email: string;
  password: string;
  displayName: string;
  firestoreRoles: Record<string, string>;
};

export const USERS: UserSpec[] = [
  {
    role: "sem-role",
    email: "sem-role@e2e.test",
    password: "e2e-password-123",
    displayName: "Teste Sem Role",
    firestoreRoles: {},
  },
  {
    role: "almoco",
    email: "almoco@e2e.test",
    password: "e2e-password-123",
    displayName: "Teste Almoço",
    firestoreRoles: { almoco: "trabalhador" },
  },
  {
    role: "gestao",
    email: "gestao@e2e.test",
    password: "e2e-password-123",
    displayName: "Teste Gestão",
    firestoreRoles: { gestao: "admin", almoco: "admin" },
  },
];

export const authFile = (role: Role) =>
  path.join("e2e", ".auth", `${role}.json`);

/**
 * Conta de conveniência para teste manual no browser — NÃO usada por nenhum teste.
 *
 * Os USERS acima são provider `password`: servem só ao harness (`__testSignIn`),
 * que faz `signInWithEmailAndPassword`. O login real do app é via Google OAuth
 * (`signInWithPopup` + `GoogleAuthProvider`), então nenhuma conta `password`
 * aparece no seletor de contas do emulador. Esta conta é provider `google.com`
 * (criada via `accounts:signInWithIdp`), portanto aparece no popup "Entrar com
 * Google" — e o `globalSetup` já semeia o doc Firestore com todos os papéis.
 *
 * `googleSub` é estável: o emulador chaveia contas federadas por (provider, sub),
 * então re-rodar o `globalSetup` reusa o mesmo uid (idempotente) e o doc semeado
 * continua casando. Como o doc passa a existir com papéis, logins seguintes caem
 * no ramo "returning user" do `SyncUser` (preserva papéis) — não zera mais.
 */
export const MANUAL_ADMIN = {
  email: "adm@in",
  displayName: "Admin Teste (manual)",
  googleSub: "e2e-admin-stable-uid",
  firestoreRoles: {
    gestao: "admin",
    almoco: "admin",
    atendimento: "atendente",
  },
} as const;
