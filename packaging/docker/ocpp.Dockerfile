# The release image of the core. GoReleaser puts the program that it built
# in the build context. The Dockerfile at the root builds from source.
FROM gcr.io/distroless/static-debian12:nonroot
ARG TARGETPLATFORM
COPY $TARGETPLATFORM/ocpp /ocpp
USER nonroot:nonroot
HEALTHCHECK --interval=5s --timeout=4s --start-period=10s --retries=6 \
    CMD ["/ocpp", "healthcheck"]
ENTRYPOINT ["/ocpp"]
