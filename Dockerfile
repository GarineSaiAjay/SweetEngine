FROM golang:1-alpine AS builder
RUN apk add --no-cache build-base libpcap-dev linux-headers ca-certificates
WORKDIR /src
COPY . .
RUN go build -ldflags '-extldflags "-static"' -o /sweet ./cmd/sweet

FROM scratch
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=builder /sweet /sweet
ENTRYPOINT ["/sweet"]
