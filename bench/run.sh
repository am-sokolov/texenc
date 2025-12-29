#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
UPSTREAM_ROOT="${UPSTREAM_ROOT:-"$ROOT/.."}"

if [[ ! -d "$UPSTREAM_ROOT/crnlib" ]]; then
  echo "error: expected upstream crunch checkout at \$UPSTREAM_ROOT=$UPSTREAM_ROOT (missing crnlib/)" >&2
  exit 2
fi

mkdir -p "$ROOT/bench/bin"

CPP_OUT="$ROOT/bench/bin/bench_cpp"
GO_OUT="$ROOT/bench/bin/bench_go"

CXX="${CXX:-clang++}"
CXXFLAGS="${CXXFLAGS:--O3 -DNDEBUG -std=c++17 -Wno-gnu-inline-cpp-without-extern -Wno-unused-value}"

"$CXX" $CXXFLAGS \
  -I"$UPSTREAM_ROOT/crnlib" \
  -I"$UPSTREAM_ROOT/inc" \
  "$ROOT/bench/cpp/bench_bc3_bc5.cpp" \
  "$UPSTREAM_ROOT/crnlib/crn_hash.cpp" \
  "$UPSTREAM_ROOT/crnlib/crn_dxt.cpp" \
  "$UPSTREAM_ROOT/crnlib/crn_ryg_dxt.cpp" \
  "$UPSTREAM_ROOT/crnlib/crn_dxt_fast.cpp" \
  -o "$CPP_OUT"

GO_BIN="${GO_BIN:-go}"
if [[ -n "${GOROOT:-}" && -x "${GOROOT}/bin/go" ]]; then
  GO_BIN="${GOROOT}/bin/go"
fi

"$GO_BIN" build -o "$GO_OUT" "$ROOT/cmd/benchcmp"

echo "== C++ (upstream) =="
"$CPP_OUT" "$@"

echo "== Go =="
"$GO_OUT" "$@"
