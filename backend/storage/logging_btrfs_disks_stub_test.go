package storage

import (
	"fmt"
	"strings"
)

type LoggingBtrfsDisksStub struct {
	steps *StepLog
}

func (b *LoggingBtrfsDisksStub) Update(existingDevices []string, newDevices []string, uuid string, _ bool) (string, error) {
	b.steps.add(fmt.Sprintf("update %s -> %s %s", strings.Join(existingDevices, ","), strings.Join(newDevices, ","), uuid))
	return uuid, nil
}
