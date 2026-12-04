# syntax=docker/dockerfile:1
#
# One image = Go backend + the built Rancher UI extension it serves.
# Rancher loads the extension from this pod (see the UIPlugin in the chart),
# so frontend and backend are always the same version.
#
# Build stages run on the build machine's native arch; only the final image is
# for the target platform (e.g. linux/amd64), so builds on Apple silicon are fast.

ARG GO_VERSION=1.26
ARG NODE_VERSION=24

# ---- 1. Extension ----------------------------------------------------------
FROM --platform=$BUILDPLATFORM node:${NODE_VERSION}-bookworm-slim AS ui
WORKDIR /src
COPY extension/package.json extension/.yarnrc extension/yarn.lock* ./
COPY extension/pkg/workbench/package.json pkg/workbench/package.json
RUN yarn install --non-interactive --network-timeout 600000
COPY extension/ ./
RUN yarn build-pkg workbench
COPY deploy/package-plugin.sh /usr/local/bin/package-plugin
RUN package-plugin /src/dist-pkg /out/plugin

# ---- 2. Backend ------------------------------------------------------------
FROM --platform=$BUILDPLATFORM golang:${GO_VERSION} AS api
ARG TARGETOS TARGETARCH VERSION=dev BUILD=
WORKDIR /src
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags "-s -w -X main.version=${VERSION} -X main.build=${BUILD}" -o /out/server ./cmd/server

# ---- 3. Runtime ------------------------------------------------------------
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=api /out/server /server
COPY --from=ui  /out/plugin /plugin
ENV ADDR=:8080 DB_PATH=/data/workbench.db PLUGIN_DIR=/plugin
EXPOSE 8080
USER nonroot:nonroot
ENTRYPOINT ["/server"]
