GO ?= go

.PHONY: build web test typecheck clean

build: web
	$(GO) build -trimpath -ldflags="-s -w" -o dist/nyasub ./cmd/nyasub

web:
	cd web && pnpm install --frozen-lockfile && pnpm build

test:
	$(GO) test ./cmd/... ./internal/...

typecheck:
	cd web && pnpm typecheck

clean:
	$(GO) clean
