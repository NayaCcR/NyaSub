GO ?= go

.PHONY: build web test typecheck clean

build: web
	$(GO) build -trimpath -ldflags="-s -w" -o dist/nyasub ./cmd/nyasub

web:
	cd web && npm ci && npm run build

test:
	$(GO) test ./cmd/... ./internal/...

typecheck:
	cd web && npm run typecheck

clean:
	$(GO) clean

