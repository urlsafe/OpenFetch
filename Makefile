APP      := openfetch
BIN      := bin/$(APP)
GO       ?= go
GOFLAGS  ?=

.PHONY: build install uninstall test bench vet fmt run preview demo release clean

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

release:
	@mkdir -p dist
	GOOS=linux GOARCH=amd64 $(GO) build -trimpath -ldflags "-s -w" -o dist/$(APP)-linux-amd64 .
	GOOS=linux GOARCH=arm64 $(GO) build -trimpath -ldflags "-s -w" -o dist/$(APP)-linux-arm64 .
	GOOS=windows GOARCH=amd64 $(GO) build -trimpath -ldflags "-s -w" -o dist/$(APP)-windows-amd64.exe .
	GOOS=windows GOARCH=arm64 $(GO) build -trimpath -ldflags "-s -w" -o dist/$(APP)-windows-arm64.exe .
	@cd dist && sha256sum $(APP)-* > SHA256SUMS

clean:
	rm -rf bin dist
