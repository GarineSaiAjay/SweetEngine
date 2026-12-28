BIN := sweet
VERSION ?= 0.1.0-dev
LDFLAGS := -ldflags "-X sweetengine.VERSION=$(VERSION)"

.PHONY: build test vet fmt clean

build:
	go build $(LDFLAGS) -o $(BIN) ./cmd/sweet

test:
	go test ./... -timeout 120s

vet:
	go vet ./...

fmt:
	gofmt -w -s .

clean:
	rm -f $(BIN)
