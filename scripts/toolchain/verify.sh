#!/bin/sh
# Build and run a program with a toolchain archive and no other compiler,
# linker or SDK, and build one for every platform.
set -eu
archive=$1
root=$(CDPATH= cd -- "${0%/*}/../.." && pwd -P)
scratch=$(mktemp -d "${TMPDIR:-/tmp}/neo-toolchain.XXXXXX")
trap 'rm -rf "$scratch"' EXIT HUP INT TERM
mkdir "$scratch/tools" "$scratch/unpacked"
tar -xzf "$archive" -C "$scratch/unpacked"
set -- "$scratch"/unpacked/neo-toolchain-*
clang=$1/bin/clang
case $(uname -s) in
  Linux) ! ldd "$1/bin/llvm" >/dev/null 2>&1 || { echo 'the toolchain needs shared libraries' >&2; exit 1; } ;;
esac
"$clang" --version
NEO_HOME="$scratch/neo" sh "$root/install.sh" --version 0.3.0
for tool in uname readlink; do ln -s "$(command -v $tool)" "$scratch/tools/$tool"; done
native() { env -i PATH="$scratch/tools" HOME="$scratch" TMPDIR="$scratch" NEO_CLANG="$clang" "$@"; }
printf '%s\n' 'fn main () -> Arr u8 _ = "ok\n"' > "$scratch/hello.neo"
for level in 0 3; do
  native "$scratch/neo/bin/neo" build "$scratch/hello.neo" --opt-level $level -o "$scratch/hello"
  [ "$("$scratch/hello")" = ok ]
done
for target in x86_64-unknown-linux-gnu aarch64-unknown-linux-gnu arm64-apple-darwin; do
  native "$scratch/neo/bin/neo" build "$scratch/hello.neo" --target $target -o "$scratch/hello-$target"
done
echo 'toolchain OK'
