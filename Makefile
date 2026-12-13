GOCMD=go
GOBUILD=$(GOCMD) build
GOCLEAN=$(GOCMD) clean
GOTEST=$(GOCMD) test
# The flags of the local test runs (test, doc-guard, test-product, test-dev and
# test-race): the one place that decides them. They carry no -race, so a local
# run neither builds with the race detector nor needs its memory; CI's test jobs
# keep -race through their own recipes (test-product-ci and test-dev-ci; test-ci
# is the local whole-module equivalent).
# The pre-commit go-test hook runs the same flags so both share Go's caches.
LOCAL_GO_TEST_FLAGS := -tags test
# Pin golangci-lint to the exact version CI enforces (.github/workflows/ci.yml
# and .pre-commit-config.yaml). Using `go run @version` ignores whatever
# golangci-lint is on PATH, so local `make lint` always matches CI. Bump all
# three pins together.
GOLANGCI_VERSION?=v2.13.2
GOLINT=$(GOCMD) run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_VERSION) run --build-tags test,integration
GOFUMPTCMD=gofumpt
# A single command, quoted wherever the recipe uses it, so a path with spaces
# works. Use `=` rather than `?=`: only a command-line assignment should
# replace the default, not a stale environment variable.
DEADCODECMD=deadcode

BINARY=build/yt2column
TESTSPLIT=build/testsplit
MAIN_PKG=./cmd/yt2column

# Common gofumpt check and error message
define check_gofumpt
	@if ! command -v $(GOFUMPTCMD) >/dev/null 2>&1; then \
		echo "Error: $(GOFUMPTCMD) is required but not found in PATH"; \
		echo "Please install gofumpt: go install mvdan.cc/gofumpt@latest"; \
		exit 1; \
	fi
endef

# Format files from a list and display what was formatted
# Usage: $(call format_files_from_list,file_list_command)
define format_files_from_list
	TEMP_FILE=$$(mktemp); \
	trap "rm -f \"$$TEMP_FILE\"" EXIT; \
	$(1) | while IFS= read -r file; do \
		if [ -f "$$file" ] && $(GOFUMPTCMD) -d "$$file" | grep -q .; then \
			printf '%s\n' "$$file"; \
		fi; \
	done > "$$TEMP_FILE"; \
	if [ -s "$$TEMP_FILE" ]; then \
		echo "Formatting files:"; \
		while IFS= read -r file; do \
			printf '  %s\n' "$$file"; \
		done < "$$TEMP_FILE"; \
		while IFS= read -r file; do \
			if ! $(GOFUMPTCMD) -w "$$file"; then \
				echo "Error: $(GOFUMPTCMD) failed on $$file"; \
				exit 1; \
			fi; \
		done < "$$TEMP_FILE"; \
	fi
endef

.PHONY: all build clean test test-ci test-product test-dev test-product-ci test-dev-ci test-race test-parse-norace readme-sync-check doc-guard doc-guard-ci test-integration test-integration-deepseek test-integration-claude test-integration-openai test-integration-cli lint wasm-check fmt fmt-all deadcode tidy install-mergepr install-fixprguard install-chief install-numreserve ext-preflight ext-install ext-typecheck ext-lint ext-fmt-check ext-fmt ext-test ext-build ext-build-dev ext-check coverage-compare ext-coverage-compare icons

all: build

# build builds the CLI and installs nothing, so there is no install target.
build:
	@mkdir -p build
	$(GOBUILD) -trimpath -ldflags "-s -w" -o $(BINARY) $(MAIN_PKG)

# Install the /mergepr developer tool into $(go env GOPATH)/bin. Run from an
# up-to-date main checkout (docs/dev/guides/mergepr_guide.md).
install-mergepr:
	$(GOCMD) install ./cmd/mergepr

# Install the fixprguard guard tool for /fixpr and /runpr into
# $(go env GOPATH)/bin. Run from an up-to-date main checkout after every merge
# that changes the tool (docs/dev/guides/fixprguard_guide.md).
install-fixprguard:
	$(GOCMD) install ./cmd/fixprguard

# Install the chief developer tool, which /chief runs, into
# $(go env GOPATH)/bin. Run from an up-to-date main checkout after every merge
# that changes the tool (docs/dev/guides/chief_guide.md).
install-chief:
	$(GOCMD) install ./cmd/chief

