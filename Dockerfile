# Use the Go version required by the tested Composer dependency.
# Supply GO_VERSION from the application's go.mod/toolchain.
ARG GO_VERSION

# Build on the native architecture of the build machine.
# Go cross-compiles for the requested target architecture.
FROM --platform=$BUILDPLATFORM golang:${GO_VERSION} AS builder

ARG TARGETOS
ARG TARGETARCH

WORKDIR /src

# Cache dependency downloads separately from application source.
COPY go.mod go.sum ./
RUN go mod download

COPY . .

# Build the standalone validation CLI.
RUN CGO_ENABLED=0 \
    GOOS=${TARGETOS} \
    GOARCH=${TARGETARCH} \
    go build -trimpath -o /validate ./cmd/validate

# Build the Kubernetes admission webhook.
RUN CGO_ENABLED=0 \
    GOOS=${TARGETOS} \
    GOARCH=${TARGETARCH} \
    go build -trimpath -o /webhook ./cmd/webhook

# Minimal runtime image for local configuration validation.
FROM gcr.io/distroless/static:nonroot AS cli

COPY --from=builder /validate /validate

USER 65532:65532

ENTRYPOINT ["/validate"]

# Minimal runtime image for the admission webhook.
FROM gcr.io/distroless/static:nonroot AS webhook

COPY --from=builder /webhook /webhook

USER 65532:65532

ENTRYPOINT ["/webhook"]