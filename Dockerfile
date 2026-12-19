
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
RUN chmod +x /entrypoint.sh

EXPOSE 7777

ENTRYPOINT ["/entrypoint.sh"]
CMD ["mono", "TerrariaServer.exe", "-nogns", "-config", "/terraria-server/serverconfig.txt"]
