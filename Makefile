.PHONY: up down logs test

up:
	docker compose up --build -d

down:
	docker compose down

logs:
	docker compose logs -f runner go-target java-target python-target

test:
	cd runner && go test -cover ./...
	cd targets/go && go test -cover ./...
	cd targets/java && mvn test
	cd targets/python && uv run pytest
