#!/bin/sh
# Install and exercise a release with only the compiler and system tools on PATH.
# The web application needs the network: its extensions come from their repositories.
set -eu
root=$(CDPATH= cd -- "${0%/*}/.." && pwd -P)
archive=$1
version=$2
installer=${3:-$root/install.sh}
scratch=$(mktemp -d "${TMPDIR:-/tmp}/neo-release-check.XXXXXX")
trap 'rm -rf "$scratch"' EXIT HUP INT TERM
mkdir "$scratch/tools" "$scratch/home"
for tool in git clang ld ld.lld gzip curl tar uname readlink mktemp rm mv mkdir ln cat cut cmp grep awk sed head sha256sum shasum; do
    if path=$(command -v "$tool"); then
        case $path in /*) ln -s "$path" "$scratch/tools/$tool" ;; esac
    fi
done
native() {
    env -i PATH="$scratch/tools" HOME="$scratch/home" NEO_HOME="$scratch/home/.neo" \
        TMPDIR="$scratch" SDKROOT="${SDKROOT:-}" "$@"
}
neo="$scratch/home/.neo/bin/neo"
native /bin/sh "$installer" --archive "$archive"
[ "$(native "$neo" version)" = "Neo $version" ]
# Follow the installer's relative link through a symlinked parent.
# A logical cd would resolve ".." against the alias directory instead.
ln -s home/.neo/bin "$scratch/bin alias"
[ "$(native "$scratch/bin alias/neo" version)" = "Neo $version" ]
# Native installs can run without an external readlink. The universal
# bundle still needs uname to select a compiler at runtime.
if [ "$(cat "$scratch/home/.neo/versions/$version/PLATFORM")" != multi-platform ]; then
    [ "$(env -i HOME="$scratch/home" PATH="$scratch/empty" "$neo" version)" = "Neo $version" ]
fi
native "$neo" doctor
# The same without Clang and a linker: the installer brings its own.
mkdir "$scratch/plain" "$scratch/tools without clang"
for tool in "$scratch/tools"/*; do
    case ${tool##*/} in clang | ld | ld.lld) ;; *) ln -s "$(readlink "$tool")" "$scratch/tools without clang/${tool##*/}" ;; esac
done
plain() {
    env -i PATH="$scratch/tools without clang" HOME="$scratch/plain" NEO_HOME="$scratch/plain/.neo" TMPDIR="$scratch" "$@"
}
plain /bin/sh "$installer" --archive "$archive" --toolchain
plain "$scratch/plain/.neo/bin/neo" init "$scratch/plain/project"
(cd "$scratch/plain/project" && [ "$(plain "$scratch/plain/.neo/bin/neo" run)" = 'Hello, Neo!' ])
native "$neo" init "$scratch/project"
(
    cd "$scratch/project"
    [ "$(native "$neo" run)" = 'Hello, Neo!' ]
    mkdir -p tests
    printf '%s\n' 'fn test_release() -> bool = 2 * 3 == 6' > tests/release_test.neo
    results=$(native "$neo" test)
    printf '%s\n' "$results"
    printf '%s\n' "$results" | grep -Fxq 'neo test: 1 native cases, 0 failed'
)
# A web application with the published extensions, built and answering.
native "$neo" init --web "$scratch/site"
(
    cd "$scratch/site"
    native "$neo" build
    native "$scratch/site/.web/build/server" 18094 >"$scratch/site.log" 2>&1 &
    server=$!
    trap 'kill "$server" 2>/dev/null || :' EXIT
    tries=0
    until curl -fsS -o "$scratch/login.html" http://127.0.0.1:18094/login 2>/dev/null; do
        tries=$((tries + 1))
        [ "$tries" -lt 100 ] || { cat "$scratch/site.log" >&2; exit 1; }
        sleep 0.1
    done
    grep -q '<form' "$scratch/login.html"
    native "$neo" db verify data/db
    echo 'web application OK'
)
