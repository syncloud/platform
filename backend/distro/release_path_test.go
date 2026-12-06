package distro

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestReleasePath_EndsAtUpgradeTarget(t *testing.T) {
	assert.Equal(t, UpgradeTarget, SupportedPath.Last())
}

func TestReleasePath_Known(t *testing.T) {
	assert.True(t, SupportedPath.Known("bullseye"))
	assert.True(t, SupportedPath.Known("bookworm"))
	assert.False(t, SupportedPath.Known("trixie"))
	assert.False(t, SupportedPath.Known("bookwrom"))
	assert.False(t, SupportedPath.Known(""))
}

func TestReleasePath_Before(t *testing.T) {
	assert.True(t, SupportedPath.Before("buster", "bookworm"))
	assert.True(t, SupportedPath.Before("buster", "bullseye"))
	assert.False(t, SupportedPath.Before("bullseye", "bullseye"))
	assert.False(t, SupportedPath.Before("bookworm", "bullseye"))
	assert.False(t, SupportedPath.Before("stretch", "bookworm"))
	assert.False(t, SupportedPath.Before("trixie", "bookworm"))
}
