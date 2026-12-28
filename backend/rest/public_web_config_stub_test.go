package rest

type publicWebConfigStub struct {
	config      *defaultAppConfigStub
	renderedFor []string
	reloads     int
}

func (s *publicWebConfigStub) InitConfig() error {
	s.renderedFor = append(s.renderedFor, s.config.app)
	return nil
}

func (s *publicWebConfigStub) ReloadPublic() error {
	s.reloads++
	return nil
}
