BINARY      := ocp
PKG         := ./cmd/ocp
VERSION     ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
PREFIX      ?= $(HOME)/.local/bin
DIST        := dist

# CGO desligado: binários estáticos e cross-compile sem toolchain de C.
export CGO_ENABLED := 0

LDFLAGS := -s -w -X main.version=$(VERSION)

PLATFORMS := darwin/amd64 darwin/arm64 linux/amd64 linux/arm64

.PHONY: all build install uninstall test vet fmt lint clean release help

all: build ## Compila o binário (padrão)

build: ## Compila ./ocp para a plataforma atual
	go build -ldflags '$(LDFLAGS)' -o $(BINARY) $(PKG)

install: build ## Instala o binário em $(PREFIX)
	@mkdir -p $(PREFIX)
	install -m 0755 $(BINARY) $(PREFIX)/$(BINARY)
	@echo "instalado em $(PREFIX)/$(BINARY)"
	@case ":$$PATH:" in \
	  *":$(PREFIX):"*) ;; \
	  *) echo "aviso: $(PREFIX) não está no PATH" ;; \
	esac

uninstall: ## Remove o binário de $(PREFIX)
	rm -f $(PREFIX)/$(BINARY)

test: ## Roda os testes
	go test ./...

vet: ## Roda o go vet
	go vet ./...

fmt: ## Formata o código
	gofmt -w .

lint: ## Confere formatação e roda o vet
	@out=$$(gofmt -l .); \
	if [ -n "$$out" ]; then echo "gofmt pendente em:"; echo "$$out"; exit 1; fi
	go vet ./...

release: ## Compila para darwin/linux em amd64/arm64 dentro de dist/
	@rm -rf $(DIST)
	@mkdir -p $(DIST)
	@for platform in $(PLATFORMS); do \
	  os=$${platform%/*}; arch=$${platform#*/}; \
	  name=$(BINARY)-$(VERSION)-$$os-$$arch; \
	  echo "-> $$name"; \
	  GOOS=$$os GOARCH=$$arch go build -ldflags '$(LDFLAGS)' -o $(DIST)/$$name/$(BINARY) $(PKG) || exit 1; \
	  tar -czf $(DIST)/$$name.tar.gz -C $(DIST)/$$name $(BINARY) || exit 1; \
	  rm -rf $(DIST)/$$name; \
	done
	@echo "artefatos em $(DIST)/"

clean: ## Remove binário e artefatos
	rm -rf $(BINARY) $(DIST)

help: ## Lista os alvos disponíveis
	@grep -hE '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) \
	  | awk 'BEGIN{FS=":.*?## "}{printf "  \033[36m%-12s\033[0m %s\n", $$1, $$2}'
