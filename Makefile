# Wails 2.12 的嵌入扫描器无法读取 Go 1.27 的类型信息。dist 已由前端创建，
# 直接使用运行时 window.go 绑定，无需生成前端 SDK。
PLATFORM ?= $(shell go env GOOS)/$(shell go env GOARCH)
WAILS_FLAGS = -s -skipembedcreate -skipbindings -nosyncgomod -platform $(PLATFORM)

.PHONY: desktop frontend-install frontend-build
desktop: frontend-build
ifeq ($(firstword $(subst /, ,$(PLATFORM))),darwin)
	CC=/usr/bin/clang CXX=/usr/bin/clang++ SDKROOT="$$(xcrun --sdk macosx --show-sdk-path)" \
	CGO_CFLAGS="$(CGO_CFLAGS) -mmacosx-version-min=13.0" \
	CGO_LDFLAGS="$(CGO_LDFLAGS) -mmacosx-version-min=13.0" \
	wails build $(WAILS_FLAGS)
else
	wails build $(WAILS_FLAGS)
endif

frontend-install:
	cd frontend && npm ci --no-audit --no-fund --ignore-scripts

frontend-build:
	@if [ ! -d frontend/node_modules ]; then $(MAKE) frontend-install; fi
	cd frontend && npm run build
