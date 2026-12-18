.PHONY: compose-up compose-down migrate-up migrate-down go-test go-vet openapi-lint docs-dev docs-build web-build verify

COMPOSE_FILE := deploy/compose/docker-compose.yml
DATABASE_URL ?= postgres://apiplat:apiplat_dev@localhost:5432/apiplat?sslmode=disable

compose-up:
	docker compose -f $(COMPOSE_FILE) up -d

compose-down:
	docker compose -f $(COMPOSE_FILE) down

migrate-up:
	psql "$(DATABASE_URL)" -f migrations/000001_init.up.sql

migrate-down:
	psql "$(DATABASE_URL)" -f migrations/000001_init.down.sql

go-test:
	bash scripts/go-check.sh test

go-vet:
	bash scripts/go-check.sh vet

openapi-lint:
	@echo "建议使用 Redocly / Spectral 校验 apis/openapi/*.yaml（例如：npx @redocly/cli lint apis/openapi/*.yaml）"
	npx --yes @redocly/cli lint apis/openapi/dispatch.openapi.yaml apis/openapi/ecommerce.openapi.yaml apis/openapi/platform.openapi.yaml

docs-dev:
	npm run dev:docs

docs-build:
	npm run build:docs

web-build:
	npm run build:web

verify:
	bash scripts/verify-scaffold.sh
