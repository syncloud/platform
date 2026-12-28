package rest

type defaultAppConfigStub struct {
	app string
}

func (s *defaultAppConfigStub) GetDefaultApp() string {
	return s.app
}

func (s *defaultAppConfigStub) SetDefaultApp(app string) {
	s.app = app
}

func (s *defaultAppConfigStub) Url(app string) string {
	return "https://" + app + ".example.com"
}
