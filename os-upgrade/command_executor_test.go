package main

import (
	"context"
	"testing"
)

func TestCommandExecutor_FailureCarriesTheReason(t *testing.T) {
	executor := NewCommandExecutor(context.Background())
	err := executor.Run("sh", "-c", "echo 'dpkg: error processing archive x.deb (--unpack):' >&2; echo ' trying to overwrite y' >&2; exit 1")
	if err == nil || err.Error() != "exit status 1: trying to overwrite y" {
		t.Fatalf("error %v", err)
	}
}

func TestCommandExecutor_FailureWithoutReasonCarriesTheLastStderrLine(t *testing.T) {
	executor := NewCommandExecutor(context.Background())
	err := executor.Run("sh", "-c", "echo noise >&2; exit 2")
	if err == nil || err.Error() != "exit status 2: noise" {
		t.Fatalf("error %v", err)
	}
}

func TestCommandExecutor_FailureWithoutReasonCarriesTheLastStdoutLine(t *testing.T) {
	executor := NewCommandExecutor(context.Background())
	err := executor.Run("sh", "-c", "echo 'Do you want to continue? [Y/n] Abort.'; echo 'W: a warning' >&2; exit 1")
	if err == nil || err.Error() != "exit status 1: Do you want to continue? [Y/n] Abort." {
		t.Fatalf("error %v", err)
	}
}

func TestCommandExecutor_StderrReasonBeatsStdout(t *testing.T) {
	executor := NewCommandExecutor(context.Background())
	err := executor.Run("sh", "-c", "echo 'Setting up x'; echo 'E: Sub-process /usr/bin/dpkg returned an error code (1)' >&2; exit 100")
	if err == nil || err.Error() != "exit status 100: Sub-process /usr/bin/dpkg returned an error code (1)" {
		t.Fatalf("error %v", err)
	}
}

func TestCommandExecutor_FailureWithoutOutput(t *testing.T) {
	executor := NewCommandExecutor(context.Background())
	err := executor.Run("sh", "-c", "exit 3")
	if err == nil || err.Error() != "exit status 3" {
		t.Fatalf("error %v", err)
	}
}

func TestCommandExecutor_Success(t *testing.T) {
	executor := NewCommandExecutor(context.Background())
	err := executor.Run("sh", "-c", "echo 'E: not an error' >&2")
	if err != nil {
		t.Fatalf("error %v", err)
	}
}
