#!/usr/bin/env bash
# Busca a imagem nova do GHCR e recria o app só se ela mudou.
# Roda pelo timer de usuário ygo-atualizar.timer (a cada 5 min). Log: journalctl --user -u ygo-atualizar
set -euo pipefail

cd "$HOME/ygo-deck-builder"

antes="$(docker compose images -q app 2>/dev/null || true)"
docker compose pull --quiet app
docker compose up -d app
depois="$(docker compose images -q app 2>/dev/null || true)"

if [ "$antes" != "$depois" ]; then
  echo "app atualizado: ${antes:-nenhuma} -> $depois"
  # Remove só as imagens antigas deste projeto que ficaram sem tag
  docker image prune -f --filter "label=org.opencontainers.image.source=https://github.com/RubensFsousa/ygo-deck-builder" >/dev/null
fi
