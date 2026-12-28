.PHONY: check test bench

# Vet must fail on diagnostics even when GOFLAGS requests JSON.
check:
	@files=$$(gofmt -l .) || exit 1; \
	if [ -n "$$files" ]; then echo "$$files"; exit 1; fi
	go mod tidy -diff
	go vet -json=false ./...

test:
	go test -timeout 120s ./...
	go test -timeout 120s -race -cover ./...

bench:
	go test -timeout 120s -bench=. -benchmem ./...
