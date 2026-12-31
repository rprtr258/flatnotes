.PHONY: run
run:
	make frontend
	mkdir -p data
	go run ./cmd/wp/main.go --dir data

.PHONY: watch
watch:
	DEBUG=1 go tool reflex --decoration=none --start-service -v -r '\.(html|go|vue|css|scss|ts|Makefile)$$' -R '/dist/' -R 'node_modules/' -- make run

.PHONY: frontend
frontend:
	bun install --frozen-lockfile
	bun run typecheck
	bun run build

.PHONY: ci
ci: typecheck lint test
	bun test

.PHONY: typecheck
typecheck:
	bun run typecheck

.PHONY: lint
lint:
	bun run lint
	golangci-lint run -c .golangci.yml ./...

.PHONY: format
format:
	golangci-lint fmt -c .golangci.yml ./...

.PHONY: test
test:
	go test -coverprofile=profile.out -coverpkg=./internal/... ./...

.PHONY: cov
cov: test
	go tool cover -html=profile.out -o coverage.html
