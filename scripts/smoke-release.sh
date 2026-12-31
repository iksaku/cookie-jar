#!/usr/bin/env bash
set -euo pipefail
umask 077
fixture=$PWD/tests/fixtures/cookie.png
root=$(mktemp -d)
cleanup() {
    if [[ -n ${server:-} ]]; then kill "$server" 2>/dev/null || true; wait "$server" || true; fi
    rm -rf -- "$root"
}
trap cleanup EXIT
tar -xzf target/cookie-jar-linux-amd64.tar.gz -C "$root"
cd "$root"
test ! -e .env && test ! -e storage
mkdir -p storage/app/private
cp .env.example .env
port=$(python3 -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1",0)); print(s.getsockname()[1])')
url=http://127.0.0.1:$port
runtime=(env -i PATH=/usr/bin:/bin APP_BASE_PATH="$root" APP_URL="$url" SERVER_PORT="$port" APP_KEY="base64:$(openssl rand -base64 32)")
"${runtime[@]}" ./cookie-jar go:migrate --force
password=$(openssl rand -hex 16)
"${runtime[@]}" DEMO_PASSWORD="$password" ./cookie-jar demo:user
"${runtime[@]}" ./cookie-jar demo:user
"${runtime[@]}" ./cookie-jar serve &
server=$!
curl -fsS --retry 5 --retry-connrefused "$url/up" -o /dev/null
client=(curl --max-time 10 -fsS -b cookies -c cookies)
"${client[@]}" "$url/login" -o login.html
grep -q 'data-server-rendered' login.html
asset=$(jq -er '.["resources/js/app.js"].file' public/build/manifest.json)
"${client[@]}" "$url/build/$asset" | cmp - "public/build/$asset"
csrf() { awk '$6=="XSRF-TOKEN" {print $7}' cookies | python3 -c 'import sys,urllib.parse; print(urllib.parse.unquote(sys.stdin.read().strip()))'; }
"${client[@]}" -H "X-XSRF-TOKEN: $(csrf)" --data-urlencode email=yo@jorgeglz.io --data-urlencode "password=$password" "$url/login" -o /dev/null
"${client[@]}" "$url/dashboard" -o dashboard.html
grep -q Jorge dashboard.html
"${client[@]}" -H 'Accept: application/json' -H "X-XSRF-TOKEN: $(csrf)" -F "photo=@$fixture" "$url/photos" -o photo.json
id=$(jq -er '.id' photo.json)
"${client[@]}" "$url/photos/$id" | cmp - "$fixture"
"${client[@]}" -H 'Accept: application/json' -H "X-XSRF-TOKEN: $(csrf)" -X DELETE "$url/photos/$id" | jq -e --argjson id "$id" '.id == $id'
test "$(sqlite3 storage/app/database.sqlite 'SELECT count(*) FROM jar_images')" = 0
test -z "$(find storage/app/private -type f -print -quit)"
