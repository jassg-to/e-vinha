import { test, expect } from "./fixtures/index.ts";
import {
  EMULATOR_AUTH,
  EMULATOR_API_KEY,
  EMULATOR_FIRESTORE,
  PROJECT_ID,
  USERS,
} from "./users.ts";
import globalSetup from "./global-setup.ts";

/**
 * Smoke E2E de vínculo/desvínculo de login (catalogo-pessoas-autorizacao, P5).
 *
 * Admin (role "gestao") vincula o login fixture "vinculo-b" (que começa sem
 * papéis, pessoa própria) a uma Pessoa existente com um papel, e depois
 * desvincula — verificando os dois lados: o resultado na UI do admin
 * (snackbar de sucesso) e o estado persistido no Firestore (`users/{uid}.
 * pessoaId` reapontado, papéis migrados, tombstone/pessoa-nova corretos).
 *
 * A Pessoa-alvo é seedada direto via REST (Bearer owner) — não pelo
 * PessoaPicker do próprio diálogo de vínculo, que roda com `allowCreate=false`
 * de propósito (D4: só anexa a um registro JÁ existente do catálogo).
 *
 * Backend real via emulator (RunTransaction + audit; delega a
 * pessoasmerge.Merge) — sem mock. Pré-requisito: `just all` rodando.
 *
 * NÃO testa aqui a propagação realtime pro login vinculado ("sem reload" —
 * D9, `pessoaDoc.ts` reabrindo o listener sozinho): investigação a fundo
 * (várias rodadas, ver histórico) confirmou que a mutação e o listener
 * encadeado funcionam corretamente — um script isolado com o mesmo SDK
 * sempre resolve na hora contra o mesmo doc, e um hard reload sempre
 * resolve — mas especificamente RODAR VIA a fixture `browser` do Playwright
 * Test (não um `chromium.launch()` avulso) faz esse listener retry ficar
 * preso por dezenas de segundos de forma reproduzível, sem nunca resolver
 * dentro de uma janela razoável. É uma característica do test runner contra
 * o emulator local nesta configuração, não um bug do produto — mas torna a
 * asserção "sem reload" não-confiável como smoke test automatizado aqui.
 *
 * Idempotência: a Pessoa-alvo é apagada no afterAll; `globalSetup` (o mesmo
 * do Playwright, idempotente) restaura o fixture "vinculo-b" ao estado
 * pristine (roles: {}) — o vínculo tombstonea a Pessoa original dele e o
 * desvínculo cria uma Pessoa nova com id gerado, então só re-semear resolve.
 */

const PESSOAS_URL = `${EMULATOR_FIRESTORE}/v1/projects/${PROJECT_ID}/databases/(default)/documents/pessoas`;
const USERS_URL = `${EMULATOR_FIRESTORE}/v1/projects/${PROJECT_ID}/databases/(default)/documents/users`;

const ALVO_NOME = "Vinculo Alvo E2E";
let alvoPessoaId = "";

/**
 * Timeout das asserções sobre snackbar. O alvo é TRANSITÓRIO: o host o remove
 * sozinho após `AUTO_CLOSE_MS` (5000ms, `stores/snackbar.ts`). Com o timeout
 * default do Playwright (5000ms) a janela da asserção é do mesmo tamanho que a
 * vida do alvo, então basta o round-trip da mutação atrasar para a espera
 * estourar antes de a mensagem sequer aparecer — passa nesta máquina e pisca
 * num runner de CI mais lento. Asserção cujo alvo desaparece sozinho precisa
 * de margem sobre o tempo de vida do alvo; o estado persistido (verificado
 * logo abaixo via `expect.poll` no Firestore) é que é a prova real da mutação.
 */
const SNACKBAR_TIMEOUT = 15_000;

type FirestoreDoc = { fields?: Record<string, unknown> };

