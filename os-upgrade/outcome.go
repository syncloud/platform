package main

import (
	"errors"
	"fmt"
	"os"
	"strings"
)

type Outcome struct {
	path string
}

func NewOutcome(path string) *Outcome {
	return &Outcome{path: path}
}

func (o *Outcome) Started() error {
	return os.WriteFile(o.path, []byte("os upgrade did not finish"), 0600)
}

func (o *Outcome) Failed(err error) error {
	message := strings.ReplaceAll(fmt.Sprintf("os upgrade failed: %v", err), "\n", "; ")
	return os.WriteFile(o.path, []byte(message), 0600)
}

func (o *Outcome) Succeeded() error {
	err := os.Remove(o.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}
