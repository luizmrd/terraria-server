FROM debian:bookworm-slim
ARG TERRARIA_VERSION=1452

RUN apt-get update && apt-get install -y --no-install-recommends \
    mono-complete curl unzip ca-certificates \
 && rm -rf /var/lib/apt/lists/*

WORKDIR /terraria-server
RUN curl -fsSL -o server.zip "https://terraria.org/api/download/pc-dedicated-server/terraria-server-${TERRARIA_VERSION}.zip" \
 && unzip server.zip && rm server.zip \
 && mv ${TERRARIA_VERSION}/Linux/* . \
 && rm -rf ${TERRARIA_VERSION} \
 && rm -f System*.dll mscorlib.dll Mono.Posix.dll

COPY serverconfig.txt /terraria-server/serverconfig.txt
EXPOSE 7777
CMD ["mono", "--server", "TerrariaServer.exe", "-config", "serverconfig.txt"]