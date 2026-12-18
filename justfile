alias s := start
alias l := lint
alias t := test
alias c := check
alias fn := format-nix

alias fc := format-client
alias lc := lint-client

alias e2e := test-e2e
alias bd := build-docker
alias bc := build-cli
alias r := release

default:
    just --list

# ---------- client ----------

# format the client code
format-client:
    (cd client && npm run format)

# format & lint the client code
lint-client:
    (cd client && npm run lint:fix)

# run the client test suite (Vitest via vite-plus)
test-client:
    (cd client && npm test)

# ---------- server ----------

# format the server code
format-server:
    (cd server && go fmt ./...)

# format & lint the server code
lint-server: format-server
    (cd server && golangci-lint run ./...)

# run the server test suite with coverage and a per-function summary
test-server:
    (cd server && mkdir -p coverage && go test -race -count=1 -shuffle=on ./... -coverprofile=coverage/coverage.out -covermode=atomic)
    (cd server && go tool cover -func=coverage/coverage.out && go tool cover -html=coverage/coverage.out -o coverage/coverage.html)

# run the end-to-end smoke test against the built server binary (build tag `e2e`; excluded from `test`)
test-e2e:
    (cd server && go test -tags e2e -count=1 -timeout=5m ./e2e/...)

# ---------- common ----------

# start the client and server
start:
    hivemind

# format both the client and the server
format: format-client format-server

# format & lint both the client and the server
lint: lint-client lint-server

# run both the client and server test suites
test: test-client test-server

# check formatting and lint without modifying files
check: lint test

# install the repository git hooks (pre-push runs `just check`)
install-hooks:
    git config core.hooksPath .githooks

# format the nix code
format-nix:
   nixfmt ./*.nix

# build the docker image
build-docker:
    nix build .#docker
    docker load -i result
    rm -rf result

# build the cli binary
build-cli:
    nix build .#cli

# build the cli for all release targets
build-cli-all:
    nix build .#cli-release

# build all release archives
build-release:
    nix build .#release-assets

# tag and push a release; the GitHub workflow builds and publishes the assets
release version:
    chmod +x ./scripts/release.sh
    ./scripts/release.sh "{{version}}"