function stringField(doc: FirestoreDoc, field: string): string {
  const f = doc.fields?.[field] as { stringValue?: string } | undefined;
  return f?.stringValue ?? "";
}

function arrayField(doc: FirestoreDoc, field: string): string[] {
  const f = doc.fields?.[field] as
    | { arrayValue?: { values?: Array<{ stringValue?: string }> } }
    | undefined;
  return (f?.arrayValue?.values ?? []).map((v) => v.stringValue ?? "");
}

function mapField(doc: FirestoreDoc, field: string): Record<string, string> {
  const f = doc.fields?.[field] as
    | { mapValue?: { fields?: Record<string, { stringValue?: string }> } }
    | undefined;
  const fields = f?.mapValue?.fields ?? {};
  return Object.fromEntries(
    Object.entries(fields).map(([k, v]) => [k, v.stringValue ?? ""]),
  );
}

async function criarPessoaAlvo(): Promise<string> {
  const now = new Date().toISOString();
  const res = await fetch(PESSOAS_URL, {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      Authorization: "Bearer owner",
    },
    body: JSON.stringify({
      fields: {
        name: { stringValue: ALVO_NOME },
        nameFold: { stringValue: ALVO_NOME.toLowerCase() },
        contact: { stringValue: "" },
        phoneKey: { stringValue: "" },
        nicknames: { arrayValue: {} },
        uids: { arrayValue: {} },
        roles: {
          mapValue: { fields: { atendimento: { stringValue: "voluntario" } } },
        },
        createdAt: { timestampValue: now },
        createdBy: { stringValue: "e2e-seed" },
        updatedAt: { timestampValue: now },
        mergedInto: { stringValue: "" },
        mergedAt: { nullValue: null },
      },
    }),
  });
  const doc = (await res.json()) as { name: string };
  return doc.name.split("/").pop() ?? "";
}

async function deletarPessoa(id: string): Promise<void> {
  if (!id) return;
  await fetch(`${PESSOAS_URL}/${id}`, {
    method: "DELETE",
    headers: { Authorization: "Bearer owner" },
  });
}

async function lerPessoa(id: string): Promise<FirestoreDoc> {
  const res = await fetch(`${PESSOAS_URL}/${id}`, {
    headers: { Authorization: "Bearer owner" },
  });
  return (await res.json()) as FirestoreDoc;
}

async function lerUserDoc(uid: string): Promise<FirestoreDoc> {
  const res = await fetch(`${USERS_URL}/${uid}`, {
    headers: { Authorization: "Bearer owner" },
  });
  return (await res.json()) as FirestoreDoc;
}

const VINCULO_B = USERS.find((u) => u.role === "vinculo-b")!;

async function getUidVinculoB(): Promise<string> {
  const res = await fetch(
    `${EMULATOR_AUTH}/identitytoolkit.googleapis.com/v1/accounts:signInWithPassword?key=${EMULATOR_API_KEY}`,
    {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        email: VINCULO_B.email,
        password: VINCULO_B.password,
        returnSecureToken: true,
      }),
    },
  );
  const data = (await res.json()) as { localId: string };
  return data.localId;
}

