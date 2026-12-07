# max-vag : tâches courantes. « make help » les liste.
GOLANGCI_IMAGE := docker.io/golangci/golangci-lint:v2.15.0
# Podman sans root : keep-id garde l'identité de l'utilisateur dans le conteneur.
CONTAINER_USER := $(if $(shell docker --version 2>/dev/null | grep -i podman),--userns=keep-id,--user $(shell id -u):$(shell id -g))

# Version inscrite dans les binaires (max-vag -version) : l'étiquette git.
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -X main.version=$(VERSION)

.PHONY: help build test check lint vuln cover captures clean

## help : liste les cibles
help:
	@grep -h '^## ' $(MAKEFILE_LIST) | sed 's/^## //'

## build : compile les programmes dans bin/
build:
	go build -ldflags "$(LDFLAGS)" -o bin/ ./cmd/...

## test : lance tous les tests
test:
	go test ./...

## check : formatage, analyse statique et tests (avant chaque commit)
check:
	test -z "$$(gofmt -l .)"
	go vet ./...
	go test -short ./...

## lint : golangci-lint, dans son conteneur (rien à installer), sans cgo.
# Le conteneur n'a pas les en-têtes de Gio : fenetre.go n'y est pas analysé,
# la CI le couvre.
lint:
	docker run --rm --volume "$(CURDIR):/app" --workdir /app $(CONTAINER_USER) -e HOME=/tmp \
		-e CGO_ENABLED=0 -e GOFLAGS=-buildvcs=false $(GOLANGCI_IMAGE) golangci-lint run ./...

## vuln : vulnérabilités connues des dépendances
vuln:
	go tool govulncheck ./...

## cover : couverture des tests, en HTML
cover:
	go test -coverprofile=coverage.out ./...
	go tool cover -html=coverage.out -o coverage.html

## captures : régénère les captures d'écran du README dans assets/ (cgo et EGL)
captures:
	mkdir -p assets
	MAX_VAG_CAPTURES=$(CURDIR)/assets go test -count=1 -run TestCapture ./internal/gui

## clean : supprime les fichiers produits
clean:
	rm -rf bin coverage.out coverage.html
