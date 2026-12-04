#!/bin/sh
# Builds dist/mcpelauncher-client and dist/bedrock-headless. Needs clang, lld, cmake, ninja, Go
# and the dev files for OpenSSL, curl, zlib and EGL/GLES. On Ubuntu: ./build.sh --deps
set -e
if [ "$1" = --deps ]; then
  apt-get update -qq
  DEBIAN_FRONTEND=noninteractive apt-get install -y -qq --no-install-recommends clang lld llvm cmake ninja-build \
    pkg-config libssl-dev libcurl4-openssl-dev zlib1g-dev libegl-dev libgles-dev libgl-dev >/dev/null
fi
cmake -S client -B build -G Ninja -DCMAKE_C_COMPILER=clang -DCMAKE_CXX_COMPILER=clang++ \
  -DCMAKE_INTERPROCEDURAL_OPTIMIZATION=ON -DCMAKE_EXE_LINKER_FLAGS=-fuse-ld=lld \
  -DCMAKE_C_COMPILER_AR="$(command -v llvm-ar)" -DCMAKE_CXX_COMPILER_AR="$(command -v llvm-ar)" \
  -DCMAKE_C_COMPILER_RANLIB="$(command -v llvm-ranlib)" -DCMAKE_CXX_COMPILER_RANLIB="$(command -v llvm-ranlib)" >/dev/null
cmake --build build --target mcpelauncher-client
mkdir -p dist
strip -o dist/mcpelauncher-client build/mcpelauncher-client/mcpelauncher-client
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o dist/bedrock-headless .
ls -l dist
