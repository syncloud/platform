package update

type Progress struct {
	Running bool   `json:"running"`
	Step    string `json:"step,omitempty"`
	Error   string `json:"error,omitempty"`
}
