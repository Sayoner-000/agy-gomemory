BIN := agy-gomemory
PKG := ./cmd/agy-gomemory
DIST := dist

.PHONY: build test vet fmt install preview release-local clean

build:
	go build -trimpath -ldflags="-s -w" -o $(BIN) $(PKG)

test:
	go test -race -v ./...

vet:
	go vet ./...

fmt:
	gofmt -w .

install: build
	./$(BIN) install

preview: build
	./$(BIN) preview --all-palettes

release-local:
	@mkdir -p $(DIST)
	GOOS=linux   GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o $(DIST)/$(BIN)-linux-amd64 $(PKG)
	GOOS=linux   GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o $(DIST)/$(BIN)-linux-arm64 $(PKG)
	GOOS=darwin  GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o $(DIST)/$(BIN)-darwin-amd64 $(PKG)
	GOOS=darwin  GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o $(DIST)/$(BIN)-darwin-arm64 $(PKG)
	GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o $(DIST)/$(BIN)-windows-amd64.exe $(PKG)
	cd $(DIST) && sha256sum $(BIN)-* > SHA256SUMS.txt

clean:
	rm -f $(BIN)
	rm -rf $(DIST)
