package snap

import (
	"io"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestStallReader_ResetsTheTimerOnEveryReadWithData(t *testing.T) {
	timer := &StallTimerStub{}
	reader := NewStallReader(iotest.OneByteReader(strings.NewReader("abc")), timer, 7*time.Second)
	content, err := io.ReadAll(reader)
	assert.NoError(t, err)
	assert.Equal(t, "abc", string(content))
	assert.Equal(t, []time.Duration{7 * time.Second, 7 * time.Second, 7 * time.Second}, timer.Resets())
}

func TestStallReader_LeavesTheTimerAloneWithoutData(t *testing.T) {
	timer := &StallTimerStub{}
	reader := NewStallReader(strings.NewReader(""), timer, time.Second)
	_, err := io.ReadAll(reader)
	assert.NoError(t, err)
	assert.Empty(t, timer.Resets())
}
