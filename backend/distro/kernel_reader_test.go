package distro

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestKernelReader_Read(t *testing.T) {
	file := filepath.Join(t.TempDir(), "osrelease")
	assert.NoError(t, os.WriteFile(file, []byte("5.11.0-odroid-arm64\n"), 0644))
	kernel, err := NewKernelReader(file).Read()
	assert.NoError(t, err)
	assert.Equal(t, "5.11.0-odroid-arm64", kernel)
}

func TestKernelReader_Empty(t *testing.T) {
	file := filepath.Join(t.TempDir(), "osrelease")
	assert.NoError(t, os.WriteFile(file, []byte("\n"), 0644))
	_, err := NewKernelReader(file).Read()
	assert.Error(t, err)
}
