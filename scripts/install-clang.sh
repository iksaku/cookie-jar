#!/usr/bin/env bash
set -euo pipefail

# v8go's bundled libc++ headers require Clang 21 on both Trixie and Noble.
if command -v clang-21 >/dev/null && command -v clang++-21 >/dev/null; then exit 0; fi
source /etc/os-release
case "$VERSION_CODENAME" in
    trixie|noble) ;;
    *) echo 'Install Clang 21 for this distribution first.' >&2; exit 1 ;;
esac
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
curl --compressed -fsSL https://apt.llvm.org/llvm-snapshot.gpg.key -o "$tmp/llvm.asc"
test "$(gpg --show-keys --with-colons "$tmp/llvm.asc" | awk -F: '$1=="fpr" {print $10; exit}')" = 6084F3CF814B57C1CF12EFD515CF4D18AF4F7421
sudo install -m 0644 "$tmp/llvm.asc" /usr/share/keyrings/cookie-jar-llvm.asc
echo "deb [signed-by=/usr/share/keyrings/cookie-jar-llvm.asc] https://apt.llvm.org/$VERSION_CODENAME/ llvm-toolchain-$VERSION_CODENAME-21 main" | sudo tee /etc/apt/sources.list.d/cookie-jar-llvm.list >/dev/null
sudo apt-get update -qq
sudo apt-get install -y --no-install-recommends clang-21