# Install the numreserve developer tool, which decides a task or ADR number by
# creating a record tag on GitHub, into $(go env GOPATH)/bin. Run from an
# up-to-date main checkout after every merge that changes the tool.
install-numreserve:
	$(GOCMD) install ./cmd/numreserve

clean:
	$(GOCLEAN)
	rm -rf build
	rm -f coverage.out coverage.html

# Unit tests. Never reach yt-dlp or an LLM API (fakes only).
# Runs without -race. After the whole-module run, test-parse-norace checks the
# copied-transcript parse deadline and the neutralizer's linear-time ratio,
# which only a build without the race detector and an explicit timing request
# check.
test:
	$(GOTEST) $(LOCAL_GO_TEST_FLAGS) ./...
	@$(MAKE) --no-print-directory test-parse-norace

# Whole-module run with the race detector, for a change to concurrency or to a
# file only the race build compiles. It is not a step any procedure requires:
# CI's test jobs run with -race before a merge. It shares make test's flags plus
# -race, so it reuses no cached result of make test, and it does not run
# test-parse-norace, whose checks need a build without the race detector.
test-race:
	$(GOTEST) $(LOCAL_GO_TEST_FLAGS) -race ./...

# Whole-module run with the flags CI used before its test job was split, plus a
# coverage profile (CI now calls test-product-ci and test-dev-ci). -count=1
# keeps a rerun from reusing a cached result.
test-ci:
	$(GOTEST) -tags test -race -count=1 -coverprofile=coverage.out ./...
	@$(GOCMD) tool cover -func=coverage.out | tail -1

# The product side and the development side of the Go tests, each on the
# packages `testsplit packages <side>` lists (task 0140): the local targets run
# with make test's first go test command's flags, so they share Go's build
# cache and test result cache, and the CI targets run with the flags of the CI
# jobs of the same side. The list of a side is the one the CI job of that side
# runs, so a local run covers what that job covers. make test and make test-ci
# are unchanged and run every package.
#
# Usage: $(call run_side_tests,product|dev,<go test flags>)
#
# The recipe builds testsplit into build/ under the fixed go environment of
# coverage-compare, so the user's go configuration cannot change that build,
# and runs `testsplit run`, which lists the packages, stops on a failed,
# empty, or odd list, and replaces itself with go test under the caller's
# environment (cmd/testsplit). A build failure ends the recipe before the run.
# No temporary directory exists, so no signal can leak one.
define run_side_tests
	@$(COVERAGE_COMPARE_GOENV) $(GOCMD) build -o $(TESTSPLIT) ./cmd/testsplit
	@$(TESTSPLIT) run $(1) -- $(2)
endef

# The test-parse-norace call is a separate recipe line, as in make test: GNU
# make runs a recipe line that holds $(MAKE) even under -n, so a line shared
# with the build and go test would make `make -n test-product` run them.
test-product:
	$(call run_side_tests,product,$(LOCAL_GO_TEST_FLAGS))
	@$(MAKE) --no-print-directory test-parse-norace

test-dev:
	$(call run_side_tests,dev,$(LOCAL_GO_TEST_FLAGS))

# CI variants: -count=1 keeps a rerun on the same commit from reusing a cached
# result restored by actions/setup-go. test-parse-norace and make build are
# separate steps of the product job.
test-product-ci:
	$(call run_side_tests,product,-tags test -race -count=1)

test-dev-ci:
	$(call run_side_tests,dev,-tags test -race -count=1)

# Timing checks of the copied-transcript parser and the display Markdown
# neutralizer: runs only TestParseCopiedLargeInputs and
# TestNeutralizedDisplayMarkdownLinearTime, without -race and without coverage,
# so the times are measured as the production builds run and with no other
# test running alongside. -p 1 runs the two packages one at a time.
# YT2COLUMN_TEST_TIMING=1 asks both tests to compare the times: the parser's
# deadline and the linear-time test's ratio. A build without the race detector
# is the only one that compares either time, and only when this variable asks.
# -count=1 keeps a rerun from reusing a cached result. `make test` calls this
# from its recipe after the whole-module run rather than listing it as a
# prerequisite, which `make -j` would run in parallel with that run and so slow
# down the timed checks.
test-parse-norace:
	YT2COLUMN_TEST_TIMING=1 $(GOTEST) -tags test -count=1 -v -p 1 -timeout 5m -run '^(TestParseCopiedLargeInputs|TestNeutralizedDisplayMarkdownLinearTime)$$' ./internal/transcript ./internal/publisher

