package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	if len(os.Args) != 4 {
		fmt.Fprintln(os.Stderr, "usage: os-upgrade <reboot marker> <outcome file> <target release>")
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	logger := log.New(os.Stdout, "", 0)
	outcome := NewOutcome(os.Args[2], time.Now)
	err := outcome.Started()
	if err == nil {
		err = NewUpgrade("/", os.Args[1], os.Args[3], NewCommandExecutor(ctx), logger).Run()
	}
	if err != nil {
		logger.Printf("os upgrade failed: %v", err)
		recordErr := outcome.Failed(err)
		if recordErr != nil {
			logger.Printf("unable to record the failure: %v", recordErr)
		}
		stop()
		os.Exit(1)
	}
	err = outcome.Succeeded()
	if err != nil {
		logger.Printf("unable to clear the outcome: %v", err)
	}
}
