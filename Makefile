APP      := openfetch
BIN      := bin/$(APP)
GO       ?= go
GOFLAGS  ?=

.PHONY: build install uninstall test bench vet fmt run preview demo clean

build:
	@mkdir -p bin
	$(GO) build $(GOFLAGS) -trimpath -ldflags "-s -w" -o $(BIN) .

install: build
	./install.sh

uninstall:
	./install.sh --uninstall

test:
	$(GO) test ./...

bench:
	$(GO) test -run '^$$' -bench . -benchtime 20x ./internal/logo3d

vet:
	$(GO) vet ./...

fmt:
	gofmt -w .

run:
	$(GO) run .

preview:
	$(GO) run ./cmd/preview openfetch aurora 70 30 0.0 5 strip 0.85

demo: build
	./$(BIN) --image assets/demo/aurora.jpg

clean:
	rm -rf bin
