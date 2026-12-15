VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X github.com/AaronDeluna/pipespec/internal/cli.Version=$(VERSION)
PLATFORMS := linux/amd64 linux/arm64 windows/amd64 darwin/arm64 darwin/amd64

.PHONY: build test vet vendor release clean

build:
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o bin/pipespec ./cmd/pipespec

test:
	go test ./...

vet:
	go vet ./...

vendor:
	go mod tidy && go mod vendor

# Binaries for every platform plus SHA256 sums, into dist/.
release:
	@mkdir -p dist
	@for p in $(PLATFORMS); do \
		os=$${p%/*}; arch=$${p#*/}; ext=; [ $$os = windows ] && ext=.exe; \
		out=dist/pipespec-$(VERSION)-$$os-$$arch$$ext; \
		echo "build $$out"; \
		CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch go build -trimpath -ldflags "$(LDFLAGS)" -o $$out ./cmd/pipespec || exit 1; \
	done
	cd dist && shasum -a 256 pipespec-* > SHA256SUMS

clean:
	rm -rf bin dist
