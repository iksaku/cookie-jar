#!/usr/bin/env bash
set -euo pipefail
root=$(git rev-parse --show-toplevel)
cd "$root"
npm ci
npm run build
cargo build --release --locked
bundle=target/package
rm -rf "$bundle"
mkdir -p "$bundle/resources/views" "$bundle/public" "$bundle/deploy" "$bundle/docs" "$bundle/bin"
install -m 0755 target/release/cookie-jar "$bundle/cookie-jar"
install -m 0755 bin/cookie-jar-clean-slate "$bundle/bin/"
cp -R public/build "$bundle/public/"
cp public/favicon.ico public/robots.txt "$bundle/public/"
cp resources/views/app.html "$bundle/resources/views/"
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
