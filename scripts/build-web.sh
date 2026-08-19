#!/usr/bin/env bash
# Builds the fully static, serverless web deployment.
#
# The public site runs the REAL simulation engine compiled to WebAssembly, in
# the visitor's browser. There is no backend: nothing to pay for per run,
# nothing to rate-limit server-side, and no way for a visitor to spend anyone
# else's CPU but their own.
#
# Produces pkg/visualization/dist/, which Vercel serves as static files.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$root"

pub="pkg/visualization/public"

echo "==> Go toolchain: $(go version)"

echo "==> [1/4] Compiling the engine to WebAssembly"
GOOS=js GOARCH=wasm go build -ldflags '-s -w' -o "$pub/main.wasm" ./cmd/wasm
ls -la "$pub/main.wasm" | awk '{printf "    main.wasm %.1f MB\n", $5/1048576}'

echo "==> [2/4] Copying the Go WASM loader"
# wasm_exec.js must come from the SAME Go version that produced main.wasm:
# the JS shim and the runtime's syscall ABI are versioned together, and a
# mismatched pair fails at instantiation with an opaque error.
found=""
for candidate in "$(go env GOROOT)/lib/wasm/wasm_exec.js" "$(go env GOROOT)/misc/wasm/wasm_exec.js"; do
  if [ -f "$candidate" ]; then found="$candidate"; break; fi
done
if [ -z "$found" ]; then
  echo "ERROR: wasm_exec.js not found in GOROOT ($(go env GOROOT))" >&2
  exit 1
fi
cp "$found" "$pub/wasm_exec.js"
echo "    from $found"

echo "==> [3/4] Generating sample runs for a populated History"
go run ./cmd/gensamples --out "$pub/sample-runs.json"

echo "==> [4/4] Building the frontend (WASM backend)"
cd pkg/visualization
VITE_BACKEND=wasm npm run build

# public/trace.json is a local debugging dump for the standalone explorer
# workflow. The static build reaches traces through the WASM engine instead,
# so shipping several megabytes of it to every visitor buys nothing.
rm -f dist/trace.json

echo
echo "Static site ready: pkg/visualization/dist"
du -sh dist | awk '{print "    total " $1}'
