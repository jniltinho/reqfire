# syntax=docker/dockerfile:1
# reqfire all-in-one: the console, the worker and Redis under supervisord.

# the two build stages run on the builder's own platform and cross-compile: no emulation for arm64
FROM --platform=$BUILDPLATFORM node:24-bookworm-slim AS frontend
WORKDIR /src/frontend
COPY frontend/package.json frontend/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY frontend/ ./
RUN mkdir -p ../web/dist && npx vp build

FROM --platform=$BUILDPLATFORM golang:1.27-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=frontend /src/web/dist ./web/dist
ARG VERSION=dev
ARG TARGETOS TARGETARCH
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags "-s -w -X github.com/jniltinho/reqfire/internal/server.Version=${VERSION}" -o /out/reqfire .

FROM debian:bookworm-slim
RUN apt-get update \
 && apt-get install -y --no-install-recommends ca-certificates tzdata redis-server supervisor \
 && rm -rf /var/lib/apt/lists/* \
 && useradd --uid 10001 --home-dir /data --shell /usr/sbin/nologin reqfire \
 && install -d -o reqfire -g reqfire /data
COPY --from=build /out/reqfire /usr/local/bin/reqfire
COPY docker/supervisord.conf /etc/reqfire/supervisord.conf
COPY --chmod=755 docker/entrypoint.sh /usr/local/bin/entrypoint.sh
# the user guides and diagrams (pt-BR and en), e.g. the new-API flow: diagrams/api-onboarding.*.png
COPY docs/ /usr/share/doc/reqfire/

ENV REQFIRE_ADDR=0.0.0.0:8080 \
    REQFIRE_DATA_DIR=/data \
    REQFIRE_REDIS_ADDR=127.0.0.1:6379
USER reqfire
WORKDIR /data
VOLUME /data
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=6s --start-period=20s --retries=3 CMD ["reqfire", "healthcheck"]
ENTRYPOINT ["entrypoint.sh"]
