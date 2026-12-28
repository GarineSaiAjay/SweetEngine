FROM golang:1.27.5-alpine AS builder
ARG VERSION=0.1.0-dev
RUN apk add --no-cache build-base libpcap-dev linux-headers ca-certificates
WORKDIR /src
COPY . .
RUN go build -trimpath -ldflags "-s -w -X github.com/GarineSaiAjay/SweetEngine.VERSION=${VERSION} -extldflags '-static'" -o /out/sweet ./cmd/sweet
RUN sh scripts/third-party-licenses.sh /out/THIRD_PARTY_LICENSES.txt

# The binary and its notices alone, for release archives:
#   docker build --target binary --output dist .
FROM scratch AS binary
COPY --from=builder /out/ /

FROM scratch
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=builder /out/sweet /sweet
COPY --from=builder /out/THIRD_PARTY_LICENSES.txt /licenses/
COPY LICENSE.txt NOTICE.md COPYING COPYING.LESSER /licenses/
ENTRYPOINT ["/sweet"]
