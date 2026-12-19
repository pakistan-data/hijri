# syntax=docker/dockerfile:1

# Build on the host architecture and cross-compile, so multi-arch images
# need no emulation.
FROM --platform=$BUILDPLATFORM golang:1.27@sha256:4e7a11d248b16260caa034237b6215aeafa85cb8014fd8617b09f3456fd332ad AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG VERSION=dev
ARG TARGETOS
ARG TARGETARCH
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} \
    go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" \
    -o /out/hijri-api ./cmd/server

# distroless/static ships CA certificates, which the OVERRIDES_URL refresh needs.
FROM gcr.io/distroless/static:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5
LABEL org.opencontainers.image.source="https://github.com/pakistan-data/hijri" \
      org.opencontainers.image.description="Hijri calendar API for Pakistan" \
      org.opencontainers.image.licenses="MIT"
COPY --from=build /out/hijri-api /hijri-api
EXPOSE 8080
USER nonroot:nonroot
ENTRYPOINT ["/hijri-api"]
