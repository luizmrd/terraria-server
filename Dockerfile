FROM golang:1.23-bookworm AS builder

WORKDIR /src

COPY go.mod ./
COPY cmd ./cmd
COPY internal ./internal

RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/terraria-panel ./cmd/panel

FROM debian:bookworm-slim

ARG TERRARIA_VERSION=1462

RUN apt-get update && apt-get install -y --no-install-recommends \
    mono-complete curl unzip ca-certificates \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /terraria-server

RUN curl -fsSL -o server.zip \
    "https://terraria.org/api/download/pc-dedicated-server/terraria-server-${TERRARIA_VERSION}.zip" \
    && unzip server.zip \
    && rm server.zip \
    && mv ${TERRARIA_VERSION}/Linux/* . \
    && rm -rf ${TERRARIA_VERSION} \
    && rm -f System*.dll mscorlib.dll Mono.Posix.dll

RUN mkdir -p /worlds /seed-worlds

COPY config/serverconfig.txt /terraria-server/serverconfig.txt
COPY worlds/ /seed-worlds/
COPY entrypoint.sh /entrypoint.sh
COPY --from=builder /out/terraria-panel /usr/local/bin/terraria-panel
RUN chmod +x /entrypoint.sh /usr/local/bin/terraria-panel

EXPOSE 7777 8080

ENTRYPOINT ["/entrypoint.sh"]
CMD ["/usr/local/bin/terraria-panel"]
