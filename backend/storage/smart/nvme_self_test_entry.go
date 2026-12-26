package smart

const (
	NvmeResultCompleted            = 0x0
	NvmeResultUnknownSegmentFailed = 0x6
	NvmeResultSegmentsFailed       = 0x7
)

type NvmeSelfTestEntry struct {
	Code         NvmeCode `json:"self_test_code"`
	Result       NvmeCode `json:"self_test_result"`
	PowerOnHours int64    `json:"power_on_hours"`
}

func (e NvmeSelfTestEntry) Passed() *bool {
	switch e.Result.Value {
	case NvmeResultCompleted:
		passed := true
		return &passed
	case NvmeResultUnknownSegmentFailed, NvmeResultSegmentsFailed:
		passed := false
		return &passed
	}
	return nil
}
