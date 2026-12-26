package smart

type NvmeHealthLog struct {
	AvailableSpare int64 `json:"available_spare"`
	PercentageUsed int64 `json:"percentage_used"`
	MediaErrors    int64 `json:"media_errors"`
}
