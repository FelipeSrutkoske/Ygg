INSTALL_DIR ?= $(HOME)/.local/bin

.PHONY: test vet

test:
	go test -race ./...

vet:
	go vet ./...

.PHONY: install
install: ## Instalar a CLI no diretório do usuário
	@mkdir -p "$(INSTALL_DIR)"
	@set -eu; \
		echo "Compilando ygg..."; \
		stage=$$(mktemp -d "$(INSTALL_DIR)/.ygg-install.XXXXXX"); \
		trap 'rm -rf "$$stage"' EXIT; \
		go build -trimpath -o "$$stage/ygg" .; \
		"$$stage/ygg" --version; \
		mv -f "$$stage/ygg" "$(INSTALL_DIR)/ygg"; \
		echo "Instalado em $(INSTALL_DIR)/ygg"
