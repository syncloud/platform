package distro

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
)

func write(t *testing.T, content string) string {
	file := filepath.Join(t.TempDir(), "os-release")
	assert.NoError(t, os.WriteFile(file, []byte(content), 0644))
	return file
}

func TestReleaseReader_Buster(t *testing.T) {
	file := write(t, `PRETTY_NAME="Debian GNU/Linux 10 (buster)"
NAME="Debian GNU/Linux"
VERSION_ID="10"
VERSION="10 (buster)"
VERSION_CODENAME=buster
ID=debian
`)
	release, err := NewReleaseReader(file).Read()
	assert.NoError(t, err)
	assert.Equal(t, &Release{Id: "debian", VersionId: "10", Codename: "buster", PrettyName: "Debian GNU/Linux 10 (buster)"}, release)
}

func TestReleaseReader_WithoutCodename(t *testing.T) {
	file := write(t, `PRETTY_NAME="Debian GNU/Linux"
ID=debian
`)
	_, err := NewReleaseReader(file).Read()
	assert.Error(t, err)
}

func TestReleaseReader_Missing(t *testing.T) {
	_, err := NewReleaseReader(filepath.Join(t.TempDir(), "missing")).Read()
	assert.Error(t, err)
}
