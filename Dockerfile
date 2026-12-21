# Use the Go toolchain required by the Composer dependency.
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

# Build the standalone Composer validation executable.
RUN CGO_ENABLED=0 \
    GOOS=${TARGETOS} \
    GOARCH=${TARGETARCH} \
    go build -trimpath -o /validate ./cmd/validate

# Build the worker responsible for compilation subprocesses,
# concurrency limits and execution deadlines.
RUN CGO_ENABLED=0 \
    GOOS=${TARGETOS} \
    GOARCH=${TARGETARCH} \
    go build -trimpath -o /worker ./cmd/worker

# Build the Kubernetes admission HTTPS server.
RUN CGO_ENABLED=0 \
    GOOS=${TARGETOS} \
    GOARCH=${TARGETARCH} \
    go build -trimpath -o /webhook ./cmd/webhook

# Single runtime image containing all three executables.
FROM gcr.io/distroless/static:nonroot

COPY --from=builder /validate /validate
COPY --from=builder /worker /worker
COPY --from=builder /webhook /webhook

USER 65532:65532

# Default to the admission webhook.
# Kubernetes overrides this for the worker container.
ENTRYPOINT ["/webhook"]