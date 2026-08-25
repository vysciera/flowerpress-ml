.PHONY: run run-dev test build clean

run:
	@set -a; if [ -f .env ]; then . ./.env; fi; set +a; go run ./cmd/server

run-dev:
	@printf "development login: dev / flowerpress123\n"
	@set -a; if [ -f .env ]; then . ./.env; fi; set +a; \
	APP_ENV=development DEV_SEED_USER=1 DEV_FRONTEND_URL=$${DEV_FRONTEND_URL:-http://localhost:5173} go run ./cmd/server

test:
	@test -z "$$(gofmt -l cmd internal)" || (echo "Run gofmt on:"; gofmt -l cmd internal; exit 1)
	CGO_ENABLED=1 go test ./...
	CGO_ENABLED=1 go vet ./...

build:
	mkdir -p bin
	CGO_ENABLED=1 go build -trimpath -ldflags="-s -w" -o bin/neworigami ./cmd/server

clean:
	rm -rf bin
