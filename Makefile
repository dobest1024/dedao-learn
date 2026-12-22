# Wails v3 桌面打包：macOS 生成自签名 .app（最低 13.0），Windows 纯 Go 无 CGO 交叉编译。
PLATFORM ?= $(shell go env GOOS)/$(shell go env GOARCH)
TARGET_OS := $(firstword $(subst /, ,$(PLATFORM)))
TARGET_ARCH := $(lastword $(subst /, ,$(PLATFORM)))
APP_NAME := DedaoSip
EXEC_NAME := 细品得到
APP_BUNDLE := build/bin/$(APP_NAME).app

.PHONY: desktop frontend-install frontend-build
desktop: frontend-build
ifeq ($(TARGET_OS),darwin)
	rm -rf "$(APP_BUNDLE)"
	mkdir -p "$(APP_BUNDLE)/Contents/MacOS" "$(APP_BUNDLE)/Contents/Resources"
	CC=/usr/bin/clang CXX=/usr/bin/clang++ SDKROOT="$$(xcrun --sdk macosx --show-sdk-path)" \
	CGO_ENABLED=1 CGO_CFLAGS="$(CGO_CFLAGS) -mmacosx-version-min=13.0" \
	CGO_LDFLAGS="$(CGO_LDFLAGS) -mmacosx-version-min=13.0" \
	GOOS=darwin GOARCH=$(TARGET_ARCH) go build -tags production -ldflags "-s -w" \
	-o "$(APP_BUNDLE)/Contents/MacOS/$(EXEC_NAME)" .
	TMP_ICO="$$(mktemp)" && trap 'rm -f "$$TMP_ICO"' EXIT && \
	wails3 generate icons -input build/appicon.png \
	-macfilename "$(APP_BUNDLE)/Contents/Resources/iconfile.icns" \
	-windowsfilename "$$TMP_ICO"
	cp build/darwin/Info.plist "$(APP_BUNDLE)/Contents/Info.plist"
	codesign --force --deep --sign - "$(APP_BUNDLE)"
else ifeq ($(TARGET_OS),windows)
	mkdir -p build/bin
	GOOS=windows GOARCH=$(TARGET_ARCH) CGO_ENABLED=0 \
	go build -tags production -ldflags "-H windowsgui -s -w" \
	-o "build/bin/$(EXEC_NAME).exe" .
else
	mkdir -p build/bin
	GOOS=$(TARGET_OS) GOARCH=$(TARGET_ARCH) \
	go build -tags production -ldflags "-s -w" \
	-o "build/bin/$(EXEC_NAME)" .
endif

frontend-install:
	cd frontend && npm ci --no-audit --no-fund --ignore-scripts

frontend-build:
	@if [ ! -d frontend/node_modules ]; then $(MAKE) frontend-install; fi
	cd frontend && npm run build
