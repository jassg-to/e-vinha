import { expect, type Locator, type Page } from "@playwright/test";
import { EMULATOR_FIRESTORE, PROJECT_ID } from "./users.ts";
import { foldName } from "./global-setup.ts";

/**
 * Helper Playwright da omnibar do PessoaPicker (telefone-padrao-busca-final,
 * D6). Concentra a interação — os ~17 smokes que preenchiam os campos
 * Nome/Telefone do picker antigo passam a usar estas funções, em vez de cada
 * um reimplementar a omnibar (R7).
 *
 * A omnibar tem dois modos:
 *  - BUSCA: uma caixa (rótulo "Buscar pessoa por nome ou telefone"), com a lista
 *    de sugestões (`role=option`) e o botão "Criar pessoa";
 *  - CRIAÇÃO (depois de "Criar pessoa"): campos Nome e "Telefone ou usuário do
 *    WhatsApp" pré-preenchidos, com os botões "Criar" e "Voltar à busca".
 *
 * `escopo` é a Page inteira ou o Locator (form, coluna) que contém o picker;
 * `indice` desambigua quando o escopo tem mais de um picker.
 */
export type Escopo = Page | Locator;

export const ROTULO_BUSCA = "Buscar pessoa por nome ou telefone";
export const ROTULO_NOME_CRIACAO = "Nome";
export const ROTULO_CONTATO_CRIACAO = "Telefone ou usuário do WhatsApp";

/** O contêiner do picker (`.pessoa-picker`), o `indice`-ésimo do escopo. */
export function picker(escopo: Escopo, indice = 0): Locator {
  return escopo.locator(".pessoa-picker").nth(indice);
}

/** A caixa única do modo busca. */
export function caixaDeBusca(escopo: Escopo, indice = 0): Locator {
  return picker(escopo, indice).locator('input[type="text"]').first();
}

/**
 * Digita na caixa de busca e devolve o picker. A busca é debounced (250 ms) e
 * não dispara com < 2 letras ou < 4 dígitos; quem chama espera pelas sugestões
 * (`sugestao`) ou pelo estado vazio.
 */
export async function buscarNoPicker(
  escopo: Escopo,
  texto: string,
  indice = 0,
): Promise<Locator> {
  const caixa = caixaDeBusca(escopo, indice);
  await caixa.fill(texto);
  return picker(escopo, indice);
}

/** A sugestão (role=option) de uma Pessoa, por nome (texto ou RegExp). */
export function sugestao(
  escopo: Escopo,
  nome: string | RegExp,
  indice = 0,
): Locator {
  return picker(escopo, indice).getByRole("option", {
    name: typeof nome === "string" ? new RegExp(escapar(nome)) : nome,
  });
}

/**
 * Clica na sugestão e espera o vínculo ("Vinculado ao catálogo") no picker.
 * Falha se a sugestão não aparecer (a busca não achou a Pessoa).
 */
export async function selecionarSugestao(
  escopo: Escopo,
  nome: string | RegExp,
  indice = 0,
): Promise<void> {
  const opcao = sugestao(escopo, nome, indice);
  await expect(opcao).toBeVisible({ timeout: 10_000 });
  await opcao.click();
  await expect(
    picker(escopo, indice).getByText("Vinculado ao catálogo"),
  ).toBeVisible();
}

/**
 * Cria uma Pessoa pela omnibar: digita o nome, "Criar pessoa", preenche o
 * Contato (opcional) e confirma em "Criar"; espera "Vinculado ao catálogo".
 * O Contato digitado pode estar em qualquer formato — o backend normaliza.
 */
export async function criarPessoaNoPicker(
  escopo: Escopo,
  dados: { nome: string; contato?: string },
  indice = 0,
  opcoes: { esperarVinculo?: boolean } = {},
): Promise<void> {
  const p = picker(escopo, indice);
  await buscarNoPicker(escopo, dados.nome, indice);
  await p.getByRole("button", { name: "Criar pessoa" }).click();
  if (dados.contato !== undefined && dados.contato !== "") {
    const contato = p.getByLabel(ROTULO_CONTATO_CRIACAO);
    await contato.fill(dados.contato);
    await contato.blur(); // o blur mostra a forma formatada
  }
  await p.getByRole("button", { name: "Criar", exact: true }).click();
  // Alguns consumidores (VinculoPessoaControl) fecham o picker ao vincular:
  // para eles `esperarVinculo: false` e a asserção fica por conta do teste.
  if (opcoes.esperarVinculo !== false) {
    await expect(p.getByText("Vinculado ao catálogo")).toBeVisible();
  }
}

function escapar(s: string): string {
  return s.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
}

/**
 * Semeia uma Pessoa que a BUSCA do picker consegue achar. `seedPessoa`
 * (global-setup) grava só `name` e `contact`, então a Pessoa fica invisível à
 * busca do servidor (que consulta `nameFold`, `phoneKey`, `phoneKeyRev` e
 * `usernameKey`) — R1-B3. Aqui as chaves derivadas vão explícitas.
 *
 * `contact` deve vir em E.164 (ex.: "+14165557391"); o id NÃO pode começar com
 * "pessoa-" (FIXTURE_PESSOA_PREFIX): `clearNonFixturePessoas` precisa limpá-la.
 */
export async function seedPessoaBuscavel(
  id: string,
  name: string,
  contact: string,
): Promise<void> {
  const digitos = contact.replace(/\D/g, "");
  const phoneKey = contact.startsWith("+") ? contact : "";
  const phoneKeyRev = phoneKey ? digitos.split("").reverse().join("") : "";
  const res = await fetch(
    `${EMULATOR_FIRESTORE}/v1/projects/${PROJECT_ID}/databases/(default)/documents/pessoas/${id}`,
    {
      method: "PATCH",
      headers: {
        "Content-Type": "application/json",
        Authorization: "Bearer owner",
      },
      body: JSON.stringify({
        fields: {
          name: { stringValue: name },
          nameFold: { stringValue: foldName(name) },
          contact: { stringValue: contact },
          phoneKey: { stringValue: phoneKey },
          phoneKeyRev: { stringValue: phoneKeyRev },
          usernameKey: { stringValue: "" },
          mergedInto: { stringValue: "" },
        },
      }),
    },
  );
  if (!res.ok) {
    throw new Error(`seedPessoaBuscavel(${id}): HTTP ${res.status}`);
  }
}
