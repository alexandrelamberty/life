# Container image for lifed. Build from the repository root:
#   docker build -f deploy/Dockerfile -t lifed .
# Run (TLS from mounted files: a container's address is not loopback, so
# tls.mode = "off" is refused; see docs/setup.md):
#   docker run -d --name lifed -p 8443:8443 \
#     -v lifed-data:/var/lib/lifed -v /etc/lifed:/etc/lifed:ro lifed
FROM golang:1.26 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath \
    -ldflags "-s -w -X life/internal/buildinfo.Version=${VERSION}" \
    -o /out/lifed ./cmd/lifed
RUN mkdir -p /out/data

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/lifed /usr/local/bin/lifed
# Owned by the nonroot user, so a new named volume is writable. A bind mount
# must be writable by uid 65532: chown 65532:65532 <dir>.
COPY --from=build --chown=nonroot:nonroot /out/data /var/lib/lifed
ENV LIFED_DATA_DIR=/var/lib/lifed \
    LIFED_LISTEN=0.0.0.0:8443 \
    LIFED_TLS_MODE=files \
    LIFED_TLS_CERT_FILE=/etc/lifed/lifed.crt \
    LIFED_TLS_KEY_FILE=/etc/lifed/lifed.key
VOLUME /var/lib/lifed
EXPOSE 8443
USER nonroot:nonroot
ENTRYPOINT ["/usr/local/bin/lifed"]
CMD ["serve"]
