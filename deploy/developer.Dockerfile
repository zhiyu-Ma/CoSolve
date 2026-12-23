# Build with deploy/dev_image.py. The context contains no user checkout or credentials.
FROM node:24-bookworm
ENV PATH="/usr/local/go/bin:${PATH}" GOMAXPROCS=2 GOMEMLIMIT=750MiB \
    GOMODCACHE=/opt/gomod GOCACHE=/opt/gobuild GOTOOLCHAIN=local \
    npm_config_cache=/opt/npm-cache PLAYWRIGHT_BROWSERS_PATH=/opt/browsers
WORKDIR /opt/cosolve
COPY go-linux.tgz .
RUN tar -xzf go-linux.tgz -C /usr/local && go version
COPY go.mod go.sum ./
COPY modules/ /opt/modules/
RUN GOPROXY=file:///opt/modules,https://proxy.golang.org go mod download && go mod verify && \
    go build modernc.org/sqlite github.com/gofrs/flock golang.org/x/crypto/bcrypt net/http
COPY package.json package-lock.json ./
RUN npm ci --ignore-scripts --no-audit --no-fund && \
    sed -i 's|http://deb.debian.org|https://deb.debian.org|g' /etc/apt/sources.list.d/debian.sources && \
    node node_modules/playwright/cli.js install --with-deps --only-shell chromium
COPY selfcheck.sh /usr/local/bin/cosolve-check
RUN chmod 755 /usr/local/bin/cosolve-check
WORKDIR /work
