package smart

type NvmeSelfTestLog struct {
	CurrentOperation  NvmeCode            `json:"current_self_test_operation"`
	CompletionPercent int                 `json:"current_self_test_completion_percent"`
	Table             []NvmeSelfTestEntry `json:"table"`
}

func (l *NvmeSelfTestLog) Running() bool {
	return l.CurrentOperation.Value != 0
}
