package update

type SnapdUpgraderStub struct {
	versions []string
}

func (s *SnapdUpgraderStub) Upgrade(version string) error {
	s.versions = append(s.versions, version)
	return nil
}
