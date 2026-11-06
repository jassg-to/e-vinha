import path from "node:path";

export type Role =
  | "sem-role"
  | "almoco"
  | "gestao"
  | "gestao-secretario"
  | "atendimento"
  | "atendente"
  | "membros-voluntario"
  | "membros-secretario"
  | "vinculo-b"
  | "sessao-viva";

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
    // "voluntario" é o único valor de vocabulário do módulo almoco — sem
    // subdivisão (BR-ACL-005). "trabalhador" era lixo fora do vocabulário que
    // passava despercebido porque os gates de hoje só testam presença da
    // chave (R2-N17, Step 46).
    firestoreRoles: { almoco: "voluntario" },
  },
  {
    role: "gestao",
    email: "gestao@e2e.test",
    password: "e2e-password-123",
    displayName: "Teste Gestão",
    firestoreRoles: { gestao: "admin", almoco: "voluntario" },
  },
  {
    role: "gestao-secretario",
    email: "gestao-secretario@e2e.test",
    password: "e2e-password-123",
    displayName: "Teste Gestão Secretário",
    // catalogo-pessoas-merge: ator que PODE concluir consolidação de Membro
    // (roles.gestao + roles.membros=="secretario"). O user "gestao" acima já
    // cobre o caminho de bloqueio (só-gestao, sem roles.membros) — sem seed
    // novo para esse caso (R1-W10).
    firestoreRoles: { gestao: "admin", membros: "secretario" },
  },
  {
    role: "atendimento",
    email: "atendimento@e2e.test",
    password: "e2e-password-123",
    displayName: "Teste Atendimento",
    firestoreRoles: { atendimento: "voluntario" },
  },
  {
    role: "atendente",
    email: "atendente@e2e.test",
    password: "e2e-password-123",
    displayName: "Teste Atendente",
    // af-agendamentos-atendente (#8b): dona da trava em af-atendente.test.ts.
    // Valor próprio no union Role — reusar "atendimento" colidiria com a
    // voluntária semeada acima (authFile chaveia storage-state por role).
    // "atendente" já é vocabulário vivo no arquivo (ver MANUAL_ADMIN).
    firestoreRoles: { atendimento: "atendente" },
  },
  {
    role: "membros-voluntario",
    email: "membros-voluntario@e2e.test",
    password: "e2e-password-123",
    displayName: "Teste Membros Voluntário",
    firestoreRoles: { membros: "voluntario" },
  },
  {
    role: "membros-secretario",
    email: "membros-secretario@e2e.test",
    password: "e2e-password-123",
    displayName: "Teste Membros Secretário",
    firestoreRoles: { membros: "secretario" },
  },
  {
    role: "vinculo-b",
    email: "vinculo-b@e2e.test",
    password: "e2e-password-123",
    displayName: "Teste Vínculo B",
    // Dedicado a e2e/vinculo.test.ts (Step 47) — precisa começar sem papéis
    // (pendente/"/espera") e é vinculado/desvinculado pelo teste, que
    // TOMBSTONEIA a pessoa original e reaponta o uid pra outra. Usar um
    // fixture role já usado por outro arquivo mutaria estado compartilhado
    // entre arquivos e2e (workers: 1, mas cada `npx playwright test` roda
    // todos os arquivos na mesma sessão do emulador).
    firestoreRoles: {},
  },
  {
    role: "sessao-viva",
    email: "sessao-viva@e2e.test",
    password: "e2e-password-123",
    displayName: "Teste Sessao Viva",
    // Dedicado a e2e/pessoas-merge.test.ts (Step 37/R2-W2) — a própria Pessoa
    // deste login é a DUPLICATA de um cenário de mesclagem-com-sessão-aberta.
    // Precisa de um papel próprio, descartável: reusar "vinculo-b" mesclaria
    // estado que vinculo.test.ts já gerencia com seu próprio afterAll,
    // acoplando dois arquivos e2e por ordem de execução. mergedInto tombstona
    // esta Pessoa pelo resto do run — global-setup.ts NÃO re-semeia entre
    // arquivos, então este role não pode ser reusado por nenhum outro teste.
    firestoreRoles: { almoco: "voluntario" },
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
    almoco: "voluntario",
    atendimento: "atendente",
    membros: "secretario",
  },
} as const;
