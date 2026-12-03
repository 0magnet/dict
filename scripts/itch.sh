#!/bin/sh
# Builds the itch.io bundle in OUTDIR from the files the site serves from the
# repository root: the page without canonical and social meta, the wasm, the
# fonts and the two dictionaries it fetches in ranges.
# usage: scripts/itch.sh OUTDIR
set -eu
out=${1:?usage: scripts/itch.sh OUTDIR}
cd "$(dirname "$0")/.."

rm -rf "$out"
mkdir -p "$out/fonts" "$out/data/dictd"
cp dict.wasm wasm_exec.js "$out/"
cp fonts/unifont.woff2 fonts/unifont_upper.woff2 "$out/fonts/"
for d in gcide wn; do cp "data/dictd/$d.dict.dz" "data/dictd/$d.index.gz" "$out/data/dictd/"; done

sed \
	-e '/<link rel="canonical"/d' \
	-e '/<meta property="og:/d' \
	-e '/<meta name="twitter:/d' \
	-e '/<script type="application\/ld+json">/,/<\/script>/d' \
	index.html >"$out/index.html"
