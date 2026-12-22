package storage

import "github.com/syncloud/platform/storage/kernel"

type KernelStub struct {
	dmesg string
	marks []string
}

func (k *KernelStub) Events() (*kernel.Events, error) {
	return kernel.NewEvents(kernel.ParseLines(k.dmesg)), nil
}

func (k *KernelStub) Mark(text string) error {
	k.marks = append(k.marks, text)
	return nil
}
