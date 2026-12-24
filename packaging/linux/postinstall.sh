#!/bin/sh
set -e

PREFIX=/opt/apps/smscall
mkdir -p "$PREFIX/config" "$PREFIX/data" "$PREFIX/logs"
chmod 0755 "$PREFIX" "$PREFIX/config" 2>/dev/null || true
chmod 0750 "$PREFIX/data" "$PREFIX/logs" 2>/dev/null || true

if command -v systemctl >/dev/null 2>&1 && [ -d /run/systemd/system ]; then
    systemctl daemon-reload || true
    systemctl enable smscall >/dev/null 2>&1 || true
    systemctl restart smscall || systemctl start smscall || true
fi

echo "SMSCall 已安装，配置目录: $PREFIX/config，数据目录: $PREFIX/data，日志目录: $PREFIX/logs"
