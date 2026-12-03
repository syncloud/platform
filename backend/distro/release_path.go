package distro

type ReleasePath []string

var SupportedPath = ReleasePath{"buster", "bullseye", UpgradeTarget}

func (p ReleasePath) Last() string {
	return p[len(p)-1]
}

func (p ReleasePath) Known(codename string) bool {
	return p.index(codename) >= 0
}

func (p ReleasePath) Limit(target string) string {
	if target == "" {
		return ""
	}
	if !p.Known(target) {
		return p.Last()
	}
	return target
}

func (p ReleasePath) Before(current string, target string) bool {
	c := p.index(current)
	t := p.index(target)
	return c >= 0 && t >= 0 && c < t
}

func (p ReleasePath) index(codename string) int {
	for i, release := range p {
		if release == codename {
			return i
		}
	}
	return -1
}
