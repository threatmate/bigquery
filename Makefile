# CI runs these targets, so a local run checks the same things CI does.

export CGO_ENABLED ?= 0
# The test package (./test) needs a real BigQuery project and skips itself when CI is non-empty.
# Setting CI here keeps a local `make test` off BigQuery, as CI is. `override` and `or` also
# catch an empty CI (`CI= make test`, `make test CI=`), which ?= would let through.
override CI := $(or $(CI),1)
export CI

.PHONY: all
all: cicd-build

.PHONY: clean
clean:
	go clean

# Runs go vet and the unit tests.
.PHONY: test
test:
	go vet ./...
	go test -cover ./...

# Installs the tools pinned in go.install (staticcheck), then runs staticcheck.
.PHONY: staticcheck
staticcheck:
	grep -v '^[[:space:]]*$$' go.install | xargs -n1 go install
	staticcheck ./...

.PHONY: format
format:
	go fmt ./...

# Builds every package.
.PHONY: cicd-build
cicd-build:
	go build ./...
