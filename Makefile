SERVICE_DIR := services/api
API_BASE_URL ?= http://localhost:18080
SITE_URL ?= https://www.twilightlog.com

.PHONY: api-run api-build api-test api-vet api-fmt migrate-up migrate-down migrate-status compose-up compose-down compose-ps compose-prod-up compose-prod-down compose-prod-ps seed frontend-install frontend-typecheck frontend-build

api-run:
	cd $(SERVICE_DIR) && go run ./cmd/api

api-build:
	cd $(SERVICE_DIR) && go build ./...

api-test:
	cd $(SERVICE_DIR) && go test ./...

api-vet:
	cd $(SERVICE_DIR) && go vet ./...

api-fmt:
	cd $(SERVICE_DIR) && gofmt -w .

migrate-up:
	cd $(SERVICE_DIR) && go run ./cmd/migrate up

migrate-down:
	cd $(SERVICE_DIR) && go run ./cmd/migrate down

migrate-status:
	cd $(SERVICE_DIR) && go run ./cmd/migrate status

seed:
	cd $(SERVICE_DIR) && go run ./cmd/seed $(if $(BULK),-bulk $(BULK),)

compose-up:
	docker compose -f infra/compose/docker-compose.dev.yml --env-file .env up -d --build

compose-down:
	docker compose -f infra/compose/docker-compose.dev.yml --env-file .env down

compose-ps:
	docker compose -f infra/compose/docker-compose.dev.yml --env-file .env ps

compose-prod-up:
	docker compose -f infra/compose/docker-compose.prod.yml --env-file .env.production up -d --build

compose-prod-down:
	docker compose -f infra/compose/docker-compose.prod.yml --env-file .env.production down

compose-prod-ps:
	docker compose -f infra/compose/docker-compose.prod.yml --env-file .env.production ps

frontend-install:
	pnpm install

frontend-typecheck:
	pnpm -r typecheck

frontend-build:
	API_BASE_URL=$(API_BASE_URL) SITE_URL=$(SITE_URL) pnpm -r build
