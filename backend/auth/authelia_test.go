package auth

import (
	"fmt"
	"github.com/stretchr/testify/assert"
	"github.com/syncloud/platform/config"
	"github.com/syncloud/platform/log"
	"gopkg.in/yaml.v3"
	"os"
	"path"
	"testing"
)

type UserConfigStub struct {
	domain     string
	activated  bool
	defaultApp string
}

func (u *UserConfigStub) GetDefaultApp() string {
	return u.defaultApp
}

func (u *UserConfigStub) IsTwoFactorEnabled() bool {
	return false
}

func (u *UserConfigStub) IsActivated() bool {
	return u.activated
}

func (u *UserConfigStub) Url(app string) string {
	return fmt.Sprintf("https://%s.%s", app, u.domain)
}

func (u *UserConfigStub) DeviceUrl() string {
	return fmt.Sprintf("https://auth.%s", u.domain)
}

func (u *UserConfigStub) GetDeviceDomain() string {
	return u.domain
}

type OIDCStub struct {
	clients []config.OIDCClient
}

func (o *OIDCStub) AddClient(client config.OIDCClient) error {
	return nil
}

func (o *OIDCStub) Clients() ([]config.OIDCClient, error) {
	return o.clients, nil
}

type SystemdStub struct {
}

func (s *SystemdStub) RestartService(_ string) error {
	return nil
}

type PasswordGeneratorStub struct {
}

func (p *PasswordGeneratorStub) Generate() (Secret, error) {
	return Secret{Password: "pass", Hash: "hash"}, nil
}

type AutheliaHealthStub struct {
}

func (h *AutheliaHealthStub) WaitForReady() error {
	return nil
}

func TestAutheliaInit(t *testing.T) {
	userConfig := &UserConfigStub{domain: "www.localhost", activated: false}
	outDir := t.TempDir()
	secretDir := t.TempDir()
	a := NewAuthelia("../../config/authelia", outDir, secretDir, "/tmp/authelia.socket", userConfig, &OIDCStub{}, &SystemdStub{}, &PasswordGeneratorStub{}, &ExecutorStub{}, &AutheliaHealthStub{}, log.Default())
	err := a.InitConfig()
	assert.NoError(t, err)

	assert.FileExists(t, path.Join(secretDir, KeyFile))
	assert.FileExists(t, path.Join(secretDir, SecretFile))

	body, err := os.ReadFile(path.Join(outDir, "config.yml"))
	assert.Nil(t, err)
	assert.Contains(t, string(body), `auth.www.localhost`)
}

func TestAutheliaReInit(t *testing.T) {
	userConfig := &UserConfigStub{domain: "example.com", activated: true}
	outDir := t.TempDir()
	secretDir := t.TempDir()

	keyFilePath := path.Join(secretDir, KeyFile)
	err := os.WriteFile(keyFilePath, []byte("key"), 0644)
	assert.Nil(t, err)

	secretFilePath := path.Join(secretDir, SecretFile)
	err = os.WriteFile(secretFilePath, []byte("secret"), 0644)
	assert.Nil(t, err)

	a := NewAuthelia("../../config/authelia", outDir, secretDir, "/tmp/authelia.socket", userConfig, &OIDCStub{}, &SystemdStub{}, &PasswordGeneratorStub{}, &ExecutorStub{}, &AutheliaHealthStub{}, log.Default())
	err = a.InitConfig()
	assert.Nil(t, err)

	body, err := os.ReadFile(keyFilePath)
	assert.Nil(t, err)
	assert.Contains(t, string(body), `key`)

	body, err = os.ReadFile(secretFilePath)
	assert.Nil(t, err)
	assert.Contains(t, string(body), `secret`)

	body, err = os.ReadFile(path.Join(outDir, "config.yml"))
	assert.Nil(t, err)
	assert.Contains(t, string(body), `auth.example.com`)
}

type Config struct {
	IdentityProviders IdentityProvider `yaml:"identity_providers"`
}

type IdentityProvider struct {
	OIDC oidcSection `yaml:"oidc"`
}

type oidcSection struct {
	Clients []Client `yaml:"clients"`
}

type Client struct {
	ClientID     string   `yaml:"client_id"`
	ClientSecret string   `yaml:"client_secret"`
	RedirectUris []string `yaml:"redirect_uris"`
	ConsentMode  string   `yaml:"consent_mode"`
}

