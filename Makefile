DATABASE_URL ?= postgres://socel:socel@localhost:5432/socel?sslmode=disable&connect_timeout=5
export DATABASE_URL

.PHONY: up down run test

up:
	docker compose up -d --wait

down:
	docker compose down

run:
	go build -o bin/api ./cmd/api
	./bin/api

test:
	go test -race ./...