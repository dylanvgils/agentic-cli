##############################
# proxy-builder
##############################
FROM golang:<versions.go> AS proxy-builder

ENV CGO_ENABLED=0

COPY . /src

WORKDIR /src

RUN \
  # Compile the proxy binary from local source
  go build -trimpath -o /go/bin/proxy ./cmd/proxy

##############################
# proxy
##############################
FROM gcr.io/distroless/static-debian<versions.distroless_debian>:nonroot AS proxy

COPY --from=proxy-builder /go/bin/proxy /usr/local/bin/agentic-proxy

ENTRYPOINT ["agentic-proxy"]
