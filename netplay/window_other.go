//go:build !windows

package netplay

import "os/exec"

func hideWindow(*exec.Cmd) {}
