package main

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
)

const outcomeTimeFormat = "2006-01-02 15:04 UTC"

type Outcome struct {
	path string
	now  func() time.Time
}

func NewOutcome(path string, now func() time.Time) *Outcome {
	return &Outcome{path: path, now: now}
}

func (o *Outcome) Started() error {
	return os.WriteFile(o.path, []byte(fmt.Sprintf("os upgrade started at %s did not finish", o.timestamp())), 0600)
}

func (o *Outcome) Failed(err error) error {
	message := strings.ReplaceAll(fmt.Sprintf("os upgrade failed at %s: %v", o.timestamp(), err), "\n", "; ")
	return os.WriteFile(o.path, []byte(message), 0600)
}

func (o *Outcome) timestamp() string {
	return o.now().UTC().Format(outcomeTimeFormat)
}

func (o *Outcome) Succeeded() error {
	err := os.Remove(o.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}
