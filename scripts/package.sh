#!/usr/bin/env bash
set -euo pipefail
root=$(git rev-parse --show-toplevel)
cd "$root"
if [[ ${1:-} != --built ]]; then
    npm ci --prefer-offline --no-audit --no-fund
    npm run build
    CGO_ENABLED=1 CC=clang-21 CXX=clang++-21 CGO_CXXFLAGS='-O2 -g0 -nostdinc++' \
        go build -mod=readonly -trimpath -ldflags='-s -w' -o target/release/cookie-jar .
fi
go version -m target/release/cookie-jar | grep -F 'go.laravel.com' >/dev/null
bundle=target/package
rm -rf "$bundle"
mkdir -p "$bundle/public" "$bundle/deploy" "$bundle/docs" "$bundle/bin" "$bundle/docs/licenses"
install -m 0755 target/release/cookie-jar "$bundle/cookie-jar"
install -m 0755 bin/cookie-jar-clean-slate "$bundle/bin/"
cp -R public/build "$bundle/public/"
cp public/favicon.ico public/robots.txt "$bundle/public/"
while read -r module source; do
    for notice in "$source"/LICENSE* "$source"/COPYING* "$source"/NOTICE*; do
        [[ ! -f "$notice" ]] || cp "$notice" "$bundle/docs/licenses/${module//\//_}-$(basename "$notice")"
    done
done < <(go list -mod=readonly -deps -f '{{with .Module}}{{.Path}} {{.Dir}}{{end}}' . | sort -u)
cp deploy/cookie-jar.service deploy/cookie-jar-firewall.service deploy/firewall.nft "$bundle/deploy/"
cp deploy/cookie-jar-sockudo.service deploy/sockudo.LICENSE "$bundle/deploy/"
install -m 0755 deploy/install-sockudo "$bundle/deploy/"
cp docs/*.md "$bundle/docs/"
cp AGENTS.md "$bundle/"
cp .env.example "$bundle/"
# Never package .env, database, uploaded photos, node_modules or source trees.
# Normalize archive metadata; identical payloads produce identical archives.
epoch=${SOURCE_DATE_EPOCH:-$(git show -s --format=%ct HEAD)}
tar -C "$bundle" --sort=name --mtime="@$epoch" --owner=0 --group=0 \
    --numeric-owner -cf - . | gzip -n > target/cookie-jar-linux-amd64.tar.gz
sha256sum target/cookie-jar-linux-amd64.tar.gz
