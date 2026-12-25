.PHONY: generate dev build i18n-check i18n-merge i18n-extract check test-postgres test-e2e
generate:
	go run github.com/a-h/templ/cmd/templ@v0.3.1118 generate -path internal/web
	tailwindcss -i internal/web/input.css -o internal/web/assets/app.css --minify

i18n-extract:
	go run ./cmd/catalog extract

i18n-merge:
	go run ./cmd/catalog merge

i18n-check:
	go run ./cmd/catalog check

dev:
	go run ./cmd/server

build: generate
	go build -o bin/amigo ./cmd/server

test-e2e:
	go test -count=1 ./cmd/server -run TestFamily

test-postgres:
	@test -n "$$TEST_POSTGRES_DSN" || (echo "Set TEST_POSTGRES_DSN to a disposable PostgreSQL database"; exit 1)
	go test -count=1 -p 1 ./... -run Postgres

check: generate i18n-check
	go vet ./...
	go test ./...
	go test -race ./...

.PHONY: test-staging
test-staging:
	sh deploy/smoke.sh
