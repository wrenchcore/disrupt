# The Disrupt engine's file formats: the Go packages and native/, the C reader of .fat for plugins in the game.
#
#   make test    formatting, vet and the Go and C tests, and native/ built for Windows
#   make clean   remove the builds
ZIG ?= zig
CC_NATIVE ?= cc
GO ?= go

BUILD := build
CFLAGS := -std=c11 -Wall -Wextra -Werror -O2

.PHONY: test clean

$(BUILD)/fat_test: native/tests/fat_test.c native/fat.c native/fat.h
	@mkdir -p $(BUILD)
	$(CC_NATIVE) $(CFLAGS) -I. -fsanitize=address,undefined -o $@ native/tests/fat_test.c native/fat.c

# Plugins build native/ into a Windows DLL; this checks that it still compiles there.
$(BUILD)/windows/fat.o: native/fat.c native/fat.h
	@mkdir -p $(BUILD)/windows
	$(ZIG) cc -target x86_64-windows-gnu $(CFLAGS) -c native/fat.c -o $@

test: $(BUILD)/fat_test $(BUILD)/windows/fat.o
	test -z "$$(gofmt -l .)"
	$(GO) vet ./...
	GOOS=windows GOARCH=amd64 $(GO) vet ./...
	$(GO) test -race ./...
	$(BUILD)/fat_test

clean:
	rm -rf $(BUILD)
