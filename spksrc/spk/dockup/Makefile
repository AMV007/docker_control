SPK_NAME = dockup
SPK_VERS = 0.1.0
SPK_REV = 1
SPK_ICON = src/icon.png

DEPENDS = cross/dockup

REQUIRED_MIN_DSM = 7.2
UNSUPPORTED_ARCHS = $(ARMv5_ARCHS) $(ARMv7_ARCHS) $(ARMv7L_ARCHS) $(PPC_ARCHS) $(i686_ARCHS)

MAINTAINER = AMV007
DISPLAY_NAME = DockUp
DESCRIPTION = Keeps Docker containers up to date with health-checked updates, rollback and a maintenance window.
CHANGELOG = "Initial package."
HOMEPAGE = https://github.com/AMV007/docker_control
LICENSE = MIT

STARTABLE = yes
SERVICE_USER = auto
DOCKER_GROUP ?= root
SYSTEM_GROUP = $(DOCKER_GROUP)
SERVICE_SETUP = src/service-setup.sh
SERVICE_PORT = 8099
SERVICE_PORT_TITLE = DockUp (HTTP)
ADMIN_PORT = $(SERVICE_PORT)
ADMIN_PROTOCOL = http

include ../../mk/spksrc.spk.mk

override TC_OS_MIN_VER = 7.2-64570
