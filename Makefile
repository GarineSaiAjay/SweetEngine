BIN := sweet
VERSION ?= 0.1.0-dev
LDFLAGS := -ldflags "-X sweetengine.VERSION=$(VERSION)"

.PHONY: build test test-grpc vet fmt clean

build:
	go build $(LDFLAGS) -o $(BIN) ./cmd/sweet

test:
	go test ./... -timeout 120s

# Records and replays real gRPC traffic; needs capture privileges.
test-grpc:
	cd test/grpc && go test -count=1 ./...

vet:
	go vet ./...

fmt:
	gofmt -w -s .

clean:
	rm -f $(BIN)
