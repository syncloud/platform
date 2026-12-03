package update

type Plan struct {
	Current string   `json:"current,omitempty"`
	Steps   []string `json:"steps"`
	Error   string   `json:"error,omitempty"`
}
