package smart

import (
	"github.com/stretchr/testify/assert"
	"testing"
)

func TestNvmeSelfTestEntry_Passed(t *testing.T) {
	passed := true
	failed := false
	cases := map[int]*bool{
		0x0: &passed,
		0x1: nil,
		0x2: nil,
		0x5: nil,
		0x6: &failed,
		0x7: &failed,
		0x8: nil,
	}
	for result, expected := range cases {
		entry := NvmeSelfTestEntry{Result: NvmeCode{Value: result}}
		assert.Equal(t, expected, entry.Passed(), "result 0x%x", result)
	}
}
