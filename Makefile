PLUGIN := music-assistant-sync
TINYGO := $(shell command -v tinygo 2> /dev/null)

.PHONY: all test build clean

all: test build

test:
	go test ./...

build: $(PLUGIN).ndp

# TinyGo produces much smaller binaries; standard Go works too.
plugin.wasm: $(wildcard *.go) go.mod
ifdef TINYGO
	tinygo build -target wasip1 -buildmode=c-shared -o $@ .
else
	GOOS=wasip1 GOARCH=wasm go build -buildmode=c-shared -o $@ .
endif

$(PLUGIN).ndp: plugin.wasm manifest.json
	@rm -f $@
	go run ./cmd/pack $@ manifest.json plugin.wasm

clean:
	rm -f plugin.wasm $(PLUGIN).ndp
