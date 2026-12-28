BIN := sweet
VERSION ?= 0.1.0-dev
LDFLAGS := -ldflags "-X github.com/GarineSaiAjay/SweetEngine.VERSION=$(VERSION)"

.PHONY: build release bench test test-grpc vet fmt clean

build:
	go build $(LDFLAGS) -o $(BIN) ./cmd/sweet

test:
	go test ./... -timeout 120s

bench:
	go test -run '^$$' -bench . -benchmem . ./capturefile ./internal/tcp

# Release archives in dist/, for example: make release VERSION=0.1.0
release:
	scripts/release.sh $(VERSION)

# Records and replays real gRPC traffic; needs capture privileges.
test-grpc:
	cd test/grpc && go test -count=1 ./...

vet:
	go vet ./...

fmt:
	gofmt -w -s .

clean:
	rm -f $(BIN)
