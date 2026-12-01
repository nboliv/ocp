BINARY      := ocp
PKG         := ./cmd/ocp
VERSION     ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
PREFIX      ?= $(HOME)/.local/bin
DIST        := dist
FUZZTIME    ?= 20s

# CGO off: static binaries and cross-compilation with no C toolchain.
export CGO_ENABLED := 0

LDFLAGS := -s -w -X main.version=$(VERSION)

PLATFORMS := darwin/amd64 darwin/arm64 linux/amd64 linux/arm64

.PHONY: all build install uninstall test vet fmt lint fix fix-check docs model fuzz clean release help

all: build ## Build the binary (default)

build: ## Build ./ocp for the current platform
	go build -ldflags '$(LDFLAGS)' -o $(BINARY) $(PKG)

install: build ## Install the binary into $(PREFIX)
	@mkdir -p $(PREFIX)
	install -m 0755 $(BINARY) $(PREFIX)/$(BINARY)
	@echo "installed at $(PREFIX)/$(BINARY)"
	@case ":$$PATH:" in \
	  *":$(PREFIX):"*) ;; \
	  *) echo "warning: $(PREFIX) is not on your PATH" ;; \
	esac

uninstall: ## Remove the binary from $(PREFIX)
	rm -f $(PREFIX)/$(BINARY)

test: ## Run the tests
	go test ./...

vet: ## Run go vet
	go vet ./...

fmt: ## Format the code
	gofmt -w .

lint: ## Check formatting and run go vet
	@out=$$(gofmt -l .); \
	if [ -n "$$out" ]; then echo "gofmt pending in:"; echo "$$out"; exit 1; fi
	go vet ./...

docs: ## Check the documentation against the code
	go run ./scripts/check-docs

model: ## Run the TLA+/TLC isolation model and its leak counterexamples (needs java)
	./scripts/tla-isolation.sh

fix: ## Apply Go modernizers to the scoped packages
	./scripts/go-fix.sh apply

fix-check: ## Check Go modernizers in the scoped packages
	./scripts/go-fix.sh check

fuzz: ## Fuzz the isolation guard and the frontmatter parser (short, CI-shaped)
	go test -run=^$$ -fuzz=FuzzValidateName        -fuzztime=$(FUZZTIME) ./internal/profile
	go test -run=^$$ -fuzz=FuzzParseFrontmatter    -fuzztime=$(FUZZTIME) ./internal/profile
	go test -run=^$$ -fuzz=FuzzSetFrontmatterField -fuzztime=$(FUZZTIME) ./internal/profile

release: ## Build for darwin/linux on amd64/arm64 into dist/, with checksums
	@rm -rf $(DIST)
	@mkdir -p $(DIST)
	@for platform in $(PLATFORMS); do \
	  os=$${platform%/*}; arch=$${platform#*/}; \
	  name=$(BINARY)-$(VERSION)-$$os-$$arch; \
	  echo "-> $$name"; \
	  GOOS=$$os GOARCH=$$arch go build -trimpath -ldflags '$(LDFLAGS)' -o $(DIST)/$$name/$(BINARY) $(PKG) || exit 1; \
	  cp LICENSE README.md $(DIST)/$$name/ || exit 1; \
	  tar -czf $(DIST)/$$name.tar.gz -C $(DIST)/$$name . || exit 1; \
	  rm -rf $(DIST)/$$name; \
	done
	@cd $(DIST) && shasum -a 256 *.tar.gz > SHA256SUMS
	@echo "artifacts in $(DIST)/"

clean: ## Remove the binary and the artifacts
	rm -rf $(BINARY) $(DIST)

help: ## List the available targets
	@grep -hE '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) \
	  | awk 'BEGIN{FS=":.*?## "}{printf "  \033[36m%-12s\033[0m %s\n", $$1, $$2}'
