.PHONY: backend frontend seed

backend:
	@cd backend && set -a && . ./.env && set +a && go run ./cmd/server

frontend:
	@cd frontend && npx expo start --android

seed:
	@cd backend && set -a && . ./.env && set +a && go run ./cmd/seed
