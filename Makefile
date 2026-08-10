.PHONY: install dev dev-backend dev-frontend check test build binary clean compose-config compose-up compose-down deploy backup health verify-backup restore-backup

install:
	cd frontend && if [ -f package-lock.json ]; then npm ci --no-audit --no-fund; else npm install --no-audit --no-fund; fi

dev:
	@set -e; \
	(cd backend && $(MAKE) run-dev) & backend_pid=$$!; \
	trap 'kill $$backend_pid 2>/dev/null || true' EXIT INT TERM; \
	cd frontend && npm run dev

dev-backend:
	cd backend && $(MAKE) run-dev

dev-frontend:
	cd frontend && npm run dev

check:
	cd frontend && npm run check

test:
	cd backend && $(MAKE) test
	cd frontend && npm run check

build:
	cd frontend && if [ -f package-lock.json ]; then npm ci --no-audit --no-fund; else npm install --no-audit --no-fund; fi
	cd frontend && npm run check && npm run build
	rm -rf backend/cmd/server/webdist
	mkdir -p backend/cmd/server/webdist
	cp -R frontend/dist/. backend/cmd/server/webdist/
	cd backend && $(MAKE) build

binary: build

clean:
	cd backend && $(MAKE) clean
	rm -rf frontend/dist frontend/node_modules

compose-config:
	docker compose config --quiet

compose-up:
	docker compose -f compose.yaml -f compose.dev.yaml up -d --build

compose-down:
	docker compose down

deploy:
	./deploy.sh

backup:
	./ops/backup.sh

health:
	./ops/check-production.sh

verify-backup:
	@test -n "$(PATH)" || (echo 'usage: make verify-backup PATH=/app/data/backups/neworigami-...' >&2; exit 2)
	docker compose exec -T app neworigami verify-backup "$(PATH)"

restore-backup:
	@test -n "$(PATH)" || (echo 'usage: make restore-backup PATH=/app/data/backups/neworigami-...' >&2; exit 2)
	docker compose stop app
	docker compose run --rm --no-deps app restore-backup "$(PATH)"
	docker compose start app
