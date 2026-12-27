package rest

type PublicWebConfig interface {
	InitConfig() error
	ReloadPublic() error
}
