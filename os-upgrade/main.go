package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
)

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: os-upgrade <reboot marker> <target release>")
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	logger := log.New(os.Stdout, "", 0)
	err := NewUpgrade("/", os.Args[1], os.Args[2], NewCommandExecutor(ctx), logger).Run()
	if err != nil {
		logger.Printf("os upgrade failed: %v", err)
		stop()
		os.Exit(1)
	}
}
