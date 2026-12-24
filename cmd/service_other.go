//go:build !windows

package main

import "fmt"

func isServiceProcess() bool {
	return false
}

func handleServiceAction(action string, opts options) (bool, error) {
	if action == "run" {
		return false, nil
	}
	return true, fmt.Errorf("当前平台不支持 -service %s，请使用 systemd 管理 smscall 服务", action)
}

func runAsService(opts options) error {
	return fmt.Errorf("当前平台不支持 Windows 服务模式")
}
