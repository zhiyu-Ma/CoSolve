VERSION := $(shell git rev-parse --short=12 HEAD)
.PHONY: build web test test-e2e test-live release test-release
web:
	npm ci
	npm run build
build: web
	go build -trimpath -ldflags "-X main.version=$(VERSION)" -o collab .
test: web
	npm test
	python3 checks/schema.py
	python3 -m unittest integration.deploy_test
	mkdir -p .local
	go test -race -v -coverpkg=./... -coverprofile=.local/go.cover ./...
	go tool cover -func=.local/go.cover > .local/go-functions.txt
	awk '/^total:/ {print; ok = ($$3 + 0 >= 80)} END {exit !ok}' .local/go-functions.txt
test-e2e: build
	npm run e2e
test-live: build
	python3 integration/live.py
release: web
	python3 deploy/release.py $(VERSION)
test-release: release
	python3 integration/package_smoke.py dist $(VERSION)
	python3 -u integration/faults.py "$(CURDIR)/dist/collab"
