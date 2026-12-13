##############################
# proxy-builder
##############################
FROM golang:<tag> AS proxy-builder

ENV CGO_ENABLED=0

ARG AGENTIC_VERSION=<pinned>

RUN \
  # Install the proxy binary at the pinned version
  go install github.com/dylanvgils/agentic-cli/cmd/proxy@${AGENTIC_VERSION}

##############################
# proxy
##############################
FROM gcr.io/distroless/static-debian<pinned>:<tag> AS proxy

COPY --from=proxy-builder /go/bin/proxy /usr/local/bin/agentic-proxy

ENTRYPOINT ["agentic-proxy"]
