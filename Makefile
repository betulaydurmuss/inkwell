BIN     := bin/inkwell
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)
DIR     ?= .

.PHONY: build test lint demo serve check export docker clean

build:
	go build -trimpath -ldflags "$(LDFLAGS)" -o $(BIN) ./cmd/inkwell

test:
	go test -race ./...

lint:
	golangci-lint run ./...

demo: build
	$(BIN) serve -demo

serve: build
	$(BIN) serve $(DIR)

check: build
	$(BIN) check $(DIR)

export: build
	$(BIN) export -out site $(DIR)

docker:
	docker build --build-arg VERSION=$(VERSION) -t inkwell:$(VERSION) .

clean:
	rm -rf bin dist site
