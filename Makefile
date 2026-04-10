.PHONY: fmt vet lint test check build hooks

fmt:
	goimports -w .

vet:
	go vet ./...

lint:
	golangci-lint run

test:
	go test ./... -v -race

check: fmt vet lint test

build:
	go build -o triqui .

hooks:
	@mkdir -p .git/hooks
	@cp scripts/pre-commit .git/hooks/pre-commit
	@chmod +x .git/hooks/pre-commit
	@echo "pre-commit hook installed"
