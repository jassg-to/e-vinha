#!/usr/bin/env node
// no-planilhas.mjs — gate de pre-commit contra planilha de dado pessoal real.
// Spec: specs/archive/2026-09-05-importacao-dados-reais-2026/Architect.md §D9
//
// `gitleaks` caça segredo por assinatura (chave, token) em texto. Nome, telefone
// e endereço não têm assinatura, e .xlsx é um ZIP binário cujas células o
// scanner nem lê como texto — uma planilha com 300 pessoas passa pelo
// pre-commit VERDE debaixo do gitleaks. Este script é a camada que falta.
//
// Dois modos, invocados como dois comandos separados do lefthook (não um só —
// ver Architect.md §D9, R1-B6):
//
//   --extensao <arquivos...>  recusa qualquer arquivo cuja EXTENSÃO seja de
//                             planilha, em qualquer caminho do repositório.
//                             Filtrado pelo `glob` do lefthook antes de chegar
//                             aqui — cobre o vetor "planilha esquecida fora da
//                             pasta certa".
//
//   --area <arquivos...>      recusa QUALQUER arquivo cujo caminho contenha um
//                             segmento `dados-reais/`, em qualquer profundidade
//                             e QUALQUER extensão — inclusive .md, .json,
//                             credencial. Roda SEM glob no lefthook, de
//                             propósito: um relatório .md ou uma credencial
//                             .json sob dados-reais/ não bate no glob de
//                             planilha e escaparia do modo --extensao.
//
// Sai com código 2 em qualquer recusa (convenção dos hooks .mjs do repo,
// ver .claude/hooks/emulator-guard.mjs); 0 quando nada dos staged casa.

const SHEET_EXT = /\.(xlsx|xlsm|xls|xlsb|csv|tsv|ods|numbers)$/i;

function segments(path) {
  return path.split(/[\\/]+/);
}

function main() {
  const args = process.argv.slice(2);
  const modo = args[0];
  const arquivos = args.slice(1).filter(Boolean);

  if (modo !== '--extensao' && modo !== '--area') {
    console.error(
      `no-planilhas.mjs: modo desconhecido "${modo ?? ''}" — use --extensao ou --area.`
    );
    process.exit(2);
  }

  if (arquivos.length === 0) {
    process.exit(0);
  }

  let recusados;
  let motivo;

  if (modo === '--extensao') {
    recusados = arquivos.filter((f) => SHEET_EXT.test(f));
    motivo = 'têm extensão de planilha';
  } else {
    recusados = arquivos.filter((f) => segments(f).includes('dados-reais'));
    motivo = 'estão dentro de uma pasta "dados-reais/"';
  }

  if (recusados.length === 0) {
    process.exit(0);
  }

  console.log(`⛔ no-planilhas.mjs (--${modo.slice(2)}): commit recusado.

Os arquivos abaixo ${motivo} — área reservada a dado pessoal real (nome,
telefone, endereço de gente de verdade), que nunca deve ser versionado:

${recusados.map((f) => `  - ${f}`).join('\n')}

Por que este gate existe: o "gitleaks" caça segredo por assinatura (chave,
token) em texto — nome e telefone não têm assinatura, e ".xlsx" é um ZIP
binário cujas células o scanner nem lê como texto. Uma planilha com 300
pessoas passaria pelo pre-commit verde debaixo dele.

Se algum destes arquivos precisa mesmo existir no repositório, ele é exceção
NOMEADA no .gitignore e neste script, com justificativa escrita — nunca
afrouxamento do padrão. Ver specs/archive/2026-09-05-importacao-dados-reais-2026/Architect.md §D9.`);
  process.exit(2);
}

main();
