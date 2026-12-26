# Wails v3 桌面打包：macOS 生成自签名 .app（最低 13.0），Windows 纯 Go 无 CGO 交叉编译。
PLATFORM ?= $(shell go env GOOS)/$(shell go env GOARCH)
TARGET_OS := $(firstword $(subst /, ,$(PLATFORM)))
TARGET_ARCH := $(lastword $(subst /, ,$(PLATFORM)))
APP_NAME := DedaoSip
APP_VERSION ?= 1.0.0
EXEC_NAME := 细品得到
APP_BUNDLE := build/bin/$(APP_NAME).app
DMG_OUT := build/bin/$(APP_NAME)-$(APP_VERSION)-arm64.dmg
WIN_ARCH ?= amd64
INSTALL_SCOPE ?= user
UPPER_WIN_ARCH := $(shell echo $(WIN_ARCH) | tr '[:lower:]' '[:upper:]')

.PHONY: desktop mac-dmg windows-installer website-bundle frontend-install frontend-build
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
	mkdir -p build/bin build/windows
	TMP_ICNS="$$(mktemp)" && \
	trap 'rm -f "$$TMP_ICNS" "wails_windows_$(TARGET_ARCH).syso"' EXIT && \
	wails3 generate icons -input build/appicon.png \
		-windowsfilename build/windows/icon.ico \
		-macfilename "$$TMP_ICNS" && \
	wails3 generate syso -arch $(TARGET_ARCH) \
		-icon build/windows/icon.ico \
		-manifest build/windows/wails.exe.manifest \
		-info build/windows/info.json \
		-out "wails_windows_$(TARGET_ARCH).syso" && \
	GOOS=windows GOARCH=$(TARGET_ARCH) CGO_ENABLED=0 \
	go build -tags production -trimpath -buildvcs=false -ldflags "-H windowsgui -s -w" \
	-o "build/bin/$(EXEC_NAME).exe" .
else
	mkdir -p build/bin
	GOOS=$(TARGET_OS) GOARCH=$(TARGET_ARCH) \
	go build -tags production -ldflags "-s -w" \
	-o "build/bin/$(EXEC_NAME)" .
endif

windows-installer:
	$(MAKE) desktop PLATFORM=windows/$(WIN_ARCH)
	@if [ ! -s build/windows/nsis/MicrosoftEdgeWebview2Setup.exe ]; then \
		wails3 generate webview2bootstrapper -dir build/windows/nsis && \
		test -s build/windows/nsis/MicrosoftEdgeWebview2Setup.exe; \
	fi
	cd build/windows/nsis && \
	makensis -V3 -DWAILS_INSTALL_SCOPE=$(INSTALL_SCOPE) \
		-DARG_WAILS_$(UPPER_WIN_ARCH)_BINARY="$(CURDIR)/build/bin/$(EXEC_NAME).exe" \
		project.nsi

frontend-install:
	cd frontend && npm ci --no-audit --no-fund --ignore-scripts

frontend-build:
	@if [ ! -d frontend/node_modules ]; then $(MAKE) frontend-install; fi
	cd frontend && npm run build

mac-dmg: desktop
	STAGE="$$(mktemp -d)" && trap 'rm -rf "$$STAGE"' EXIT && \
	cp -R "$(APP_BUNDLE)" "$$STAGE/$(APP_NAME).app" && \
	ln -s /Applications "$$STAGE/Applications" && \
	rm -f "$(DMG_OUT)" && \
	hdiutil create -volname "细品得到 DedaoSip" -srcfolder "$$STAGE" -ov -format UDZO "$(DMG_OUT)"

website-bundle:
	VERSION="$(APP_VERSION)" ./scripts/package-website.sh