# Check that README.en.md's sync marker names the blob of README.md, so the
# English README carries the current README.md. make test runs the same test;
# this target runs it alone, for the pre-commit hook and the commands' README
# sync step.
# It fails when the test did not run (renamed or moved), since go test exits 0
# when -run matches nothing.
readme-sync-check:
	@out=$$($(GOTEST) -tags test -count=1 -v -run '^TestReadmeSyncMarker$$' ./cmd/yt2column 2>&1); status=$$?; \
	printf '%s\n' "$$out"; \
	[ $$status -eq 0 ] && printf '%s\n' "$$out" | grep -Eq -- '--- (PASS|SKIP): TestReadmeSyncMarker'

# The guards every pull request runs, on the packages listed in DOC_GUARD_PKGS:
# the documentation guards (the Go tests that read documents and check their
# values against code and configuration) and the tests that read files across
# the product and development sides (a test that reads or runs a repository
# file outside its own side's package directories, so a change to that file
# alone would not run the test's job). The list lives here once so the
# procedures and CI call a target instead of assembling the command. doc-guard
# runs with make test's first go test command's flags, so a preceding make test
# shares Go's build cache and test result cache. It prints only the package
# result lines on success, so a procedure's log stays readable, and the whole
# output on failure so the failing tests can be read.
DOC_GUARD_PKGS := ./cmd/yt2column ./cmd/fixprguard ./cmd/chief ./cmd/mergepr \
                  ./cmd/numreserve ./internal/pipeline ./internal/chief \
                  ./internal/devguard ./internal/config ./internal/coveragecompare \
                  ./internal/llm/devfake ./internal/testsplit

doc-guard:
	@out=$$( { $(GOTEST) $(LOCAL_GO_TEST_FLAGS) $(DOC_GUARD_PKGS) ; } 2>&1 ); status=$$?; \
	if [ $$status -eq 0 ]; then \
		printf '%s\n' "$$out" | grep '^ok'; \
	else \
		printf '%s\n' "$$out"; \
	fi; \
	exit $$status

# CI variant: -count=1 keeps a rerun on the same commit from reusing a test
# result cache restored by actions/setup-go, and no -race keeps this job, which
# runs on every pull request, cheap. The output is not filtered: CI logs are
# read to find what failed.
doc-guard-ci:
	$(GOTEST) -tags test -count=1 $(DOC_GUARD_PKGS)

# The coverage comparison tool (cmd/coveragecompare), run when a change
# deletes tests: `make coverage-compare BASE=<commit>` for the Go tests and
# `make ext-coverage-compare BASE=<commit>` for the extension tests.
#
# Contract: only a BASE given on make's command line reaches the tool. A BASE
# from the environment leaves COVERAGE_COMPARE_BASE empty, so the tool stops
# with usage instead of comparing a commit nobody named on this command. The
# value reaches the tool through the exported variable, quoted by the recipe's
# shell, and never as recipe text, so quotes and shell metacharacters in it
# are not shell syntax. (make itself still expands a $ in it.)
ifeq ($(origin BASE),command line)
override COVERAGE_COMPARE_BASE := $(BASE)
else
override COVERAGE_COMPARE_BASE :=
endif
export COVERAGE_COMPARE_BASE

# The go environment of the recipe's go list and go build: the user's go
# configuration and go.work cannot change the build, and nothing is fetched.
COVERAGE_COMPARE_GOENV=GOTOOLCHAIN=local GOENV=off GOFLAGS= GOPROXY=off GOWORK=off

