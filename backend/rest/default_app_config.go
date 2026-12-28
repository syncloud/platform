package rest

type DefaultAppConfig interface {
	GetDefaultApp() string
	SetDefaultApp(app string)
	Url(app string) string
}
