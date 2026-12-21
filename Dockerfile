# The build stage compiles a static binary; the final image holds only that
# binary and the CA certificates.
ARG GO_VERSION=1.26

FROM golang:${GO_VERSION} AS build
WORKDIR /src
COPY go.mod go.sum* ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" \
    -o /out/ocpp ./cmd/ocpp

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/ocpp /ocpp
USER nonroot:nonroot
# The image has no shell; the core checks itself through its health service.
HEALTHCHECK --interval=5s --timeout=4s --start-period=10s --retries=6 \
    CMD ["/ocpp", "healthcheck"]
ENTRYPOINT ["/ocpp"]
