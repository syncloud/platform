package rest

type defaultAppConfigStub struct {
	app string
	err error
}

func (s *defaultAppConfigStub) GetDefaultApp() string {
	return s.app
}

func (s *defaultAppConfigStub) SetDefaultApp(app string) error {
	if s.err != nil {
		return s.err
	}
	s.app = app
	return nil
}

func (s *defaultAppConfigStub) Url(app string) string {
	return "https://" + app + ".example.com"
}