func TestAutheliaClients(t *testing.T) {
	userConfig := &UserConfigStub{domain: "example.com", activated: false}
	oidc := &OIDCStub{clients: []config.OIDCClient{
		{ID: "app1", Secret: "app1secret", RedirectURIs: []string{"/callback1"}},
		{ID: "app2", Secret: "app2secret", RedirectURIs: []string{"/callback2", "/mobile2"}},
	}}
	outDir := t.TempDir()
	secretDir := t.TempDir()
	a := NewAuthelia("../../config/authelia", outDir, secretDir, "/tmp/authelia.socket", userConfig, oidc, &SystemdStub{}, &PasswordGeneratorStub{}, &ExecutorStub{}, &AutheliaHealthStub{}, log.Default())
	err := a.InitConfig()
	assert.NoError(t, err)

	body, err := os.ReadFile(path.Join(outDir, "config.yml"))
	assert.NoError(t, err)

	gen := Config{}
	err = yaml.Unmarshal(body, &gen)
	assert.NoError(t, err)

	assert.Len(t, gen.IdentityProviders.OIDC.Clients, 3)
	assert.Equal(t, "syncloud", gen.IdentityProviders.OIDC.Clients[0].ClientID)
	assert.Equal(t, "implicit", gen.IdentityProviders.OIDC.Clients[0].ConsentMode)

	assert.Equal(t, "app1", gen.IdentityProviders.OIDC.Clients[1].ClientID)
	assert.Equal(t, "app1secret", gen.IdentityProviders.OIDC.Clients[1].ClientSecret)
	assert.Equal(t, "implicit", gen.IdentityProviders.OIDC.Clients[1].ConsentMode)
	assert.Len(t, gen.IdentityProviders.OIDC.Clients[1].RedirectUris, 1)
	assert.Equal(t, "https://app1.example.com/callback1", gen.IdentityProviders.OIDC.Clients[1].RedirectUris[0])

	assert.Equal(t, "app2", gen.IdentityProviders.OIDC.Clients[2].ClientID)
	assert.Equal(t, "app2secret", gen.IdentityProviders.OIDC.Clients[2].ClientSecret)
	assert.Equal(t, "implicit", gen.IdentityProviders.OIDC.Clients[2].ConsentMode)
	assert.Len(t, gen.IdentityProviders.OIDC.Clients[2].RedirectUris, 2)
	assert.Equal(t, "https://app2.example.com/callback2", gen.IdentityProviders.OIDC.Clients[2].RedirectUris[0])
	assert.Equal(t, "https://app2.example.com/mobile2", gen.IdentityProviders.OIDC.Clients[2].RedirectUris[1])
}

func TestAutheliaClients_DefaultAppAlsoRedirectsToWww(t *testing.T) {
	userConfig := &UserConfigStub{domain: "example.com", defaultApp: "app2"}
	oidc := &OIDCStub{clients: []config.OIDCClient{
		{ID: "app1", Secret: "app1secret", RedirectURIs: []string{"/callback1"}},
		{ID: "app2", Secret: "app2secret", RedirectURIs: []string{"/callback2", "/mobile2"}},
	}}
	outDir := t.TempDir()
	a := NewAuthelia("../../config/authelia", outDir, t.TempDir(), "/tmp/authelia.socket", userConfig, oidc, &SystemdStub{}, &PasswordGeneratorStub{}, &ExecutorStub{}, &AutheliaHealthStub{}, log.Default())
	assert.NoError(t, a.InitConfig())

	body, err := os.ReadFile(path.Join(outDir, "config.yml"))
	assert.NoError(t, err)
	gen := Config{}
	assert.NoError(t, yaml.Unmarshal(body, &gen))

	assert.Equal(t, []string{"https://app1.example.com/callback1"}, gen.IdentityProviders.OIDC.Clients[1].RedirectUris)
	assert.Equal(t, []string{
		"https://app2.example.com/callback2",
		"https://app2.example.com/mobile2",
		"https://www.example.com/callback2",
		"https://www.example.com/mobile2",
	}, gen.IdentityProviders.OIDC.Clients[2].RedirectUris)
}

func TestAutheliaIsOIDCClient(t *testing.T) {
	oidc := &OIDCStub{clients: []config.OIDCClient{{ID: "app1", RedirectURIs: []string{"/callback1"}}}}
	a := NewAuthelia("../../config/authelia", t.TempDir(), t.TempDir(), "/tmp/authelia.socket", &UserConfigStub{domain: "example.com"}, oidc, &SystemdStub{}, &PasswordGeneratorStub{}, &ExecutorStub{}, &AutheliaHealthStub{}, log.Default())
	client, err := a.IsOIDCClient("app1")
	assert.NoError(t, err)
	assert.True(t, client)
	client, err = a.IsOIDCClient("app2")
	assert.NoError(t, err)
	assert.False(t, client)
}
