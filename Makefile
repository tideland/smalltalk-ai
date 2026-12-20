.PHONY: test test-chrome

test:
	go test ./...
	npm --prefix frontend run check
	npm --prefix frontend test -- --project=chromium

test-chrome:
	PLAYWRIGHT_CHROMIUM_CHANNEL=chrome $(MAKE) test

# Use a fresh directory to keep previously distributed initial projects intact.
DIST_DIR ?= dist
.PHONY: distribution
distribution:
	mkdir "$(DIST_DIR)"
	go build -o "$(DIST_DIR)/stai" ./cmd/stai
	"$(DIST_DIR)/stai" --export-demobank "$(DIST_DIR)/DemoBank.db"

# Refresh the runnable pair without removing launch scripts or other files.
.PHONY: dist
dist:
	npm --prefix frontend run build
	@set -eu; \
	mkdir -p "$(DIST_DIR)"; \
	tmp=$$(mktemp -d "$(DIST_DIR)/.build.XXXXXX"); \
	trap 'rm -rf "$$tmp"' EXIT; \
	$(MAKE) distribution DIST_DIR="$$tmp/release"; \
	if test -e "$(DIST_DIR)/stai" || test -e "$(DIST_DIR)/DemoBank.db"; then \
		backup=$$(mktemp -d "$(DIST_DIR)/before-update.XXXXXX"); \
		for file in stai DemoBank.db; do \
			if test -e "$(DIST_DIR)/$$file"; then cp -p "$(DIST_DIR)/$$file" "$$backup/"; fi; \
		done; \
		echo "Previous distribution saved in $$backup"; \
	fi; \
	mv "$$tmp/release/DemoBank.db" "$(DIST_DIR)/DemoBank.db"; \
	mv "$$tmp/release/stai" "$(DIST_DIR)/stai"
