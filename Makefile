GO ?= go
PLATFORMS := linux-amd64 linux-arm64 darwin-amd64 darwin-arm64 windows-amd64 windows-arm64

.PHONY: dev build package

dev:
	$(GO) run . -dev

build:
	mkdir -p bin
	@target=bin/server; \
	if [ "$$($(GO) env GOOS)" = windows ]; then target=bin/server.exe; fi; \
	$(GO) build -trimpath -o "$$target" .

package:
	@set -eu; \
	name=$$(jq -er .name plugin.json); \
	version=$$(jq -er .version plugin.json); \
	output="$(CURDIR)/dist"; \
	staging=$$(mktemp -d); \
	trap 'rm -rf "$$staging"' EXIT; \
	mkdir -p "$$output"; \
	for platform in $(PLATFORMS) any; do \
		bundle="$$staging/$$platform"; \
		mkdir -p "$$bundle"; \
		cp plugin.json mcp.json LICENSE "$$bundle/"; \
		cp -R skills "$$bundle/"; \
		if [ -d assets ]; then cp -R assets "$$bundle/"; fi; \
		if [ "$$platform" != any ]; then \
			os=$${platform%-*}; arch=$${platform#*-}; \
			mkdir "$$bundle/bin"; \
			target="$$bundle/bin/server"; \
			if [ "$$os" = windows ]; then \
				target="$$target.exe"; \
				sed 's@"./bin/server"@"./bin/server.exe"@' mcp.json > "$$bundle/mcp.json"; \
			fi; \
			CGO_ENABLED=0 GOOS="$$os" GOARCH="$$arch" $(GO) build -trimpath -buildvcs=false -o "$$target" .; \
		fi; \
		archive="$$staging/$$name-$$version-$$platform.zip"; \
		find "$$bundle" -type d -exec chmod 0755 {} +; \
		find "$$bundle" -type f -exec chmod 0644 {} +; \
		find "$$bundle" -type f -path '*/bin/server*' -exec chmod 0755 {} +; \
		TZ=UTC find "$$bundle" -exec touch -t 202001010000.00 {} +; \
		(cd "$$bundle" && find . -type f | sed 's|^\./||' | LC_ALL=C sort | TZ=UTC zip -q -X -@ "$$archive"); \
		mv "$$archive" "$$output/"; \
	done
