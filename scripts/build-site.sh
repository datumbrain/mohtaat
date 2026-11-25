#!/usr/bin/env bash
# Assembles the GitHub Pages site (https://datumbrain.github.io/mohtaat/) into
# out/site: the pages in site/ plus the icons, fonts and overview picture the rest of
# the repo already holds, so none of them is kept twice.
#
#   scripts/build-site.sh
#   python3 -m http.server 5300 -d out/site    # preview

set -euo pipefail
cd "$(dirname "$0")/.."

OUT=out/site
rm -rf "$OUT"
mkdir -p "$OUT/assets/fonts"
cp site/* "$OUT/"
cp build/brand/favicon.ico build/brand/apple-touch-icon.png build/brand/icon-512.png "$OUT/assets/"
cp docs/images/overview.svg "$OUT/assets/"
cp frontend/src/assets/fonts/WorkSans-*.woff2 frontend/src/assets/fonts/OFL.txt "$OUT/assets/fonts/"
echo "wrote $OUT"
