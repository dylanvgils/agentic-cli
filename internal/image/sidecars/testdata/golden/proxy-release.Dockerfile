##############################
# proxy-builder
##############################
FROM golang:<versions.go> AS proxy-builder

ENV CGO_ENABLED=0

ARG AGENTIC_VERSION=v1.2.3

RUN \
  # Install the proxy binary at the pinned version
  go install github.com/dylanvgils/agentic-cli/cmd/proxy@${AGENTIC_VERSION}

##############################
# proxy
##############################
FROM gcr.io/distroless/static-debian<versions.distroless_debian>:nonroot AS proxy

COPY --from=proxy-builder /go/bin/proxy /usr/local/bin/agentic-proxy

ENTRYPOINT ["agentic-proxy"]
