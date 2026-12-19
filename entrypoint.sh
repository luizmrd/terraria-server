#!/bin/sh
set -e

mkdir -p /worlds

if [ ! -f /worlds/TENTAREMOSV5.wld ]; then
  echo "Mundo TENTAREMOSV5.wld não encontrado em /worlds. Copiando seed inicial..."
  cp -n /seed-worlds/* /worlds/ 2>/dev/null || true
else
  echo "Mundo TENTAREMOSV5.wld encontrado em /worlds. Mantendo save existente."
fi

exec "$@"
