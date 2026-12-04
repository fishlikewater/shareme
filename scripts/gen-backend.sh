#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
PROJECT_DIR="$(dirname "$SCRIPT_DIR")"

GINCTL="github.com/longxi-go/ioc/adaptors/gin/cmd/ginctl@v0.3.1"

cd "$PROJECT_DIR/backend"

export GOTOOLCHAIN=auto
export GOTELEMETRY=off

echo "=== Generating ioc wiring for shareme/backend (desktop) ==="
go run "$GINCTL" generate --entry . --roots ./internal/...

echo "=== Generating ioc wiring for shareme/backend (agent) ==="
go run "$GINCTL" generate --entry ./cmd/shareme-agent --roots ./internal/...

echo "=== Generated files ==="
find . -name "zz_*.gen.go" -not -path "./build/*" | sort
