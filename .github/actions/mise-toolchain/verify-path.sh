#!/usr/bin/env bash
# verify-path.sh — falha fechada: o binário que o PATH resolve tem de ser o que o mise instalou.
# Spec: specs/archive/2026-08-26-mise-cicd/Architect.md §D4. Chamado por .github/actions/mise-toolchain/action.yml.
#
# O runner ubuntu-26.04 traz Go/Node/Java ambiente; se o PATH do mise não vencesse, o job
# passaria verde com a versão errada. Aqui isso vira vermelho.
#
# Entrada: env TOOLS (nomes de chave do mise.toml, separados por espaço). Vazia = falha.
# Nome sem mapeamento = falha: ferramenta nova na matriz obriga a estender o mapa abaixo.
set -euo pipefail

if [ -z "${TOOLS:-}" ]; then
  echo "erro: TOOLS vazia ou ausente; verificar zero ferramentas seria um verde vazio." >&2
  exit 1
fi

for tool in $TOOLS; do
  case "$tool" in
    go) bin=go ;;
    node) bin=node ;;
    java) bin=java ;;
    npm:firebase-tools) bin=firebase ;;
    *)
      echo "erro: ferramenta '$tool' sem mapeamento de binário; estenda o mapa em verify-path.sh." >&2
      exit 1
      ;;
  esac

  no_path=$(command -v "$bin" || true)
  do_mise=$(mise which "$bin" || true)
  if [ -z "$no_path" ] || [ -z "$do_mise" ]; then
    echo "erro: '$bin' não encontrado (PATH: '${no_path:-ausente}'; mise: '${do_mise:-ausente}')." >&2
    exit 1
  fi
  if [ "$(realpath "$no_path")" != "$(realpath "$do_mise")" ]; then
    echo "erro: '$bin' no PATH aponta para $no_path, mas o mise instalou em $do_mise." >&2
    exit 1
  fi
  echo "ok: $bin -> $do_mise"
done
