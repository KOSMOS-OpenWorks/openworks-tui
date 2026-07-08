VERSION ?= $(shell date +%Y%m%d)
BINARY  := openworks-tui
LDFLAGS := -s -w

.PHONY: all build linux windows clean

all: linux windows

build:
	go build -ldflags "$(LDFLAGS)" -o $(BINARY) .

linux:
	GOOS=linux GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o dist/$(BINARY)-linux-amd64 .
	cd dist && zip $(BINARY)-linux-amd64-$(VERSION).zip $(BINARY)-linux-amd64

windows:
	GOOS=windows GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o dist/$(BINARY)-windows-amd64.exe .
	cd dist && zip $(BINARY)-windows-amd64-$(VERSION).zip $(BINARY)-windows-amd64.exe

clean:
	rm -rf dist/ $(BINARY)
