package main

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"syscall"
)

// passPipes gives the browser the pipes. On Windows it is told their handles.
func passPipes(c *exec.Cmd, in, out *os.File) {
	handles := []syscall.Handle{syscall.Handle(in.Fd()), syscall.Handle(out.Fd())}
	for _, h := range handles {
		syscall.SetHandleInformation(h, syscall.HANDLE_FLAG_INHERIT, syscall.HANDLE_FLAG_INHERIT)
	}
	c.SysProcAttr = &syscall.SysProcAttr{AdditionalInheritedHandles: handles}
	c.Args = append(c.Args, fmt.Sprintf("--remote-debugging-io-pipes=%d,%d", handles[0], handles[1]))
}

func killAll(c *exec.Cmd) {
	exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(c.Process.Pid)).Run()
	c.Process.Kill()
}
