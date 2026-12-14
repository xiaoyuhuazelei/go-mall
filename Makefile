APP := mall
BIN := bin/$(APP)
CONFIG := config/config.yaml

.PHONY: run build tidy test lint clean docker-up docker-down

run:
	go run ./cmd/api -config $(CONFIG)

build:
	go build -o $(BIN) ./cmd/api

tidy:
	go mod tidy

test:
	go test ./... -count=1

lint:
	golangci-lint run ./...

docker-up:
	docker compose -f deploy/docker-compose.yml up -d --build

docker-down:
	docker compose -f deploy/docker-compose.yml down

clean:
	rm -rf bin logs coverage.out
