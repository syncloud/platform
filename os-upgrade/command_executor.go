package main

import (
	"context"
	"os"
	"os/exec"
	"syscall"
	"time"
)

const commandPath = "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"

type CommandExecutor struct {
	ctx context.Context
}

func NewCommandExecutor(ctx context.Context) *CommandExecutor {
	return &CommandExecutor{ctx: ctx}
}

func (e *CommandExecutor) Run(name string, arg ...string) error {
	return e.RunIn("", name, arg...)
}

func (e *CommandExecutor) RunIn(dir string, name string, arg ...string) error {
	cmd := e.command(name, arg...)
	cmd.Dir = dir
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func (e *CommandExecutor) Output(name string, arg ...string) ([]byte, error) {
	cmd := e.command(name, arg...)
	cmd.Stderr = os.Stderr
	return cmd.Output()
}

func (e *CommandExecutor) command(name string, arg ...string) *exec.Cmd {
	cmd := exec.CommandContext(e.ctx, name, arg...)
	cmd.Env = append(os.Environ(), "DEBIAN_FRONTEND=noninteractive", "PATH="+commandPath)
	cmd.Cancel = func() error {
		return cmd.Process.Signal(syscall.SIGTERM)
	}
	cmd.WaitDelay = time.Minute
	return cmd
}
