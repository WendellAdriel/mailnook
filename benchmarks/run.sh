#!/usr/bin/env bash
# Benchmarks Mailnook against Mailpit on this machine, three runs kept in
# results/, and redraws the cards in art/ and docs/public/benchmarks/ from
# each measurement's median. Needs Go and Linux, which reports each
# process's memory in /proc.
set -euo pipefail

mailpit_version=${MAILPIT_VERSION:-v1.35.1}
cd "$(dirname "$0")"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

case "$(uname -m)" in
  x86_64|amd64) arch=amd64 ;;
  aarch64|arm64) arch=arm64 ;;
  *) echo "No Mailpit build for $(uname -m)." >&2; exit 1 ;;
esac
curl -fsSL "https://github.com/axllent/mailpit/releases/download/$mailpit_version/mailpit-linux-$arch.tar.gz" | tar xz -C "$work" mailpit
(cd .. && CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X github.com/WendellAdriel/mailnook/internal/version.Version=$(git describe --tags --abbrev=0 2>/dev/null || echo v0.1.0)" -o "$work/mailnook" ./cmd/mailnook)

rm -rf results && mkdir results
for run in 1 2 3; do
  go run . run -mailnook "$work/mailnook" -mailpit "$work/mailpit" >"results/run-$run.json"
done
go run . chart 'results/run-*.json' ../art
cp ../art/throughput.svg ../art/delay.svg ../art/footprint.svg ../docs/public/benchmarks/
