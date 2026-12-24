#!/bin/sh
set -e

if command -v systemctl >/dev/null 2>&1 && [ -d /run/systemd/system ]; then
    systemctl stop smscall >/dev/null 2>&1 || true
    systemctl disable smscall >/dev/null 2>&1 || true
fi
