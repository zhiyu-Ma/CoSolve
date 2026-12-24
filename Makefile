VERSION := $(shell git rev-parse --short=12 HEAD)
.PHONY: build web test test-e2e test-live release test-release
web:
	npm ci
	npm run build
build: web
	go build -trimpath -ldflags "-X main.version=$(VERSION)" -o collab .
test: web
	node --experimental-strip-types --test integration/relations.test.mjs
	python3 checks/schema.py
	go test -race -v ./...
test-e2e: build
	npm run e2e
test-live: build
	python3 integration/live.py
release: web
	python3 deploy/release.py $(VERSION)
test-release: release
	python3 integration/package_smoke.py dist $(VERSION)
	python3 -u integration/faults.py "$(CURDIR)/dist/collab"
