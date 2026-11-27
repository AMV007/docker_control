PKG_NAME = dockup
PKG_VERS = 0.1.0
PKG_EXT = tar.gz
PKG_DIST_NAME = v$(PKG_VERS).$(PKG_EXT)
PKG_DIST_SITE = https://github.com/AMV007/docker_control/archive/refs/tags
PKG_DIST_FILE = docker_control-$(PKG_VERS).$(PKG_EXT)
PKG_DIR = docker_control-$(PKG_VERS)

BUILD_DEPENDS = native/nodejs-22

HOMEPAGE = https://github.com/AMV007/docker_control
COMMENT = Synology DSM Docker auto-updater with health-checked rollback.
LICENSE = MIT

GO_SRC_DIR = $(WORK_DIR)/$(PKG_DIR)
GO_BIN_DIR = $(GO_SRC_DIR)/dockup
GO_BUILD_ARGS = -trimpath
GO_LDFLAGS = -s -w -X github.com/maxim/dockup/internal/version.Version=$(PKG_VERS)

PRE_COMPILE_TARGET = dockup_pre_compile
COMPILE_TARGET = dockup_compile

include ../../mk/spksrc.cross-go.mk

PATH := $(WORK_DIR)/../../../native/nodejs-22/work-native/node/bin:$(PATH)

.PHONY: dockup_pre_compile dockup_compile
dockup_pre_compile:
	@$(MSG) "- Build DockUp web UI"
	cd $(GO_SRC_DIR)/web && npm ci --no-audit --no-fund --include=dev && npm run build

dockup_compile: $(PRE_COMPILE_TARGET)
	@$(MSG) - Compile with go build
	cd $(GO_SRC_DIR) && env $(ENV) go build $(GO_BUILD_ARGS) ./cmd/dockup