# Usage: $(call coverage_compare,go|ext)
#
# Checks that the installed go accepts HEAD's go.mod (the tool could not be
# built otherwise, so its own toolchain check would never run), builds the
# tool into a temporary directory, runs it, and waits for it.
#
# Contract: the temporary directory is removed whatever the ending, and a
# SIGINT, SIGTERM, or SIGHUP the recipe's shell receives is forwarded to the
# tool as SIGTERM while the shell keeps waiting until the tool has exited, so
# the tool removes its work directory before make returns. A signal that
# arrives before the tool starts is forwarded once it has started. Of the
# signals sent to make alone, make passes only SIGTERM on to this shell, and
# never to the tool; on SIGINT or SIGHUP to make alone, make waits and the
# run completes. The tool writes the final line itself and exits 0, 1, or 3;
# for any other ending (a panic, a kill) the recipe writes the internal final
# line in its place. One shell, joined with backslashes, since make 3.81 has
# no .ONESHELL.
define coverage_compare
	@tmp=; pid=; signaled=; \
	trap '[ -z "$$tmp" ] || rm -rf "$$tmp"' EXIT; \
	trap 'signaled=1; [ -z "$$pid" ] || kill -TERM "$$pid" 2>/dev/null' INT TERM HUP; \
	if ! $(COVERAGE_COMPARE_GOENV) $(GOCMD) list -m >/dev/null; then \
		printf '%s\n' 'stop      toolchain: go list -m failed for the go.mod of the work tree' 'coverage-compare: STOP toolchain'; \
		exit 1; \
	fi; \
	tmp=$$(mktemp -d "$${TMPDIR:-/tmp}/coverage-compare.XXXXXX") || { \
		tmp=; \
		printf '%s\n' 'stop      internal: creating the temporary directory failed' 'coverage-compare: STOP internal'; \
		exit 1; \
	}; \
	if ! $(COVERAGE_COMPARE_GOENV) $(GOCMD) build -o "$$tmp/coveragecompare" ./cmd/coveragecompare; then \
		printf '%s\n' 'stop      internal: building the tool failed' 'coverage-compare: STOP internal'; \
		exit 1; \
	fi; \
	if [ -n "$$signaled" ]; then \
		printf '%s\n' 'stop      internal: interrupted before the tool started' 'coverage-compare: STOP internal'; \
		exit 1; \
	fi; \
	"$$tmp/coveragecompare" $(1) --base "$$COVERAGE_COMPARE_BASE" & pid=$$!; \
	[ -z "$$signaled" ] || kill -TERM "$$pid" 2>/dev/null; \
	while :; do \
		wait "$$pid"; status=$$?; \
		kill -0 "$$pid" 2>/dev/null || break; \
	done; \
	case $$status in \
		0|1|3) ;; \
		*) printf '%s\n' "stop      internal: the tool exited with status $$status" 'coverage-compare: STOP internal' ;; \
	esac; \
	exit $$status
endef

coverage-compare:
	$(call coverage_compare,go)

# The icon rendering tool (cmd/iconpng): `make icons CHROME=<absolute path of
# chrome-headless-shell>` renders the extension's icon PNGs from the two
# source SVGs and rewrites extension/icons/SHA256SUMS. Run it only after
# changing a source SVG. It starts a headless Chrome that may still make
# background network requests (some of its flags may be ignored by
# chrome-headless-shell), so an agent runs it only with the user's approval.
#
# Contract: CHROME has no default. It may come from make's command line or
# the environment; when it is unset or empty the recipe starts nothing and
# fails. The value reaches the tool through exported variables, quoted by the
# recipe's shell, and never as recipe text, so quotes and shell
# metacharacters in it are not shell syntax. $(value ...) keeps make from
# expanding a $ in it, so $(shell ...) in an ambient CHROME is not run.
# CHROME itself is not exported: make would expand its $ when it builds the
# recipe's environment.
unexport CHROME
icons: export ICONS_CHROME := $(value CHROME)
icons: export ICONS_ROOT := $(value CURDIR)

# The recipe builds the tool into a temporary directory under the go
# environment of coverage-compare, runs it, and waits for it.
#
# Contract: the temporary directory is removed whatever the ending, and a
# SIGINT, SIGTERM, or SIGHUP the recipe's shell receives is forwarded to the
# tool as SIGTERM while the shell keeps waiting until the tool has exited, so
# the tool stops Chrome and removes its own files before make returns. A
# signal that arrives before the tool starts stops the recipe before it
# starts. make fails exactly when the tool does. One shell, joined with backslashes,
# since make 3.81 has no .ONESHELL.
icons:
	@if [ -z "$$ICONS_CHROME" ]; then \
		printf '%s\n' 'icons: CHROME is not set; give the absolute path of chrome-headless-shell, as make icons CHROME=<path>' >&2; \
		exit 1; \
	fi; \
	tmp=; pid=; signaled=; \
	trap '[ -z "$$tmp" ] || rm -rf "$$tmp"' EXIT; \
	trap 'signaled=1; [ -z "$$pid" ] || kill -TERM "$$pid" 2>/dev/null' INT TERM HUP; \
	tmp=$$(mktemp -d "$${TMPDIR:-/tmp}/iconpng.XXXXXX") || { tmp=; printf '%s\n' 'icons: creating the temporary directory failed' >&2; exit 1; }; \
	if ! $(COVERAGE_COMPARE_GOENV) $(GOCMD) build -o "$$tmp/iconpng" ./cmd/iconpng; then \
		printf '%s\n' 'icons: building the tool failed' >&2; \
		exit 1; \
	fi; \
	if [ -n "$$signaled" ]; then \
		printf '%s\n' 'icons: interrupted before the tool started' >&2; \
		exit 1; \
	fi; \
	"$$tmp/iconpng" --root "$$ICONS_ROOT" --chrome "$$ICONS_CHROME" & pid=$$!; \
	[ -z "$$signaled" ] || kill -TERM "$$pid" 2>/dev/null; \
	while :; do \
		wait "$$pid"; status=$$?; \
		kill -0 "$$pid" 2>/dev/null || break; \
	done; \
	exit $$status

