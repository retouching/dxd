FROM --platform=$BUILDPLATFORM node:24.24.0-trixie-slim AS site
WORKDIR /src/web
COPY web/package.json web/pnpm-lock.yaml ./
RUN corepack enable && pnpm install --frozen-lockfile
COPY web .
RUN pnpm build

FROM golang:1.27.5-trixie AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY . .
COPY --from=site /src/web/dist web/dist
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /dxd ./cmd/dxd

# The published image: docker build --target ffmpeg
FROM alpine:3.25 AS ffmpeg
LABEL org.opencontainers.image.source="https://github.com/retouching/dxd"
RUN apk add --no-cache ffmpeg
COPY --from=build /dxd /dxd
USER 10001:10001
EXPOSE 8080
ENTRYPOINT ["/dxd"]
CMD ["serve"]

FROM gcr.io/distroless/static-debian13
COPY --from=build /dxd /dxd
USER 10001:10001
EXPOSE 8080
ENTRYPOINT ["/dxd"]
CMD ["serve"]
