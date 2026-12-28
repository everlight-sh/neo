#!/bin/bash
# Build the Clang and linker that the installer offers to machines without
# them: one program from LLVM's sources, without shared libraries on Linux.
#
#   scripts/toolchain/build.sh PLATFORM OUTPUT.tar.gz [SOURCE_DIRECTORY]
#
# Neo needs only what turns LLVM IR into a program, so the C headers and
# libraries are left out. SOURCE_DIRECTORY is an unpacked llvm-project; without
# it the release is downloaded and checked. Set CONFIGURE_ONLY=1 to stop early.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
llvm=19.1.7
llvm_sha256=82401fea7b79d0078043f7598b835284d6650a75b93e64b6f761ea7b63097501
revision=1
platform=$1
output=$2
source=${3:-}
case $platform in
  linux-x86_64) triple=x86_64-unknown-linux-gnu ;;
  linux-arm64) triple=aarch64-unknown-linux-gnu ;;
  darwin-arm64) triple=arm64-apple-darwin ;;
  *) echo "unknown platform $platform" >&2; exit 1 ;;
esac
work=${WORK:-$(mktemp -d)}
mkdir -p "$work" "$(dirname "$output")"
output=$(cd "$(dirname "$output")" && pwd)/$(basename "$output")

if [ -z "$source" ]; then
  name=llvm-project-$llvm.src
  curl -fsSL --retry 3 -o "$work/llvm.tar.xz" \
    "https://github.com/llvm/llvm-project/releases/download/llvmorg-$llvm/$name.tar.xz"
  sum=$( (sha256sum "$work/llvm.tar.xz" 2>/dev/null || shasum -a 256 "$work/llvm.tar.xz") | cut -d ' ' -f 1)
  [ "$sum" = "$llvm_sha256" ] || { echo "the LLVM source has another checksum: $sum" >&2; exit 1; }
  tar -xJf "$work/llvm.tar.xz" -C "$work" "$name"/{llvm,clang,lld,cmake,third-party,libunwind,LICENSE.TXT}
  source=$work/$name
fi

options=(
  -G Ninja
  -DCMAKE_BUILD_TYPE=Release
  -DLLVM_ENABLE_PROJECTS='clang;lld'
  -DLLVM_TARGETS_TO_BUILD='X86;AArch64'
  -DLLVM_DEFAULT_TARGET_TRIPLE=$triple
  -DCLANG_DEFAULT_LINKER=lld
  # One program that acts as clang, ld.lld, ld64.lld or llvm-nm by its name.
  -DLLVM_TOOL_LLVM_DRIVER_BUILD=ON
  -DLLVM_INCLUDE_UTILS=OFF -DLLVM_INCLUDE_TESTS=OFF -DLLVM_INCLUDE_BENCHMARKS=OFF -DLLVM_INCLUDE_EXAMPLES=OFF
  -DLLVM_INCLUDE_DOCS=OFF -DCLANG_INCLUDE_TESTS=OFF -DCLANG_INCLUDE_DOCS=OFF
  -DLLVM_ENABLE_BINDINGS=OFF -DLLVM_ENABLE_PLUGINS=OFF -DCLANG_PLUGIN_SUPPORT=OFF
  -DCLANG_ENABLE_STATIC_ANALYZER=OFF -DCLANG_ENABLE_ARCMT=OFF
  -DLLVM_ENABLE_ZLIB=OFF -DLLVM_ENABLE_ZSTD=OFF -DLLVM_ENABLE_LIBXML2=OFF
  -DLLVM_ENABLE_TERMINFO=OFF -DLLVM_ENABLE_LIBEDIT=OFF -DLLVM_ENABLE_LIBPFM=OFF
  -DLLVM_ENABLE_FFI=OFF -DLLVM_ENABLE_Z3_SOLVER=OFF -DLLVM_ENABLE_CURL=OFF -DLLVM_ENABLE_HTTPLIB=OFF
  -DLLVM_PARALLEL_LINK_JOBS=1
)
case $platform in
  linux-*)
    options+=(-DLLVM_BUILD_STATIC=ON -DLLVM_ENABLE_PIC=OFF
      -DCMAKE_C_COMPILER=clang -DCMAKE_CXX_COMPILER=clang++ -DLLVM_USE_LINKER=lld
      -DCMAKE_EXE_LINKER_FLAGS=-static) ;;
  darwin-*)
    options+=(-DCMAKE_OSX_DEPLOYMENT_TARGET=12.0 -DCMAKE_OSX_ARCHITECTURES=arm64) ;;
esac
# Every other tool that the combined program would include.
for directory in "$source"/llvm/tools/*/; do
  tool=$(basename "$directory")
  case $tool in llvm-driver | llvm-nm | llvm-config) continue ;; esac
  options+=("-DLLVM_TOOL_$(echo "$tool" | tr 'a-z-' 'A-Z_')_BUILD=OFF")
done
for directory in "$source"/clang/tools/*/; do
  tool=$(basename "$directory")
  case $tool in driver) continue ;; esac
  options+=("-DCLANG_TOOL_$(echo "$tool" | tr 'a-z-' 'A-Z_')_BUILD=OFF")
done
cmake -S "$source/llvm" -B "$work/build" "${options[@]}"
[ -z "${CONFIGURE_ONLY:-}" ] || exit 0
ninja -C "$work/build" llvm-driver

name=neo-toolchain-$llvm-$revision
root=$work/$name
rm -rf "$root"
mkdir -p "$root/bin"
cp "$work/build/bin/llvm" "$root/bin/llvm"
if [ "$platform" = darwin-arm64 ]; then
  strip -x "$root/bin/llvm"
  codesign --force --sign - "$root/bin/llvm"
else
  strip "$root/bin/llvm"
fi
for tool in clang ld.lld ld64.lld llvm-nm; do ln -s llvm "$root/bin/$tool"; done
# Mac programs link the system library by its name. This lists the functions
# that Neo's runtime calls; Apple's own files are not copied.
cp -R "$here/sdk" "$root/sdk"
echo '-isysroot <CFGDIR>/../sdk' > "$root/bin/clang.cfg"
cp "$source/LICENSE.TXT" "$root/LICENSE.TXT"
echo "$platform" > "$root/PLATFORM"
echo "$llvm-$revision" > "$root/VERSION"
tar -C "$work" -cf - "$name" | gzip -9n > "$output"
ls -l "$root/bin/llvm" "$output"
