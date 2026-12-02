#!/usr/bin/env bash
# Puts the real photos (made by fetch_photos.py) into the LOCAL docker-compose stand.
# Run from the Planeta_Qosshy folder in Git Bash:
#   python scripts/seed/fetch_photos.py /tmp/planeta-photos && bash scripts/seed/apply_photos.sh
#
# What changes: for each demo product that still shows its drawing (seed-NN.svg) —
#   clothes.image_url → /uploads/clothes/photo-NN.jpg, clothes.color → the colour on the photo.
# The drawings stay in the volume, so undo is one command:
#   docker compose exec -T postgres psql -U postgres -d planeta_qosshy -v ON_ERROR_STOP=1 < /tmp/planeta-photos/photos_undo.sql
set -euo pipefail
export MSYS_NO_PATHCONV=1   # Git Bash must not rewrite /app/... into C:/Program Files/Git/app/...
OUT="${1:-/tmp/planeta-photos}"

# 1. Photos into the uploads volume, unpacked BY THE APP USER inside the container (not
#    docker cp, which writes as root), so the admin panel can replace them later.
docker exec planeta_qosshy_api mkdir -p /app/uploads/clothes
tar -C "$OUT/images" -cf - . | docker exec -i planeta_qosshy_api tar -x -C /app/uploads/clothes

# 2. The products: one transaction (BEGIN … COMMIT inside photos.sql); on the first
#    error psql stops and nothing is changed.
docker compose exec -T postgres psql -U postgres -d planeta_qosshy -v ON_ERROR_STOP=1 -q < "$OUT/photos.sql"

docker compose exec -T postgres psql -U postgres -d planeta_qosshy -Atc \
  "SELECT 'photos: '||count(*) FILTER (WHERE image_url LIKE '/uploads/clothes/photo-%')||', drawings left: '||count(*) FILTER (WHERE image_url LIKE '/uploads/clothes/seed-%') FROM clothes"
