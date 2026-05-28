DSN ?= postgres://postgres:postgres@localhost:5432/llmobs?sslmode=disable
CHAT_MIGRATIONS := backend/internal/chat/repository/migrations
OBS_MIGRATIONS  := backend/internal/ingestion/repository/migrations

.PHONY: help up down logs ps migrate-up migrate-down sqlc build test vet tidy psql demo

help: ## Show this help
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN{FS=":.*?## "}{printf "  \033[36m%-14s\033[0m %s\n", $$1, $$2}'

up: ## Start the full stack (docker compose, builds images)
	docker compose up -d --build

down: ## Stop the stack and remove volumes
	docker compose down -v

logs: ## Tail all service logs
	docker compose logs -f

ps: ## Show running services
	docker compose ps

migrate-up: ## Apply migrations to $(DSN)
	goose -dir $(CHAT_MIGRATIONS) -table goose_chat postgres "$(DSN)" up
	goose -dir $(OBS_MIGRATIONS) -table goose_obs postgres "$(DSN)" up

migrate-down: ## Roll back the last migration in each schema
	goose -dir $(OBS_MIGRATIONS) -table goose_obs postgres "$(DSN)" down
	goose -dir $(CHAT_MIGRATIONS) -table goose_chat postgres "$(DSN)" down

sqlc: ## Regenerate sqlc code
	cd backend && sqlc generate

build: ## Build all Go binaries
	go -C backend build ./...

test: ## Run Go tests
	go -C backend test ./...

vet: ## Vet Go code
	go -C backend vet ./...

tidy: ## Tidy go.mod
	go -C backend mod tidy

psql: ## Open a psql shell in the postgres container
	docker compose exec postgres psql -U postgres -d llmobs

demo: ## Run the scripted API walkthrough (stack must be up)
	bash scripts/demo.sh
