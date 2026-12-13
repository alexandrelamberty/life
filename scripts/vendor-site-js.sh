#!/bin/sh
# Copies the diagram libraries the website uses (decision 0056) from the
# desktop app's node_modules into core/site/sitestatic/life, gzipped: the
# same versions as the app's package-lock.json. life site build writes them
# out uncompressed. Run after `npm install` changes mermaid or @viz-js/viz.
set -eu
root=$(cd "$(dirname "$0")/.." && pwd)
nm="$root/app/wails/frontend/node_modules"
out="$root/core/site/sitestatic/life"
[ -d "$nm/mermaid" ] || { echo "run npm ci in app/wails/frontend first" >&2; exit 1; }
gzip -9 -n -c "$nm/mermaid/dist/mermaid.min.js" >"$out/mermaid.min.js.gz"
gzip -9 -n -c "$nm/@viz-js/viz/dist/viz-global.js" >"$out/viz-global.js.gz"
node -p "'mermaid ' + require('$nm/mermaid/package.json').version + ', @viz-js/viz ' + require('$nm/@viz-js/viz/package.json').version" >"$out/VERSIONS"
ls -l "$out"
