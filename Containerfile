FROM docker.io/library/ubuntu:24.04 AS client
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates clang lld llvm cmake ninja-build \
      pkg-config libssl-dev libcurl4-openssl-dev zlib1g-dev libegl-dev libgles-dev libgl-dev
COPY client /src
RUN cmake -S /src -B /build -G Ninja -DCMAKE_C_COMPILER=clang -DCMAKE_CXX_COMPILER=clang++ \
      -DCMAKE_INTERPROCEDURAL_OPTIMIZATION=ON -DCMAKE_EXE_LINKER_FLAGS=-fuse-ld=lld \
      -DCMAKE_C_COMPILER_AR=/usr/bin/llvm-ar -DCMAKE_CXX_COMPILER_AR=/usr/bin/llvm-ar \
      -DCMAKE_C_COMPILER_RANLIB=/usr/bin/llvm-ranlib -DCMAKE_CXX_COMPILER_RANLIB=/usr/bin/llvm-ranlib \
 && cmake --build /build --target mcpelauncher-client \
 && strip /build/mcpelauncher-client/mcpelauncher-client

FROM docker.io/library/golang:1.24 AS cli
WORKDIR /src
COPY go.mod *.go ./
COPY internal internal
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /bedrock-headless .

FROM docker.io/library/ubuntu:24.04
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates libegl1 libegl-mesa0 \
      libgl1 libgles2 libgl1-mesa-dri libcurl4t64 libssl3t64 zlib1g \
 && rm -rf /var/lib/apt/lists/* /usr/share/doc /usr/share/man
COPY --from=client /build/mcpelauncher-client/mcpelauncher-client /usr/local/bin/
COPY --from=cli /bedrock-headless /usr/local/bin/
ENV BEDROCK_HEADLESS_DIR=/data
VOLUME /data
ENTRYPOINT ["bedrock-headless"]
CMD ["mcp"]
