FROM golang:1.27.5-trixie AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY . .
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /dxd ./cmd/dxd

# docker build --target ffmpeg
FROM alpine:3.24 AS ffmpeg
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
