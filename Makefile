SHELL := /bin/bash

GOCACHE ?= /tmp/gocache
GOPATH ?= /tmp/gopath

.PHONY: test fmt

fmt:
	gofmt -w $$(find . -name '*.go' -not -path './vendor/*')

test:
	GOCACHE=$(GOCACHE) GOPATH=$(GOPATH) go test ./...
