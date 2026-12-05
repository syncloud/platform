package distro

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestReleasePath_EndsAtUpgradeTarget(t *testing.T) {
	assert.Equal(t, UpgradeTarget, SupportedPath.Last())
}

func TestReleasePath_Limit_NotEnabled(t *testing.T) {
	assert.Equal(t, "", SupportedPath.Limit(""))
}

func TestReleasePath_Limit_KnownTarget(t *testing.T) {
	assert.Equal(t, "bullseye", SupportedPath.Limit("bullseye"))
	assert.Equal(t, "bookworm", SupportedPath.Limit("bookworm"))
}

func TestReleasePath_Limit_UnknownTargetIsNewerThanEverythingKnown(t *testing.T) {
	assert.Equal(t, "bookworm", SupportedPath.Limit("trixie"))
}

func TestReleasePath_Before(t *testing.T) {
	assert.True(t, SupportedPath.Before("buster", "bookworm"))
	assert.True(t, SupportedPath.Before("buster", "bullseye"))
	assert.False(t, SupportedPath.Before("bullseye", "bullseye"))
	assert.False(t, SupportedPath.Before("bookworm", "bullseye"))
	assert.False(t, SupportedPath.Before("stretch", "bookworm"))
	assert.False(t, SupportedPath.Before("trixie", "bookworm"))
}
