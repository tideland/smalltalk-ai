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
