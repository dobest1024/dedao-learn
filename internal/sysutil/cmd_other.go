//go:build !windows

package sysutil

import "os/exec"

// HideCmdWindow 在非 Windows 平台为无操作。
func HideCmdWindow(cmd *exec.Cmd) {}
