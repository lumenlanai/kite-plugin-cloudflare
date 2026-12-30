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
		(cd "$$bundle" && zip -q -r "$$archive" .); \
		mv "$$archive" "$$output/"; \
	done
