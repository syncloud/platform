package distro

import (
	"fmt"
	"os"
	"strings"
)

const KernelReleaseFile = "/proc/sys/kernel/osrelease"

type KernelReader struct {
	file string
}

func NewKernelReader(file string) *KernelReader {
	return &KernelReader{file: file}
}

func (k *KernelReader) Read() (string, error) {
	content, err := os.ReadFile(k.file)
	if err != nil {
		return "", err
	}
	kernel := strings.TrimSpace(string(content))
	if kernel == "" {
		return "", fmt.Errorf("%s is empty", k.file)
	}
	return kernel, nil
}
