VERSION := $(shell cat VERSION)
# What a build here says it is: the newest release tag this checkout has (v0.42.8 → 0.42.8), as the release builds and
# the iPhone app number it; VERSION in a copy without tags. VERSION itself stays the floor the release workflow counts from.
BUILD_VERSION := $(or $(patsubst v%,%,$(firstword $(shell git tag --list 'v*' --merged HEAD --sort=-v:refname 2>/dev/null | grep -E '^v[0-9]+\.[0-9]+\.[0-9]+$$'))),$(VERSION))
COMPOSE_FILES := compose.yaml $(wildcard stacks/*/compose.yaml)
# One project per category, run from the homelab folder.
CATEGORY_FILES := $(wildcard compose/*.yaml)

# The page every Go build carries (web/web.go): built from web/src, never
# committed, and again only when its sources are newer. app.js is written
# last, so its time stands for style.css too.
PAGE := web/dist/app.js
$(PAGE): $(shell find web/src -type f) web/build.mjs web/styles.mjs node_modules/.package-lock.json
	node web/build.mjs
node_modules/.package-lock.json: package-lock.json
	npm ci --silent
	@touch $@

.PHONY: build test lint check coverage music-pins music-pins-check security compose-config app app-check screenshots frontend frontend-check app-smoke redesign phone-finance-wasm phone-finance-page phone-finance-framework help

build: $(PAGE) phone-finance-page
	go build -trimpath -ldflags "-s -w -X main.version=$(BUILD_VERSION)" -o bin/homelab ./cmd/homelab

test: $(PAGE)
	go test ./...
	python3 -m unittest discover -s tools/media/tests

lint: $(PAGE)
	@test -z "$$(gofmt -l app cmd internal mobile test testdata web)" || (gofmt -l app cmd internal mobile test testdata web; exit 1)
	go vet ./...
	go vet -tags forreal ./...
	python3 -m py_compile tools/media/*.py
	bash -n homelab dockerfiles/npm-crowdsec/homelab-init.sh app/packaging/appimage.sh app/packaging/appimage-smoke.sh scripts/verify-mac-live.sh scripts/obsidian-device.sh scripts/signing-cert.sh
	sh -n install.sh

# What CI runs: formatting, vet, tests, and the catalog/docs validation.
check: lint test
	go run ./cmd/homelab --root . validate

# Finances' projection on a phone that keeps a member's Finances sealed
# (mobile/finance, docs/Private Finances.md): the same Go the
# computer runs, built for the phone. phone-finance-wasm builds the web
# page's finance.wasm, says its size (over 4 MB compressed is the owner's
# call), and runs the golden views under it with Node; the environment is
# kept small, as Go's WebAssembly runner refuses a large one.
PHONE_WASM_LIMIT := 4194304
phone-finance-wasm:
	@mkdir -p bin
	GOOS=js GOARCH=wasm go build -trimpath -ldflags "-s -w" -o bin/finance.wasm ./cmd/financewasm
	@raw=$$(wc -c < bin/finance.wasm); gz=$$(gzip -9 -c bin/finance.wasm | wc -c); \
	  echo "finance.wasm: $$raw bytes, $$gz gzip-compressed"; \
	  if [ -n "$$GITHUB_STEP_SUMMARY" ]; then echo "**finance.wasm:** $$raw bytes, $$gz compressed (gzip -9)" >> "$$GITHUB_STEP_SUMMARY"; fi; \
	  if [ $$gz -gt $(PHONE_WASM_LIMIT) ]; then echo "over 4 MB compressed: ask the owner first (private-finances.md 3.2)"; exit 1; fi
	env -i HOME="$$HOME" PATH="$$(go env GOROOT)/lib/wasm:$$PATH" GOCACHE="$$(go env GOCACHE)" GOMODCACHE="$$(go env GOMODCACHE)" \
	  GOPATH="$$(go env GOPATH)" GOTOOLCHAIN="$$(go env GOTOOLCHAIN)" GOOS=js GOARCH=wasm go test -count=1 ./mobile/finance

# phone-finance-page puts the same projection in the page homelab serve
# gives phones (web/dist, not committed: every build of the CLI makes it),
# with the Go runner's own wasm_exec.js, for a member's private Finances.
phone-finance-page:
	GOOS=js GOARCH=wasm go build -trimpath -ldflags "-s -w" -o web/dist/finance.wasm ./cmd/financewasm
	cat "$$(go env GOROOT)/lib/wasm/wasm_exec.js" > web/dist/wasm_exec.js

# phone-finance-framework binds the same package for the iPhone app with
# gomobile (on a Mac with Xcode, gomobile and gobind installed), in a new
# module of its own under bin/ each time, so go.mod gains nothing, and says
# the sizes: the whole xcframework, the iPhone's own part, and that part's
# code and data, which is what an app ships once its link drops the debug
# information (Apple's strip can't read Go's archive, so size counts it).
MOBILE_VERSION := v0.0.0-20261011034528-197770444867
phone-finance-framework:
	@mkdir -p bin
	@d=$$(mktemp -d "$$PWD/bin/bind.XXXXXX") && cd "$$d" && echo "binding in $$d" && \
	  go mod init example.invalid/bind && \
	  go mod edit -require=github.com/Snooper42/homelab-wizard@v0.0.0 -replace=github.com/Snooper42/homelab-wizard=../.. && \
	  printf 'package bind\n\nimport (\n\t_ "github.com/Snooper42/homelab-wizard/mobile/finance"\n\t_ "golang.org/x/mobile/bind"\n)\n' > bind.go && \
	  go get golang.org/x/mobile@$(MOBILE_VERSION) && go mod tidy && \
	  gomobile bind -target=ios,iossimulator,macos -trimpath -ldflags "-s -w" -o HomelabFinance.xcframework github.com/Snooper42/homelab-wizard/mobile/finance && \
	  all=$$(du -sk HomelabFinance.xcframework | cut -f1) && \
	  lib=$$(find HomelabFinance.xcframework/ios-arm64 -type f -name HomelabFinance | head -1) && \
	  dev=$$(wc -c < "$$lib") && \
	  shipped=$$(xcrun size -m "$$lib" | awk '/^Segment/ {seg = $$2} /Section/ { if ($$0 ~ /\(__DWARF/ || seg ~ /^__DWARF/) next; n = $$NF; if (n ~ /^[0-9]+$$/) s += n } END {print s + 0}') && \
	  if [ "$$shipped" -le 0 ]; then echo "size counted no code in $$lib: the count is wrong, not the framework"; exit 1; fi && \
	  echo "HomelabFinance.xcframework: $$all KB in all; the iPhone's part $$dev bytes, $$shipped of it code and data (what an app ships, without debug info)" && \
	  if [ -n "$$GITHUB_STEP_SUMMARY" ]; then echo "**HomelabFinance.xcframework:** $$all KB in all; the iPhone's part $$dev bytes, $$shipped of it code and data (what an app ships)" >> "$$GITHUB_STEP_SUMMARY"; fi && \
	  mkdir -p ../../apple-client/Frameworks && rm -rf ../../apple-client/Frameworks/HomelabFinance.xcframework && \
	  cp -R HomelabFinance.xcframework ../../apple-client/Frameworks/ && echo "put in apple-client/Frameworks/ for the app's build"

# Each package's test coverage against its floor in coverage-floors.txt
# (CI runs it): raise a floor as tests are added, never lower it without a
# reason in the pull request.
# The commands (internal/cli) are tested through cmd/homelab, so what those tests run there counts too.
COMMANDS := /(cmd/homelab|internal/cli(/.*)?)$$
coverage: $(PAGE)
	@mkdir -p bin
	go test -count=1 -coverprofile=bin/cover.out $$(go list ./... | grep -vE '$(COMMANDS)') > /dev/null
	go test -count=1 -coverprofile=bin/cover-cli.out -coverpkg=./cmd/homelab,./internal/cli/... ./cmd/homelab ./internal/cli/... > /dev/null
	tail -n +2 bin/cover-cli.out >> bin/cover.out
	cd app && go test -count=1 -coverprofile=../bin/cover-app.out ./... > /dev/null
	tail -n +2 bin/cover-app.out >> bin/cover.out
	go run ./internal/tools/coverfloor bin/cover.out coverage-floors.txt

# Tidy Up's music setup installs only these, checked against their hashes (N28): one file per
# Python it supports. Remake them with uv; then try each in a fresh venv made the way the setup
# makes it (python -m venv, its own pip, --require-hashes), with each Python uv can find here.
MUSIC_PYTHONS := 3.10 3.11 3.12 3.13 3.14
music-pins:
	for v in $(MUSIC_PYTHONS); do { \
		echo "# Tidy Up's music setup for Python $$v: every package pinned, with its hashes (N28)."; \
		echo "# Made by make music-pins from music.in; tried in a fresh venv by make music-pins-check."; \
		uv pip compile -q --universal --python-version $$v --generate-hashes --no-header \
			--index-url https://pypi.org/simple tools/media/requirements/music.in; \
	} > tools/media/requirements/music-$$v.txt || exit 1; done

music-pins-check:
	for v in $(MUSIC_PYTHONS); do \
		py=$$(uv python find $$v) && "$$py" -m venv --clear build/music-pins/$$v && \
		build/music-pins/$$v/bin/python -m pip install --quiet --disable-pip-version-check --require-hashes \
			-r tools/media/requirements/music-$$v.txt && \
		BEETSDIR=build/music-pins/$$v/beets build/music-pins/$$v/bin/python -c "import beets, mediafile, requests, pylast, PIL, acoustid; \
			from beets.ui import main; main(['version'])" && \
		echo "Python $$v: the pins install and beets runs" || exit 1; done

# Known vulnerabilities in the Go code, its dependencies, and the Go it is
# built with (govulncheck, for macOS, Linux, and Windows), risky patterns
# in the Go code (gosec), and known vulnerabilities in the frontend's
# packages (npm audit). Needs the network. The gosec rules left out, and
# why: docs/Security.md#the-apps-own-code.
GOSEC_EXCLUDE := G104,G204,G301,G302,G304,G306,G702,G703
security: $(PAGE)
	GOTOOLCHAIN=$$(go env GOVERSION) GOBIN=$(CURDIR)/bin go install golang.org/x/vuln/cmd/govulncheck@v1.9.0
	GOTOOLCHAIN=$$(go env GOVERSION) GOBIN=$(CURDIR)/bin go install github.com/securego/gosec/v2/cmd/gosec@v2.30.0
	GOOS=darwin bin/govulncheck ./...
	GOOS=linux bin/govulncheck ./...
	GOOS=windows bin/govulncheck ./...
	cd app && GOOS=linux ../bin/govulncheck ./...
	cd app && GOOS=windows ../bin/govulncheck -tags desktop,production ./...
	bin/gosec -quiet -exclude=$(GOSEC_EXCLUDE) ./...
	cd app && ../bin/gosec -quiet -exclude=$(GOSEC_EXCLUDE) ./...
	cd app && GOOS=windows ../bin/gosec -quiet -tags desktop,production -exclude=$(GOSEC_EXCLUDE) ./...
	npm audit --omit=dev
	npm audit --audit-level=high

# Needs the docker compose CLI (no engine): checks every project's syntax.
compose-config:
	@for f in $(COMPOSE_FILES); do \
		docker compose --project-directory "$$(dirname $$f)" -f "$$f" --env-file .env.example --profile optional config --quiet && echo "ok  $$f" || exit 1; \
	done
	@for f in $(CATEGORY_FILES); do \
		docker compose --project-directory . -f "$$f" --env-file .env.example --profile optional config --quiet && echo "ok  $$f" || exit 1; \
	done

# The desktop app (separate module; needs the Wails CLI, see app/README.md).
app: $(PAGE)
	cd app && wails build -ldflags "-X main.version=$(BUILD_VERSION)"
	@# On macOS the menu bar item is a helper inside the bundle.
	@if [ "$$(uname)" = Darwin ]; then b="$$(ls -d app/build/bin/*.app)" && mkdir -p "$$b/Contents/Helpers" && go build -o "$$b/Contents/Helpers/homelab-tray" ./cmd/homelab-tray; fi

# Pictures of the app for the docs (docs/images), from the frontend in
# Chromium with a fake backend; needs Node and Playwright, not Wails.
screenshots: $(PAGE)
	node app/preview/shoot.mjs

# The redesign mocks (docs/Redesign.md): what the screens are being rebuilt
# toward, drawn from app/preview/redesign into docs/images/redesign. Mocks
# only, not the app; needs Node and Playwright.
redesign:
	node app/preview/redesign/build.mjs

# Clicks through the buttons that run commands against the fake backend,
# in light and dark, then checks each screen as each system with axe
# (accessibility) and for a broken layout; CI runs it on every pull
# request. Needs npm ci (Playwright and axe-core) and Chromium.
app-smoke: $(PAGE)
	node app/preview/shoot.mjs --smoke

# The frontend's scripts parse, every ID the app looks up exists, web/src
# type-checks against the Go side (web/types), and it builds (no browser).
frontend-check: $(PAGE)
	node web/build.mjs --check
	node app/preview/styles.mjs
	node app/preview/lint.mjs
	npx --no-install tsc -p .
	@# The screen checks' scripts use only names they define or import (TS2304): a split
	@# file that lost an import fails here in seconds, not halfway through CI's smoke.
	@! npx --no-install tsc --allowJs --checkJs --noEmit --module esnext --moduleResolution bundler --target es2022 --lib es2022,dom app/preview/shoot.mjs app/preview/fixtures.mjs app/preview/fixtures/*.mjs app/preview/smokes/*.mjs 2>&1 | grep TS2304
	node app/preview/words.mjs
	node app/preview/companion.mjs
	node app/preview/seal.mjs
	node app/preview/history.mjs
	node app/preview/merge.mjs
	node app/preview/swipe.mjs
	node app/preview/subs.mjs
	node app/preview/logos.mjs
	node app/preview/jobwords.mjs
	node app/preview/bankfiles.mjs
	node app/preview/insights.mjs
	node app/preview/years.mjs
	node app/preview/filing.mjs
	node app/preview/songs.mjs
	node app/preview/packed.mjs
	node app/preview/waiting.mjs
	node app/preview/sums.mjs

# Builds web/src into web/dist/app.js and style.css, which are not committed.
frontend: node_modules/.package-lock.json
	node web/build.mjs

# Compiles the app without cgo or a GUI toolkit, as a quick check.
app-check: $(PAGE)
	@cd app && (test -z "$$(gofmt -l .)" || (gofmt -l .; exit 1))
	cd app && go vet -tags forreal .
	cd app && GOOS=windows go vet ./... && GOOS=windows go build -o /dev/null . && GOOS=windows GOARCH=arm64 go build -o /dev/null .

# What each target does.
help:
	@echo "make build           the CLI into bin/homelab"
	@echo "make check           gofmt, vet, bash -n, tests, and homelab validate (what CI runs)"
	@echo "make coverage        each package's test coverage against its floor (coverage-floors.txt)"
	@echo "make security        known vulnerabilities and risky code (govulncheck, gosec, npm audit; needs the network)"
	@echo "make compose-config  every compose file's syntax (needs the docker compose CLI)"
	@echo "make app             the desktop app with Wails (see app/README.md)"
	@echo "make app-check       the app module's formatting, vet, and Windows builds"
	@echo "make frontend        build web/src into web/dist (app.js and style.css, not committed)"
	@echo "make frontend-check  the frontend's scripts parse, its IDs exist, it type-checks, and it builds"
	@echo "make app-smoke       click through the app and check each screen with axe (Playwright)"
	@echo "make screenshots     redraw docs/images (Playwright)"
	@echo "make redesign        redraw the redesign mocks in docs/images/redesign (Playwright)"
