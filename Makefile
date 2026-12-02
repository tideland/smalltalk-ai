.PHONY: test test-chrome

test:
	go test ./...
	npm --prefix frontend run check
	npm --prefix frontend test -- --project=chromium

test-chrome:
	PLAYWRIGHT_CHROMIUM_CHANNEL=chrome $(MAKE) test
