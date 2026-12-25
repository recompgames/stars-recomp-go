//go:build !windows && !android

package netplay

import "os/exec"

func hideWindow(*exec.Cmd) {}
