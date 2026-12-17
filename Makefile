# Requires Go 1.26+, Node.js 22.16+ and the native Wails v2 dependencies.
VERSION ?= 0.1.0
export VERSION

TARGET_OS := $(shell go env GOOS)
OUTPUT := dist/MQScope
TAGS := desktop,production
LDFLAGS := -s -w

ifeq ($(TARGET_OS),windows)
OUTPUT := $(OUTPUT).exe
LDFLAGS += -H=windowsgui
endif

ifeq ($(TARGET_OS),linux)
# Wails defaults to WebKitGTK 4.0. Prefer 4.1 when available.
ifneq ($(shell pkg-config --exists webkit2gtk-4.1 && echo yes),)
TAGS := $(TAGS),webkit2_41
endif
endif

.PHONY: all frontend test build package-mac
all: build

# Go embeds the built UI. Complete this step before compiling or testing Go.
frontend:
	cd frontend && npm ci
	cd frontend && npm test
	cd frontend && npm run build

test: frontend
	go test ./...
	go vet ./...

build: frontend
	go build -trimpath -tags $(TAGS) -ldflags="$(LDFLAGS)" -o $(OUTPUT) .

package-mac: build
	bash scripts/package-mac.sh
