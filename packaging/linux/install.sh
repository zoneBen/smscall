#!/bin/sh
# SMSCall tar.gz 通用安装脚本
set -e

PREFIX=/opt/apps/smscall
SERVICE_FILE=/etc/systemd/system/smscall.service
SCRIPT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)

if [ "$(id -u)" -ne 0 ]; then
    echo "请使用 root 权限运行: sudo sh $0" >&2
    exit 1
fi

echo "==> 安装 SMSCall 到 $PREFIX"
if command -v systemctl >/dev/null 2>&1 && systemctl is-active --quiet smscall 2>/dev/null; then
    systemctl stop smscall || true
fi

mkdir -p "$PREFIX/bin" "$PREFIX/config" "$PREFIX/data" "$PREFIX/logs"
install -m 0755 "$SCRIPT_DIR/bin/smscall" "$PREFIX/bin/smscall"

if [ -f "$PREFIX/config/config.json" ]; then
    echo "==> 检测到已有配置 $PREFIX/config/config.json，保留现有配置"
else
    install -m 0640 "$SCRIPT_DIR/config/config.json" "$PREFIX/config/config.json"
fi

chmod 0755 "$PREFIX" "$PREFIX/bin" "$PREFIX/config" 2>/dev/null || true
chmod 0750 "$PREFIX/data" "$PREFIX/logs" 2>/dev/null || true

install -m 0644 "$SCRIPT_DIR/systemd/smscall.service" "$SERVICE_FILE"

if command -v systemctl >/dev/null 2>&1 && [ -d /run/systemd/system ]; then
    systemctl daemon-reload
    systemctl enable smscall
    systemctl restart smscall
    echo "==> SMSCall 已安装并设置为开机自启动"
    echo "    服务状态: systemctl status smscall"
    echo "    查看日志: journalctl -u smscall -f 或查看 $PREFIX/logs/smscall.log"
else
    echo "==> 未检测到 systemd，已安装文件与 service 文件，请手动启动: $PREFIX/bin/smscall"
fi