# Integration test. Runs the real yt-dlp against the network, so it is kept
# out of `make test` by the `integration` build tag. The video defaults below
# can be overridden, e.g.
#   make test-integration YT2COLUMN_TEST_VIDEO_URL=... YT2COLUMN_TEST_VIDEO_ID=...
# An empty YT2COLUMN_TEST_VIDEO_ID skips the video ID check.
YT2COLUMN_TEST_VIDEO_URL ?= https://www.youtube.com/watch?v=EQCUZyB4DqE
YT2COLUMN_TEST_VIDEO_ID ?= EQCUZyB4DqE
# Exported so the test process reads them from its environment; the recipe
# never splices the values into shell text.
export YT2COLUMN_TEST_VIDEO_URL YT2COLUMN_TEST_VIDEO_ID
INTEGRATION_TIMEOUT ?= 10m

test-integration:
	@printf 'test-integration: uses the real yt-dlp and the network (video: %s)\n' "$$YT2COLUMN_TEST_VIDEO_URL"
	$(GOTEST) -tags integration -count=1 -timeout $(INTEGRATION_TIMEOUT) -v ./internal/ytdlpsource

# DeepSeek integration test. Calls the real DeepSeek API, which incurs
# charges, so it is kept out of `make test` by the `integration` build tag and
# skips unless the opt-in variable below is set. It reads its API key from
# YT2COLUMN_TEST_DEEPSEEK_API_KEY, never from DEEPSEEK_API_KEY. The model
# defaults to deepseek-flash only when YT2COLUMN_TEST_DEEPSEEK_MODEL is
# undefined; an empty value is passed through, and the test fails on it.
YT2COLUMN_TEST_DEEPSEEK_MODEL ?= deepseek-flash
# Two Generate calls of at most 15 minutes each, plus margin (see
# internal/llm/deepseek/integration_test.go).
DEEPSEEK_INTEGRATION_TIMEOUT ?= 40m

# Exported to this target's recipe only; the recipe never splices the values
# into shell text.
test-integration-deepseek: export YT2COLUMN_TEST_DEEPSEEK_MODEL := $(YT2COLUMN_TEST_DEEPSEEK_MODEL)
test-integration-deepseek: export YT2COLUMN_DEEPSEEK_INTEGRATION := 1

test-integration-deepseek:
	@printf 'test-integration-deepseek: calls the real DeepSeek API, which incurs charges (model: %s)\n' "$$YT2COLUMN_TEST_DEEPSEEK_MODEL"
	$(GOTEST) -tags integration -count=1 -timeout $(DEEPSEEK_INTEGRATION_TIMEOUT) -v ./internal/llm/deepseek

# Claude integration test. Calls the real Anthropic API, which incurs
# charges, so it is kept out of `make test` by the `integration` build tag and
# skips unless the opt-in variable below is set. It reads its API key from
# YT2COLUMN_TEST_ANTHROPIC_API_KEY, never from ANTHROPIC_API_KEY, and an
# optional workspace ID from YT2COLUMN_TEST_ANTHROPIC_WORKSPACE_ID, never from
# ANTHROPIC_WORKSPACE_ID. The model and effort default to claude-haiku-5-5 and
# low only when undefined; an empty value is passed through, and the test
# fails on it.
YT2COLUMN_TEST_CLAUDE_MODEL ?= claude-haiku-5-5
YT2COLUMN_TEST_CLAUDE_EFFORT ?= low
# Two Generate calls of at most 5 minutes each, plus margin (see
# internal/llm/claude/integration_env_test.go).
CLAUDE_INTEGRATION_TIMEOUT ?= 15m

