# Use the Go toolchain required by the tested Composer dependency.
ARG GO_VERSION

# Build using the native architecture of the build machine.
FROM --platform=$BUILDPLATFORM golang:${GO_VERSION} AS builder

ARG TARGETOS
ARG TARGETARCH

WORKDIR /src

# Cache dependencies separately from application source.
COPY go.mod go.sum ./
RUN go mod download

COPY . .

# Cross-compile the standalone CLI for the target architecture.
RUN CGO_ENABLED=0 \
    GOOS=${TARGETOS} \
    GOARCH=${TARGETARCH} \
    go build -trimpath -o /validate ./cmd/validate

# Cross-compile the Kubernetes admission webhook.
RUN CGO_ENABLED=0 \
    GOOS=${TARGETOS} \
    GOARCH=${TARGETARCH} \
    go build -trimpath -o /webhook ./cmd/webhook

# Minimal runtime image for the standalone CLI.
FROM gcr.io/distroless/static:nonroot AS cli

COPY --from=builder /validate /validate

USER 65532:65532

ENTRYPOINT ["/validate"]

# Minimal runtime image for the admission webhook.
FROM gcr.io/distroless/static:nonroot AS webhook

COPY --from=builder /webhook /webhook

USER 65532:65532

ENTRYPOINT ["/webhook"]