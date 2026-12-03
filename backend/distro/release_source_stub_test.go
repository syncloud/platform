package distro

type ReleaseSourceStub struct {
	codename string
}

func (r *ReleaseSourceStub) Read() (*Release, error) {
	return &Release{Id: "debian", Codename: r.codename, PrettyName: "Debian " + r.codename}, nil
}