# Exported to this target's recipe only; the recipe never splices the values
# into shell text.
test-integration-claude: export YT2COLUMN_TEST_CLAUDE_MODEL := $(YT2COLUMN_TEST_CLAUDE_MODEL)
test-integration-claude: export YT2COLUMN_TEST_CLAUDE_EFFORT := $(YT2COLUMN_TEST_CLAUDE_EFFORT)
test-integration-claude: export YT2COLUMN_CLAUDE_INTEGRATION := 1

test-integration-claude:
	@printf 'test-integration-claude: calls the real Anthropic API, which incurs charges (model: %s, effort: %s)\n' "$$YT2COLUMN_TEST_CLAUDE_MODEL" "$$YT2COLUMN_TEST_CLAUDE_EFFORT"
	$(GOTEST) -tags integration -count=1 -timeout $(CLAUDE_INTEGRATION_TIMEOUT) -v ./internal/llm/claude

# OpenAI integration test. Calls the real OpenAI API, which incurs charges,
# so it is kept out of `make test` by the `integration` build tag and skips
# unless the opt-in variable below is set. It reads its API key from
# YT2COLUMN_TEST_OPENAI_API_KEY, never from OPENAI_API_KEY. The model and
# effort default to gpt-6.1-sol and medium only when undefined; an empty value
# is passed through, and the test fails on it.
YT2COLUMN_TEST_OPENAI_MODEL ?= gpt-6.1-sol
YT2COLUMN_TEST_OPENAI_EFFORT ?= medium
# Two Generate calls of at most 5 minutes each, plus margin (see
# internal/llm/openai/integration_env_test.go).
OPENAI_INTEGRATION_TIMEOUT ?= 15m

# Exported to this target's recipe only; the recipe never splices the values
# into shell text.
test-integration-openai: export YT2COLUMN_TEST_OPENAI_MODEL := $(YT2COLUMN_TEST_OPENAI_MODEL)
test-integration-openai: export YT2COLUMN_TEST_OPENAI_EFFORT := $(YT2COLUMN_TEST_OPENAI_EFFORT)
test-integration-openai: export YT2COLUMN_OPENAI_INTEGRATION := 1

test-integration-openai:
	@printf 'test-integration-openai: calls the real OpenAI API, which incurs charges (2 calls; model: %s, effort: %s)\n' "$$YT2COLUMN_TEST_OPENAI_MODEL" "$$YT2COLUMN_TEST_OPENAI_EFFORT"
	$(GOTEST) -tags integration -count=1 -timeout $(OPENAI_INTEGRATION_TIMEOUT) -v ./internal/llm/openai

# CLI integration test. Runs cmd/yt2column from a seeded transcript cache to
# the --out file with the real DeepSeek API, which incurs charges; yt-dlp is
# never started. Like the DeepSeek integration test it is kept out of
# `make test` by the `integration` build tag, reads its API key from
# YT2COLUMN_TEST_DEEPSEEK_API_KEY, and uses the
# YT2COLUMN_TEST_DEEPSEEK_MODEL default above; unlike it, the test fails
# rather than skips when that key is missing.
# One Generate call of at most 15 minutes (provider.LLMTimeout), plus margin.
CLI_INTEGRATION_TIMEOUT ?= 20m

# Exported to this target's recipe only; the recipe never splices the values
# into shell text.
test-integration-cli: export YT2COLUMN_TEST_DEEPSEEK_MODEL := $(YT2COLUMN_TEST_DEEPSEEK_MODEL)
test-integration-cli: export YT2COLUMN_CLI_INTEGRATION := 1

test-integration-cli:
	@printf 'test-integration-cli: calls the real DeepSeek API, which incurs charges (model: %s)\n' "$$YT2COLUMN_TEST_DEEPSEEK_MODEL"
	$(GOTEST) -tags integration -count=1 -timeout $(CLI_INTEGRATION_TIMEOUT) -v ./cmd/yt2column

# golangci-lint compiles the integration tests only together with the `test`
# helpers; vet the `-tags integration` build that `make test-integration`,
# `make test-integration-deepseek`, `make test-integration-claude`,
# `make test-integration-openai`, and `make test-integration-cli` run, so a
# compile error there fails lint too.
lint: wasm-check
	$(GOLINT)
	$(GOCMD) vet -tags integration ./...

