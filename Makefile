BINARY := AudiobookConverter
GO     ?= go
PREFIX ?= /usr/local

.PHONY: all build test fmt vet clean install uninstall

all: build

build:
	$(GO) build -o $(BINARY) .

test:
	$(GO) test ./...

fmt:
	$(GO) fmt ./...

vet:
	$(GO) vet ./...

clean:
	rm -f $(BINARY)

install: build
	sudo install -d $(DESTDIR)$(PREFIX)/bin
	sudo install -m 0755 $(BINARY) $(DESTDIR)$(PREFIX)/bin/$(BINARY)

uninstall:
	rm -f $(DESTDIR)$(PREFIX)/bin/$(BINARY)
