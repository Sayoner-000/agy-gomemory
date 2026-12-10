BIN := agy-gomemory
PKG := ./cmd/agy-gomemory
DIST := dist

.PHONY: build test arch-test cover vet fmt check vuln install preview release-local clean

build:
	go build -trimpath -ldflags="-s -w" -o $(BIN) $(PKG)

test:
	go test -race -count=1 ./...

arch-test:
	go test -race -v ./tests/architecture/...

cover:
	go test -race -count=1 -coverprofile=coverage.out ./internal/... ./tests/architecture/...
	go tool cover -func=coverage.out | tail -n 1
	@rm -f coverage.out

vet:
	go vet ./...

fmt:
	gofmt -w .

check:
	@test -z "$$(gofmt -l .)" || (echo "Archivos sin formato gofmt:" && gofmt -l . && exit 1)
	go vet ./...
	go test -race -count=1 ./tests/architecture/...
	go test -race -count=1 -coverprofile=coverage.out ./internal/... ./tests/architecture/...
	@total=$$(go tool cover -func=coverage.out | awk '/^total:/ {gsub("%","",$$3); print $$3}'); \
		rm -f coverage.out; \
		echo "Cobertura global: $${total}%"; \
		awk -v cov="$$total" 'BEGIN { if (cov + 0 < 80.0) exit 1 }'

vuln:
	govulncheck ./...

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
	rm -f $(BIN) coverage.out
	rm -rf $(DIST)