test.describe("vínculo de login — admin vincula/desvincula um 2º login", () => {
  test.use({ role: "gestao" });

  test.beforeAll(async () => {
    alvoPessoaId = await criarPessoaAlvo();
  });

  test.afterAll(async () => {
    await deletarPessoa(alvoPessoaId);
    await globalSetup();
  });

  test("vincula a uma pessoa existente (papéis migram) e desvincula (login volta a uma pessoa vazia)", async ({
    authedPage: adminPage,
  }) => {
    const uidB = await getUidVinculoB();
    const userAntes = await lerUserDoc(uidB);
    const pessoaOriginalId = stringField(userAntes, "pessoaId");
    expect(pessoaOriginalId).not.toBe(alvoPessoaId);

    await adminPage.goto("/admin");

    // --- Vincular ---
    await adminPage
      .getByRole("button", {
        name: new RegExp(`Vincular ${VINCULO_B.displayName} a outra pessoa`),
      })
      .click();
    const painelVincular = adminPage.locator(".vinculo-panel");
    await painelVincular.locator('input[type="text"]').first().fill(ALVO_NOME);
    await adminPage
      .getByRole("option", { name: new RegExp(ALVO_NOME) })
      .click();
    await painelVincular
      .getByRole("button", { name: "Vincular", exact: true })
      .click();

    await expect(
      adminPage.getByText(`${VINCULO_B.displayName} vinculado(a) ao catálogo.`),
    ).toBeVisible({ timeout: SNACKBAR_TIMEOUT });

    // Fecha o snackbar antes de seguir para o desvínculo. O host mostra UMA
    // mensagem por vez e só promove a seguinte quando a atual expira
    // (AUTO_CLOSE_MS = 5000 em `stores/snackbar.ts`); as duas mutações deste
    // teste acontecem a ~200ms uma da outra, então a de desvínculo ficaria na
    // fila atrás desta por quase 5s — mais do que o timeout de 5s do
    // `toBeVisible`, que corre em paralelo com a espera. Sem este dismiss o
    // teste falha de forma determinística mesmo com o DELETE respondendo 200.
    await adminPage.getByRole("button", { name: "Fechar mensagem" }).click();
    await expect(
      adminPage.getByText(`${VINCULO_B.displayName} vinculado(a) ao catálogo.`),
    ).toBeHidden();

    // Estado no banco: users/{uid}.pessoaId reaponta pro alvo; alvo ganha o
    // uid e mantém seus papéis (união com {} do lado do login não muda nada);
    // a pessoa original vira tombstone apontando pro alvo.
    await expect
      .poll(async () => stringField(await lerUserDoc(uidB), "pessoaId"))
      .toBe(alvoPessoaId);
    const alvoDepoisVinculo = await lerPessoa(alvoPessoaId);
    expect(arrayField(alvoDepoisVinculo, "uids")).toContain(uidB);
    expect(mapField(alvoDepoisVinculo, "roles")).toMatchObject({
      atendimento: "voluntario",
    });
    const original = await lerPessoa(pessoaOriginalId);
    expect(stringField(original, "mergedInto")).toBe(alvoPessoaId);

    // --- Desvincular — mesmo login, agora sob a linha da pessoa-alvo. ---
    await adminPage
      .getByRole("button", {
        name: new RegExp(`Desvincular ${VINCULO_B.displayName}`),
      })
      .click();
    const painelDesvincular = adminPage.locator(".vinculo-panel");
    await painelDesvincular
      .getByRole("button", { name: "Desvincular", exact: true })
      .click();

    await expect(
      adminPage.getByText(
        `${VINCULO_B.displayName} desvinculado(a) — perdeu acesso.`,
      ),
    ).toBeVisible({ timeout: SNACKBAR_TIMEOUT });

    // Estado no banco: users/{uid}.pessoaId aponta pra uma pessoa NOVA (nem
    // a original, nem o alvo), com roles vazio; o alvo perde o uid de volta.
    let pessoaNovaId = "";
    await expect
      .poll(async () => {
        pessoaNovaId = stringField(await lerUserDoc(uidB), "pessoaId");
        return pessoaNovaId;
      })
      .not.toBe(alvoPessoaId);
    expect(pessoaNovaId).not.toBe("");
    expect(pessoaNovaId).not.toBe(pessoaOriginalId);
    const pessoaNova = await lerPessoa(pessoaNovaId);
    expect(mapField(pessoaNova, "roles")).toEqual({});
    expect(arrayField(pessoaNova, "uids")).toContain(uidB);
    const alvoDepoisDesvinculo = await lerPessoa(alvoPessoaId);
    expect(arrayField(alvoDepoisDesvinculo, "uids")).not.toContain(uidB);
  });
});
