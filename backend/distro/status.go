package distro

type Status struct {
	Release       Release `json:"release"`
	Target        string  `json:"target,omitempty"`
	TargetName    string  `json:"target_name,omitempty"`
	Allowed       bool    `json:"allowed"`
	Upgrading     bool    `json:"upgrading"`
	RebootPending bool    `json:"reboot_pending"`
	Failure       string  `json:"failure,omitempty"`
}
