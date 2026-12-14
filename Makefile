.PHONY: backend-test backend-build frontend-build up down

backend-test:
	cd backend && go test -v -race ./...

backend-build:
	cd backend && go build -o bin/widebench-server ./cmd/server

frontend-build:
	cd frontend && npm install && npm run build

up:
	docker compose up --build -d

down:
	docker compose down

