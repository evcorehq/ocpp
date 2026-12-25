# The release image of the gateway. GoReleaser puts the program that it built
# in the build context.
FROM gcr.io/distroless/static-debian12:nonroot
ARG TARGETPLATFORM
COPY $TARGETPLATFORM/ocpp-gateway /ocpp-gateway
USER nonroot:nonroot
ENTRYPOINT ["/ocpp-gateway"]