# The two article generation modules of the browser extension, the release
# one and the development one with the fake LLM, must keep building for
# js/wasm; building them builds every package they depend on, so a change that
# breaks the WebAssembly core fails here before an extension build. This checks
# only that they build; behavior that fails at run time in a browser (file
# system access) is not found here.
# The vet run also compiles the js-only files, which `make test` and
# golangci-lint skip: the packages with a file only a js build compiles
# (llmhttp, claude, jsmodule, and the two modules' main packages) are vetted
# along with writer and transcript.
WASM_MODULES = ./cmd/yt2column-wasm ./cmd/yt2column-wasm-dev
WASM_VET_PACKAGES = ./internal/writer ./internal/transcript ./internal/llm/llmhttp ./internal/llm/claude ./internal/extjob/jsmodule ./cmd/yt2column-wasm ./cmd/yt2column-wasm-dev

wasm-check:
	GOOS=js GOARCH=wasm $(GOCMD) build $(WASM_MODULES)
	GOOS=js GOARCH=wasm $(GOCMD) vet $(WASM_VET_PACKAGES)

fmt:
	$(call check_gofumpt)
	@CHANGED=$$(mktemp); \
	{ git diff --name-only HEAD 2>/dev/null; git diff --name-only --cached; git ls-files --others --exclude-standard; } \
		| grep '\.go$$' | sort -u > "$$CHANGED" || true; \
	if [ -s "$$CHANGED" ]; then \
		$(call format_files_from_list,cat "$$CHANGED"); \
	else \
		echo "No changed Go files to format"; \
	fi; \
	rm -f "$$CHANGED"

fmt-all:
	$(call check_gofumpt)
	@$(call format_files_from_list,find . -name '*.go' -not -path './vendor/*' -not -path './extension/*')

# Report unreachable functions across the whole module, with the test and
# integration build tags, so a function reached from any main package or any
# package's tests counts as reachable. Any output, or a non-zero exit status,
# fails the target: the verdict is the exit status and the byte count only, so
# a change to deadcode's report format cannot turn a failure into a success.
# Output goes to two temporary files rather than a pipe, so deadcode's own exit
# status survives (POSIX sh has no pipefail); each stream is shown again on a
# failure. A signal exits the shell so the EXIT trap removes the files: some
# shells (dash) do not run an EXIT trap when a signal kills them.
deadcode:
	@if ! command -v "$(DEADCODECMD)" >/dev/null 2>&1; then \
		echo "Error: $(DEADCODECMD) is required but not found"; \
		echo "Please install deadcode: go install golang.org/x/tools/cmd/deadcode@latest"; \
		exit 1; \
	fi; \
	OUT=$$(mktemp) || { echo "Error: cannot create a temporary file for deadcode output" >&2; exit 1; }; \
	trap 'rm -f "$$OUT"' EXIT; \
	ERR=$$(mktemp) || { echo "Error: cannot create a temporary file for deadcode output" >&2; exit 1; }; \
	trap 'rm -f "$$OUT" "$$ERR"' EXIT; \
	trap 'exit 1' HUP INT TERM; \
	status=0; \
	"$(DEADCODECMD)" -test -tags test,integration ./... >"$$OUT" 2>"$$ERR" || status=$$?; \
	if [ "$$status" -ne 0 ]; then \
		cat "$$OUT"; \
		cat "$$ERR" >&2; \
		echo "Error: deadcode failed with exit status $$status" >&2; \
		exit 1; \
	fi; \
	if [ -s "$$OUT" ] || [ -s "$$ERR" ]; then \
		cat "$$OUT"; \
		cat "$$ERR" >&2; \
		echo "Error: deadcode reported unreachable functions or produced unexpected output" >&2; \
		exit 1; \
	fi

tidy:
	$(GOCMD) mod tidy

# Browser extension (extension/). Node.js is invoked only inside these
# recipes, never at parse time, so the Go targets above do not need Node.js.
EXT_DIR=extension

