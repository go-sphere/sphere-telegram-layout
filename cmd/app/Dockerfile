# Needs BuildKit, which sets BUILDPLATFORM, TARGETOS and TARGETARCH. The builder
# runs on the architecture of the machine and cross-compiles for the target.
FROM --platform=$BUILDPLATFORM golang:1.27 AS builder
WORKDIR /app

ARG BUILD_VERSION
# For example embed_dash, in a layout with a dashboard.
ARG GO_TAGS
# No default here: it would replace the value of BuildKit.
ARG TARGETOS
ARG TARGETARCH
ENV BUILD_VERSION=${BUILD_VERSION}

COPY . .
# Not `make init`: that also writes config.json and re-records codegen.sha256,
# neither of which belongs in an image build.
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache \
    make install && make gen/all && make build/${TARGETOS}/${TARGETARCH}

FROM gcr.io/distroless/static
ARG TARGETOS
ARG TARGETARCH
COPY --from=builder /app/build/${TARGETOS}_${TARGETARCH}/app /main
ENTRYPOINT ["/main"]
CMD ["--config", "/config/config.json"]
