BINARY := omawebdeck
INSTALL_DIR := $(HOME)/.local/bin

.PHONY: build install test clean run

build:
	go build -trimpath -ldflags="-s -w" -o $(BINARY) ./cmd/omawebdeck

install: build
	install -Dm755 $(BINARY) $(INSTALL_DIR)/$(BINARY)

test:
	go test -v ./...

run:
	go run ./cmd/omawebdeck

clean:
	rm -f $(BINARY)
