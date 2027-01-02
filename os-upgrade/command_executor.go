package main

import (
	"context"
	"errors"
	"fmt"
	"io"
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
	stderr, err := os.CreateTemp("", "os-upgrade-stderr-")
	if err != nil {
		return err
	}
	defer os.Remove(stderr.Name())
	defer stderr.Close()
	stdout := NewTailWriter(4096)
	cmd := e.command(name, arg...)
	cmd.Dir = dir
	cmd.Stdout = io.MultiWriter(os.Stdout, stdout)
	cmd.Stderr = stderr
	runErr := cmd.Run()
	output, err := os.ReadFile(stderr.Name())
	if err != nil {
		return errors.Join(runErr, err)
	}
	os.Stderr.Write(output)
	if runErr == nil {
		return nil
	}
	reason := failureReason(string(output))
	if reason == "" {
		reason = stdout.LastLine()
	}
	if reason == "" {
		reason = lastLine(string(output))
	}
	if reason == "" {
		return runErr
	}
	return fmt.Errorf("%w: %s", runErr, reason)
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