# Fails unless node and npm are exactly the versions pinned in
# extension/.node-version and the packageManager field of package.json.
# The coverage comparison tool checks the same pins of both commits it
# compares (checkExtVersions in internal/coveragecompare/precheck.go); change
# both together.
define ext_check_versions
	@want_node=$$(cat $(EXT_DIR)/.node-version); \
	have_node=$$(node --version 2>/dev/null); have_node=$${have_node#v}; \
	if [ -z "$$want_node" ] || [ "$$have_node" != "$$want_node" ]; then \
		echo "Error: Node.js $$want_node is required (extension/.node-version), found '$$have_node'"; \
		exit 1; \
	fi; \
	want_npm=$$(cd $(EXT_DIR) && npm pkg get packageManager | tr -d '"'); want_npm=$${want_npm#npm@}; \
	have_npm=$$(npm --version 2>/dev/null); \
	if [ -z "$$want_npm" ] || [ "$$have_npm" != "$$want_npm" ]; then \
		echo "Error: npm $$want_npm is required (packageManager in extension/package.json), found '$$have_npm'"; \
		exit 1; \
	fi
endef

# Version check plus installed dependencies. Never installs them: reaching
# the registry is left to an explicit `make ext-install`.
define ext_preflight
	$(call ext_check_versions)
	@if [ ! -d $(EXT_DIR)/node_modules ]; then \
		echo "Error: $(EXT_DIR)/node_modules is missing; run 'make ext-install' first"; \
		exit 1; \
	fi
endef

# Check pinned Node.js/npm versions and installed dependencies without touching
# the network.
ext-preflight:
	$(call ext_preflight)

# Installs exactly the lockfile. npm ci fails when package.json and the
# lockfile disagree, and --ignore-scripts keeps dependency install scripts
# from running even if .npmrc is overridden. check-lockfile accepts only
# registry.npmjs.org URLs; --registry and --replace-registry-host=never keep
# a registry set in .npmrc or the environment from redirecting them.
ext-install:
	$(call ext_check_versions)
	cd $(EXT_DIR) && npm run --silent check-lockfile
	cd $(EXT_DIR) && npm ci --ignore-scripts --registry=https://registry.npmjs.org/ --replace-registry-host=never --no-audit --no-fund

ext-typecheck:
	$(call ext_preflight)
	cd $(EXT_DIR) && npm run --silent typecheck

ext-lint:
	$(call ext_preflight)
	cd $(EXT_DIR) && npm run --silent lint

ext-fmt-check:
	$(call ext_preflight)
	cd $(EXT_DIR) && npm run --silent fmt-check

# Rewrites files; CI runs ext-fmt-check instead.
ext-fmt:
	$(call ext_preflight)
	cd $(EXT_DIR) && npm run --silent fmt

ext-test:
	$(call ext_preflight)
	cd $(EXT_DIR) && npm run --silent test

# Rebuilds dist/ from scratch and checks it (scripts/build.ts, which runs
# scripts/check-dist.ts). The build runs go with GOTOOLCHAIN set to go.mod's
# version to build the article generation module, so the first build may
# download that toolchain.
ext-build:
	$(call ext_preflight)
	cd $(EXT_DIR) && npm run --silent build

# The scenario the development build embeds in its article generation module
# (cmd/yt2column-wasm-dev). Set one on the command line to change it, e.g.
# `make ext-build-dev FAKE_FAILURE=timeout FAKE_FAIL_AT=draft`. `=` rather
# than `?=`: a stale environment variable must not choose the scenario
# (`make -e` still lets one override it).
FAKE_ARTICLE = standard
FAKE_FAILURE = none
FAKE_FAIL_AT = none
FAKE_DELAY = 0
FAKE_SETTINGS_CHECK = ok

# Rebuilds dist-dev/ from scratch with the fake LLM and checks it. All five
# values are always passed; the build has no defaults of its own.
ext-build-dev:
	$(call ext_preflight)
	cd $(EXT_DIR) && npm run --silent build-dev -- --article "$(FAKE_ARTICLE)" --failure "$(FAKE_FAILURE)" --fail-at "$(FAKE_FAIL_AT)" --delay "$(FAKE_DELAY)" --settings-check "$(FAKE_SETTINGS_CHECK)"

# Everything CI runs after ext-install, in the same order.
ext-check:
	@$(MAKE) --no-print-directory ext-typecheck
	@$(MAKE) --no-print-directory ext-lint
	@$(MAKE) --no-print-directory ext-fmt-check
	@$(MAKE) --no-print-directory ext-test
	@$(MAKE) --no-print-directory ext-build
	@$(MAKE) --no-print-directory ext-build-dev

# The extension tests' coverage comparison (see coverage-compare). Unlike the
# other ext- targets it does not call ext_preflight: the tool makes the same
# checks and reports them in its own final line.
ext-coverage-compare:
	$(call coverage_compare,ext)
