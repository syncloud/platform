package rest

type AuthConfig interface {
	InitConfig() error
	WaitForReady() error
	IsOIDCClient(id string) (bool, error)
}
