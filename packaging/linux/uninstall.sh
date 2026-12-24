#!/bin/sh
# SMSCall tar.gz 通用卸载脚本
# 用法: sudo sh uninstall.sh [--keep-data]
set -e

PREFIX=/opt/apps/smscall
SERVICE_FILE=/etc/systemd/system/smscall.service
KEEP_DATA=0

for arg in "$@"; do
    case "$arg" in
        --keep-data) KEEP_DATA=1 ;;
        -h|--help)
            echo "用法: sudo sh $0 [--keep-data]"
            echo "  --keep-data  保留 $PREFIX 下的配置、数据与日志，仅删除程序和 service"
            exit 0
            ;;
    esac
done

if [ "$(id -u)" -ne 0 ]; then
    echo "请使用 root 权限运行: sudo sh $0" >&2
    exit 1
fi

if command -v systemctl >/dev/null 2>&1; then
    systemctl stop smscall >/dev/null 2>&1 || true
    systemctl disable smscall >/dev/null 2>&1 || true
fi

rm -f "$SERVICE_FILE"

if command -v systemctl >/dev/null 2>&1 && [ -d /run/systemd/system ]; then
    systemctl daemon-reload >/dev/null 2>&1 || true
fi

if [ "$KEEP_DATA" -eq 1 ]; then
    rm -rf "$PREFIX/bin"
    echo "==> 已卸载 SMSCall 程序，保留配置/数据/日志目录: $PREFIX"
else
    rm -rf "$PREFIX"
    echo "==> 已完全卸载 SMSCall 及 $PREFIX 目录"
fi
