APP      := Mohtaat
PLATFORM ?= darwin/universal
APP_PATH := build/bin/$(APP).app
DIST     := dist
VERSION  ?= $(shell git describe --tags --always 2>/dev/null || echo dev)
DMG      := $(DIST)/$(APP).dmg

# Optional signing / notarization (set via env or make args)
#   SIGN_ID=Developer ID Application: Your Name (TEAMID)
#   APPLE_ID, TEAM_ID, APP_PASSWORD (app-specific password)
SIGN_ID      ?=
APPLE_ID     ?=
TEAM_ID      ?=
APP_PASSWORD ?=

audit-cli:
	go run ./scripts/auditcli

.PHONY: audit-cli help dev test build package dmg sign notarize sign-release release clean

help:
	@echo "make dev        - run in wails dev mode"
	@echo "make audit-cli  - run the audit engine in the terminal (no admin)"
	@echo "make test       - run Go tests"
	@echo "make build      - build $(APP).app ($(PLATFORM))"
	@echo "make dmg        - build app and create $(DMG) with hdiutil"
	@echo "make sign       - codesign the app (needs SIGN_ID)"
	@echo "make notarize   - notarize + staple the DMG (needs APPLE_ID, TEAM_ID, APP_PASSWORD)"
	@echo "make sign-release - sign app, dmg, sign dmg, notarize"
	@echo "make release    - tag, build universal DMG, publish GitHub release (scripts/release.sh)"
	@echo "make clean      - remove build output and $(DIST)"

dev:
	wails dev

test:
	go test ./...

build:
	wails build -platform $(PLATFORM) -clean -ldflags "-X main.version=$(VERSION)"

sign: build
	@test -n "$(SIGN_ID)" || (echo "SIGN_ID is required" && exit 1)
	codesign --deep --force --options runtime --timestamp --sign "$(SIGN_ID)" $(APP_PATH)

# Packages whatever is currently in build/bin (signed or not) into a styled DMG.
# Background art lives in build/dmg/ (regenerate: python3 scripts/make-dmg-background.py)
package:
	scripts/make-dmg.sh $(APP_PATH) $(DMG) $(APP)

dmg: build package

notarize:
	@test -n "$(APPLE_ID)" -a -n "$(TEAM_ID)" -a -n "$(APP_PASSWORD)" || (echo "APPLE_ID, TEAM_ID, APP_PASSWORD are required" && exit 1)
	xcrun notarytool submit $(DMG) --apple-id "$(APPLE_ID)" --team-id "$(TEAM_ID)" --password "$(APP_PASSWORD)" --wait
	xcrun stapler staple $(DMG)

# Signed + notarized DMG: sign app -> package -> sign dmg -> notarize
sign-release: sign package
	codesign --sign "$(SIGN_ID)" $(DMG)
	$(MAKE) notarize

# Tag, build the universal DMG and publish a GitHub release (see scripts/release.sh)
release:
	@scripts/release.sh

clean:
	rm -rf build/bin $(DIST)
