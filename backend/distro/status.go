package distro

type Status struct {
	Release       Release `json:"release"`
	Target        string  `json:"target,omitempty"`
	TargetName    string  `json:"target_name,omitempty"`
	Upgrading     bool    `json:"upgrading"`
	RebootPending bool    `json:"reboot_pending"`
}
