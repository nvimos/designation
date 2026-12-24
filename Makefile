# Project identities and inventory descriptions. Recipes run in pwsh (native Windows GNU make).

SHELL       := pwsh.exe
.SHELLFLAGS := -NoProfile -NoLogo -Command

exe := bin/d9.exe
inv ?=

need-inv = $(if $(strip $(inv)),,$(error inv= is required, e.g. make $@ inv=~/es/inventory.md))

.PHONY: build test install scan sync moves skill help

.DEFAULT_GOAL := help

##@ build

build: ## build bin/d9.exe
	@go build -trimpath -o $(exe) ./cmd/d9

test: ## vet and run the tests
	@go vet ./... && go test -timeout 120s ./...

install: build ## copy the binary to ~/.local/bin
	@$$null = New-Item -ItemType Directory -Force "$$HOME/.local/bin"
	@Copy-Item -Force '$(exe)' "$$HOME/.local/bin/"

##@ use

scan: build ## list all projects in the known roots with their identities
	@& '$(exe)' scan

sync: build ## copy the descriptions into inv=<inventory.md>
	$(need-inv)
	@& '$(exe)' sync '$(inv)'

moves: build ## show what the "move to" lists in inv=<inventory.md> would do, moves nothing
	$(need-inv)
	@& '$(exe)' moves '$(inv)'

##@ other

skill: build ## install the project-inventory skill for all sessions
	@& '$(exe)' write-skill

help: ## this list
	@Select-String -Path Makefile -Pattern '^##@ (.*)', '^([a-z-]+):.*## (.*)' | ForEach-Object { $$g = $$_.Matches[0].Groups; if ($$_.Line.StartsWith('##@')) { ''; $$g[1].Value } else { '  {0,-8} {1}' -f $$g[1].Value, $$g[2].Value } }
