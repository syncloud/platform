package rest

type DefaultAppConfig interface {
	GetDefaultApp() string
	SetDefaultApp(app string) error
	Url(app string) string
}
