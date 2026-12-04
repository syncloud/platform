package distro

type Release struct {
	Id         string `json:"id"`
	VersionId  string `json:"version_id"`
	Codename   string `json:"codename"`
	PrettyName string `json:"pretty_name"`
}
