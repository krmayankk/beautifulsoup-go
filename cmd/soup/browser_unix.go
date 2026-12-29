//go:build unix

package main

import (
	"os"
	"os/exec"
	"syscall"
)

// passPipes gives the browser the pipes as files 3 and 4, where it expects them.
// The browser gets a process group of its own, so that killAll reaches all of its
// processes and Ctrl-C only reaches this program, which then ends the browser.
func passPipes(c *exec.Cmd, in, out *os.File) {
	c.ExtraFiles = []*os.File{in, out}
	c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

func killAll(c *exec.Cmd) { syscall.Kill(-c.Process.Pid, syscall.SIGKILL) }
