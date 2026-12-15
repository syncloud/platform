package distro

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestUpgradeReport_EmptyUntilSet(t *testing.T) {
	report := NewUpgradeReport()
	assert.Equal(t, "", report.Get())
	report.Set("waiting")
	assert.Equal(t, "waiting", report.Get())
}
