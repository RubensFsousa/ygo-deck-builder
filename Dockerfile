# syntax=docker/dockerfile:1

# Build: roda na arquitetura do host de build e cruza para TARGETARCH (sem emulação).
FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS build
ARG TARGETOS TARGETARCH

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags="-s -w" -o /out/web ./cmd/web \
 && mkdir -p /out/data

# Final: imagem mínima, sem shell, rodando como usuário nonroot (65532).
FROM gcr.io/distroless/static:nonroot

COPY --from=build /out/web /web
COPY --from=build --chown=65532:65532 /out/data /data

USER nonroot
EXPOSE 8080
VOLUME /data
ENTRYPOINT ["/web"]
