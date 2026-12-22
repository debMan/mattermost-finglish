.PHONY: all test check bundle

all: bundle

test:
	go test ./...

check: test
	go vet ./...

bundle:
	sh scripts/package.sh

.PHONY: smoke
smoke:
	sh scripts/smoke.sh
