#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/../.." && pwd)"

cd "${REPO_ROOT}"

if [[ -z "${GJANGO_PYTHON:-}" && -x "${REPO_ROOT}/python/.venv/bin/python" ]]; then
  export GJANGO_PYTHON="${REPO_ROOT}/python/.venv/bin/python"
fi

# Step 1: Extract SchemaIR JSON from Django 5.2 project models.
go run ./cmd/gjango extract \
  --settings bookstore_proj.settings \
  --pythonpath "${SCRIPT_DIR}/django_app" \
  --apps catalog \
  --generated-at "2026-01-01T00:00:00Z" \
  -o "${SCRIPT_DIR}/schema.ir.json"

# Step 2: Generate Go ORM model package from SchemaIR JSON.
go run ./cmd/gjango generate \
  --ir "${SCRIPT_DIR}/schema.ir.json" \
  --out "${SCRIPT_DIR}/go_app/models" \
  --single-package \
  --package models
