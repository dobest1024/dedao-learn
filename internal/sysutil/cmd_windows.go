//go:build windows

package sysutil

import (
	"os/exec"
	"syscall"
)

// HideCmdWindow 在 Windows GUI 进程下隐藏子进程控制台黑框。
func HideCmdWindow(cmd *exec.Cmd) {
	if cmd == nil {
		return
	}
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
		return
	}
	cmd.SysProcAttr.HideWindow = true
}
