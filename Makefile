SRCPATH     := $(shell pwd)
TEST_SOURCES := $(shell cd $(SRCPATH) && go list ./...)
TEST_SOURCES_NO_CUCUMBER := $(shell cd $(SRCPATH) && go list ./... | grep -v test)
# Every scenario in algorand-sdk-testing runs: there is no tag list to keep in
# sync, so a scenario this SDK has no steps for fails the strict run below.
GODOG_FLAGS := -timeout 0s --godog.strict=true --godog.format=pretty --test.v
FEATURES_CLONE := .sdk-testing-features
GO_IMAGE := golang:$(subst go,,$(shell go version | cut -d' ' -f 3 | cut -d'.' -f 1,2))-bookworm

lint:
	GOTOOLCHAIN=auto go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.5.0 run -c .golangci.yml
	go vet -tags falcon ./...
	go vet ./...

fmt:
	go fmt ./...

generate:
	cd $(SRCPATH) && go generate ./logic

# Compile and link test binaries without running TestMain, which needs features.
build: generate
	cd $(SRCPATH) && go test -exec=true $(TEST_SOURCES)

test:
	go test -tags falcon $(TEST_SOURCES_NO_CUCUMBER)

unit: test/features
	go test -tags falcon $(TEST_SOURCES_NO_CUCUMBER)
	cd test && go test -tags falcon . $(GODOG_FLAGS) --godog.paths=features/unit

integration: test/features
	go test -tags falcon $(TEST_SOURCES_NO_CUCUMBER)
	cd test && go test -tags falcon . $(GODOG_FLAGS) --godog.paths=features/integration

# Download the feature files from algorand-sdk-testing (SDK_TESTING_URL and
# SDK_TESTING_BRANCH in .test-env) when they are missing. `make features`
# replaces them with a clean copy; `make harness` does the same before it
# starts the sandbox. The copy is staged and moved into place in one step, so
# a failed or interrupted download never leaves a partial test/features.
test/features:
	rm -rf $(FEATURES_CLONE) test/features.tmp
	set -a && . ./.test-env && set +a && \
	git clone --quiet --depth 1 --single-branch --branch "$$SDK_TESTING_BRANCH" "$$SDK_TESTING_URL" $(FEATURES_CLONE)
	cp -r $(FEATURES_CLONE)/features test/features.tmp
	mv test/features.tmp test/features
	rm -rf $(FEATURES_CLONE)

features:
	rm -rf test/features
	$(MAKE) test/features

display-all-go-steps:
	find test -name "*.go" | xargs grep "github.com/cucumber/godog" 2>/dev/null | cut -d: -f1 | sort | uniq | xargs grep -Eo "Step[(].[^\`]+" | awk '{sub(/:Step\(./,":")} 1' | sed -E 's/", [a-zA-Z0-9]+\)//g'

harness: features
	./test-harness.sh up

harness-down:
	./test-harness.sh down

docker-gosdk-build:
	echo "Building docker image from base $(GO_IMAGE)"
	docker build -t go-sdk-testing --build-arg GO_IMAGE="$(GO_IMAGE)" -f test/docker/Dockerfile $(shell pwd)

docker-gosdk-run:
	docker ps -a
	docker run -t --network host go-sdk-testing:latest

smoke-test-examples:
	cd "$(SRCPATH)/examples" && bash smoke_test.sh && cd -

docker-test: harness docker-gosdk-build docker-gosdk-run

ci-test: harness smoke-test-examples

.PHONY: test fmt ci-test unit integration features harness harness-down
