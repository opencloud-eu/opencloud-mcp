# mise run image: it builds the views (mise run ui) that the build below embeds from the context
ARG GO_VERSION=1.27.4

# the build runs on the builder's own platform and compiles for the target, no emulation
FROM --platform=$BUILDPLATFORM golang:${GO_VERSION}-alpine AS build

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG VERSION=dev
ARG TARGETOS TARGETARCH
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /opencloud-mcp ./cmd/opencloud-mcp

FROM alpine:3.24

RUN apk add --no-cache ca-certificates

LABEL org.opencontainers.image.title="opencloud-mcp" \
      org.opencontainers.image.description="MCP server for OpenCloud spaces" \
      org.opencontainers.image.licenses="Apache-2.0"

COPY --from=build /opencloud-mcp /usr/bin/opencloud-mcp

USER 65532:65532
EXPOSE 8090
ENTRYPOINT ["/usr/bin/opencloud-mcp"]
