# syntax=docker/dockerfile:1

# 1. Frontend: build once on the build platform, the output is architecture independent.
FROM --platform=$BUILDPLATFORM node:24-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

# 2. Backend: cross-compile a static binary natively on the build platform.
FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS build
ARG TARGETOS
ARG TARGETARCH
ARG VERSION=dev
ENV GOTOOLCHAIN=local
WORKDIR /src
COPY . .
COPY --from=web /src/web/dist ./web/dist
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /out/ggl ./cmd/ggl
# Pre-create the data dir owned by distroless "nonroot" (uid/gid 65532).
RUN mkdir -p /out/data && chown 65532:65532 /out/data

# 3. Runtime.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/ggl /ggl
COPY --from=build --chown=65532:65532 /out/data /data
ENV GGL_DATA_DIR=/data \
    GGL_LISTEN=:8080
VOLUME /data
EXPOSE 8080
USER nonroot:nonroot
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 CMD ["/ggl", "healthcheck"]
ENTRYPOINT ["/ggl"]
