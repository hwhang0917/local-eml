#!/bin/sh
# Builds the in-browser demo (local-eml inside unkernel) into demo/unkernel/out/.
# Needs Go, Node (npm), python3 (with venv) and zip; Pillow is installed into out/venv. Run from anywhere:
#   sh demo/unkernel/build.sh && node demo/unkernel/out/site/serve.mjs
# then open http://127.0.0.1:8080/demo/ in a Chromium-based browser.
set -eu
HERE=$(cd "$(dirname "$0")" && pwd)
ROOT=$(cd "$HERE/../.." && pwd)
OUT="$HERE/out"
UNKERNEL_VERSION=${UNKERNEL_VERSION:-0.3.0-261202-b033dc7}
VERSION=$(tr -d '[:space:]' < "$ROOT/VERSION")
# Settings → About shows the commit and build date. Pages restores an unchanged
# demo from its cache, so a cached build keeps the commit it was built from.
COMMIT=${GITHUB_SHA:-$(git -C "$ROOT" rev-parse HEAD 2>/dev/null || true)}
BUILD_DATE=$(date -u +%Y-%m-%dT%H:%M:%SZ)

rm -rf "$OUT" && mkdir -p "$OUT/bin" "$OUT/site/demo" "$OUT/site/app/unkernel" "$OUT/seed"

echo "== web UI"
(cd "$ROOT/web" && npm ci --silent && npx vite build >/dev/null)
git -C "$ROOT" checkout -- web/dist/.gitkeep 2>/dev/null || true

echo "== binaries (arm64 for the guest, native for seeding)"
(cd "$ROOT" && CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath \
  -ldflags "-s -w -X main.version=$VERSION -X main.commit=$COMMIT -X main.buildDate=$BUILD_DATE" -o "$OUT/bin/local-eml-arm64" ./cmd/local-eml)
(cd "$ROOT" && CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o "$OUT/bin/local-eml-native" ./cmd/local-eml)

echo "== unkernel $UNKERNEL_VERSION"
(cd "$OUT" && npm init -y >/dev/null && npm i --silent "unkernel@$UNKERNEL_VERSION")
cp -r "$OUT/node_modules/unkernel/dist" "$OUT/site/demo/unkernel"
# unkernel's licenses travel with it: the kernel is GPL-2.0, the SDK MIT, and
# THIRD-PARTY.md lists what the kernel bundle carries (Linux, BusyBox).
cp "$OUT/node_modules/unkernel/LICENSE" "$OUT/node_modules/unkernel/LICENSE-MIT" \
  "$OUT/node_modules/unkernel/THIRD-PARTY.md" "$OUT/site/demo/unkernel/"
# Only the browser entry is used: drop the Node/CLI entries, type files and
# the guest GPU renderers (loaded only when a guest program uses GL/Vulkan).
(cd "$OUT/site/demo/unkernel" && rm -f cli.mjs node.mjs ./*.d.mts _chunks/*.d.mts _chunks/node.mjs \
  _chunks/cli-imports.mjs virgl.mjs virgl.wasm kwvk-naga.wasm)

# seed HOMELABEL MAXSIZE: generate the fictional mailbox, import it natively,
# tag it, and tar the resulting ~/.local-eml.
seed() {
  label=$1 max=$2 port=$3
  home="$OUT/home-$label" dir="$OUT/seed/$label"
  rm -rf "$home" "$dir" && mkdir -p "$home" "$dir/eml"
  if [ "$max" = all ]; then cp "$OUT/seed/all/"*.eml "$dir/eml/"
  else find "$OUT/seed/all" -name '*.eml' -size "-$max" -exec cp {} "$dir/eml/" \; ; fi
  (cd "$dir" && zip -qr eml.zip eml)
  HOME="$home" LOCAL_EML_KEYRING=off "$OUT/bin/local-eml-native" serve --port "$port" >"$dir/serve.log" 2>&1 &
  pid=$!
  sleep 2
  HOME="$home" LOCAL_EML_KEYRING=off "$OUT/bin/local-eml-native" token > "$dir/tok"
  curl -s -H "Authorization: Bearer $(cat "$dir/tok")" -F "file=@$dir/eml.zip" "http://127.0.0.1:$port/api/imports" >/dev/null
  sleep 6
  PORT=$port python3 "$HERE/seed/setup.py" "$dir/tok" en | tail -1
  kill "$pid"; sleep 1
  (cd "$home" && tar czf "$OUT/seed/seed-$label.tar.gz" .local-eml/db .local-eml/eml .local-eml/keys .local-eml/session-token)
}

echo "== sample mailbox"
# gen.py draws the sample attachments with Pillow; keep it in a private venv so
# the system Python (externally managed on Arch, Debian, ...) is left alone.
python3 -m venv "$OUT/venv"
"$OUT/venv/bin/pip" install --quiet --disable-pip-version-check pillow
"$OUT/venv/bin/python" "$HERE/seed/gen.py" "$OUT/seed/all" >/dev/null
seed lite 150k 7891
seed full all 7892
cp "$OUT/seed/full/eml.zip" "$OUT/seed/eml.zip"   # bench.mjs imports this
# The site ships the lite mailbox; FULL_SEED=1 adds the 17 MB one (?seed=full).
cp "$OUT/seed/seed-lite.tar.gz" "$OUT/site/demo/"
if [ "${FULL_SEED:-0}" = 1 ]; then cp "$OUT/seed/seed-full.tar.gz" "$OUT/site/demo/"; fi

echo "== site"
# -n leaves out the name and time, so an unchanged binary gets the same hash.
gzip -9nc "$OUT/bin/local-eml-arm64" > "$OUT/site/demo/local-eml-arm64.gz"
cp "$HERE/site/serve.mjs" "$OUT/site/"
cp "$HERE/site/demo/index.html" "$HERE/site/demo/boot.js" "$HERE/site/demo/sw.js" \
  "$HERE/site/demo/cache.js" "$OUT/site/demo/"
# files.json: a hash of each big download, so browsers keep a saved copy
# until the file changes (see site/demo/cache.js).
(
  cd "$OUT/site/demo"
  sep="{"
  for f in unkernel/unkernel.wasm local-eml-arm64.gz seed-*.tar.gz; do
    printf '%s\n  "%s": "%s"' "$sep" "$f" "$(sha256sum "$f" | cut -c1-16)"
    sep=","
  done
  printf '\n}\n'
) > "$OUT/site/demo/files.json"
cat "$OUT/site/demo/files.json"
# The web version (/app/) keeps its library in browser storage. It loads
# unkernel and the binary from ../demo/, so it carries only its pages, the
# same service worker, and unkernel's license texts for its credit line.
cp "$HERE/site/app/index.html" "$HERE/site/app/boot.js" "$OUT/site/app/"
cp "$HERE/site/demo/sw.js" "$OUT/site/app/"
cp "$OUT/site/demo/unkernel/LICENSE" "$OUT/site/demo/unkernel/LICENSE-MIT" \
  "$OUT/site/demo/unkernel/THIRD-PARTY.md" "$OUT/site/app/unkernel/"
ls -la "$OUT/site/demo" "$OUT/site/app"
echo "done: node $OUT/site/serve.mjs, then open http://127.0.0.1:8080/demo/ or http://127.0.0.1:8080/app/"
