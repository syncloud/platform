package auth

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"github.com/google/uuid"
	"github.com/syncloud/platform/cli"
	"github.com/syncloud/platform/config"
	"github.com/syncloud/platform/parser"
	"go.uber.org/zap"
	"io"
	_ "modernc.org/sqlite"
	"os"
	"path"
	"path/filepath"
	"sync"
)

type Web interface {
	InitConfig() error
	WaitForReady() error
}

func autheliaDSN(sqlitePath string) string {
	return fmt.Sprintf("file:%s?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)", sqlitePath)
}

type Variables struct {
	Domain           string
	AppUrl           string
	EncryptionKey    string
	JwtSecret        string
	HmacSecret       string
	DeviceUrl        string
	AuthUrl          string
	IsActivated      bool
	TwoFactorEnabled bool
	OIDCClients      []config.OIDCClient
}

type HealthWaiter interface {
	WaitForReady() error
}

type Authelia struct {
	mutex          *sync.Mutex
	inputDir       string
	outDir         string
	keyFile        string
	secretFile     string
	jwksKeyFile    string
	hmacSecretFile string
	socketPath     string
	userConfig     UserConfig
	oidc           OIDC
	systemd        Systemd
	generator      PasswordGenerator
	executor       cli.Executor
	health         HealthWaiter
	logger         *zap.Logger
}

type UserConfig interface {
	GetDeviceDomain() string
	DeviceUrl() string
	Url(app string) string
	IsActivated() bool
	IsTwoFactorEnabled() bool
	GetDefaultApp() string
}

type OIDC interface {
	Clients() ([]config.OIDCClient, error)
	AddClient(client config.OIDCClient) error
}

type Systemd interface {
	RestartService(service string) error
}

type PasswordGenerator interface {
	Generate() (Secret, error)
}

const (
	KeyFile    = "authelia.storage.encryption.key"
	SecretFile = "authelia.jwt.secret"
	JwksKey    = "authelia.jwks.key"
	HmacSecret = "authelia.hmac_secret.key"
)

func NewAuthelia(
	inputDir string,
	outDir string,
	outSecretDir string,
	socketPath string,
	userConfig UserConfig,
	oidc OIDC,
	systemd Systemd,
	generator PasswordGenerator,
	executor cli.Executor,
	health HealthWaiter,
	logger *zap.Logger,
) *Authelia {
	return &Authelia{
		mutex:          &sync.Mutex{},
		inputDir:       inputDir,
		outDir:         outDir,
		keyFile:        path.Join(outSecretDir, KeyFile),
		secretFile:     path.Join(outSecretDir, SecretFile),
		jwksKeyFile:    path.Join(outSecretDir, JwksKey),
		hmacSecretFile: path.Join(outSecretDir, HmacSecret),
		socketPath:     socketPath,
		userConfig:     userConfig,
		oidc:           oidc,
		systemd:        systemd,
		generator:      generator,
		executor:       executor,
		health:         health,
		logger:         logger,
	}
}

func (w *Authelia) RegisterOIDCClient(
	id string,
	redirectURIs []string,
	requirePkce bool,
	tokenEndpointAuthMethod string,
) (string, error) {
	secret, err := w.generator.Generate()
	if err != nil {
		return "", err
	}

	err = w.oidc.AddClient(config.OIDCClient{
		ID:                      id,
		Secret:                  secret.Hash,
		RedirectURIs:            redirectURIs,
		RequirePkce:             requirePkce,
		TokenEndpointAuthMethod: tokenEndpointAuthMethod,
	})
	if err != nil {
		return "", err
	}
	err = w.InitConfig()
	if err != nil {
		return "", err
	}
	err = w.WaitForReady()
	if err != nil {
		return "", err
	}
	return secret.Password, nil
}

func (w *Authelia) InitConfig() error {
	w.mutex.Lock()
	defer w.mutex.Unlock()
	activated := w.userConfig.IsActivated()
	encryptionKey, err := getOrCreateUuid(w.keyFile)
	if err != nil {
		return err
	}
	jwtSecret, err := getOrCreateUuid(w.secretFile)
	if err != nil {
		return err
	}
	hmacSecret, err := getOrCreateUuid(w.hmacSecretFile)
	if err != nil {
		return err
	}
	err = createRsaKeyFileIfMissing(w.jwksKeyFile)
	if err != nil {
		return err
	}

	clients, err := w.oidc.Clients()
	if err != nil {
		return err
	}
	defaultApp := w.userConfig.GetDefaultApp()
	for i := range clients {
		urls := []string{w.userConfig.Url(clients[i].ID)}
		if clients[i].ID == defaultApp {
			urls = append(urls, w.userConfig.Url("www"))
		}
		var redirectURIs []string
		for _, url := range urls {
			for _, redirectURI := range clients[i].RedirectURIs {
				redirectURIs = append(redirectURIs, url+redirectURI)
			}
		}
		clients[i].RedirectURIs = redirectURIs
	}
	variables := Variables{
		Domain:           w.userConfig.GetDeviceDomain(),
		EncryptionKey:    encryptionKey,
		JwtSecret:        jwtSecret,
		HmacSecret:       hmacSecret,
		DeviceUrl:        w.userConfig.DeviceUrl(),
		AuthUrl:          w.userConfig.Url("auth"),
		IsActivated:      activated,
		TwoFactorEnabled: w.userConfig.IsTwoFactorEnabled(),
		OIDCClients:      clients,
	}

	tmpDir := w.outDir + ".tmp"
	err = os.RemoveAll(tmpDir)
	if err != nil {
		return err
	}
	err = os.MkdirAll(tmpDir, 0755)
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmpDir)

	err = copyAssetsDir(
		path.Join(w.inputDir, "assets"),
		path.Join(tmpDir, "assets"),
	)
	if err != nil {
		w.logger.Warn("unable to copy authelia assets", zap.Error(err))
	}
	_ = os.MkdirAll(path.Join(w.outDir, "assets"), 0755)

	err = parser.Generate(
		w.inputDir,
		tmpDir,
		variables,
	)
	if err != nil {
		return err
	}

	output, err := w.executor.CombinedOutput(
		"snap", "run", "platform.authelia-cli",
		"validate-config",
		"--config", path.Join(tmpDir, "config.yml"),
		"--config.experimental.filters", "template",
	)
	if err != nil {
		return fmt.Errorf("authelia config validation failed, contact support: %s", string(output))
	}

	err = copyDir(tmpDir, w.outDir)
	if err != nil {
		return err
	}

	err = w.systemd.RestartService("platform.authelia")
	if err != nil {
		w.logger.Error("unable to restart authelia", zap.Error(err))
		return err
	}

	return nil
}

func (w *Authelia) IsOIDCClient(id string) (bool, error) {
	clients, err := w.oidc.Clients()
	if err != nil {
		return false, err
	}
	for _, client := range clients {
		if client.ID == id {
			return true, nil
		}
	}
	return false, nil
}

func (w *Authelia) WaitForReady() error {
	return w.health.WaitForReady()
}

func copyDir(srcDir string, dstDir string) error {
	err := os.MkdirAll(dstDir, 0755)
	if err != nil {
		return err
	}
	entries, err := os.ReadDir(srcDir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		src := filepath.Join(srcDir, entry.Name())
		dst := filepath.Join(dstDir, entry.Name())
		if entry.IsDir() {
			err = copyDir(src, dst)
			if err != nil {
				return err
			}
			continue
		}
		srcFile, err := os.Open(src)
		if err != nil {
			return err
		}
		dstFile, err := os.Create(dst)
		if err != nil {
			srcFile.Close()
			return err
		}
		_, err = io.Copy(dstFile, srcFile)
		srcFile.Close()
		dstFile.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

func getOrCreateUuid(file string) (string, error) {
	_, err := os.Stat(file)
	if os.IsNotExist(err) {
		secret := uuid.New().String()
		err = os.WriteFile(file, []byte(secret), 0644)
		return secret, err
	}
	content, err := os.ReadFile(file)
	if err != nil {
		return "", err
	}
	return string(content), nil
}

func copyAssetsDir(srcDir string, dstDir string) error {
	_, err := os.Stat(srcDir)
	if os.IsNotExist(err) {
		return nil
	}
	err = os.MkdirAll(dstDir, 0755)
	if err != nil {
		return err
	}
	entries, err := os.ReadDir(srcDir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		src := filepath.Join(srcDir, entry.Name())
		dst := filepath.Join(dstDir, entry.Name())
		srcFile, err := os.Open(src)
		if err != nil {
			return err
		}
		dstFile, err := os.Create(dst)
		if err != nil {
			srcFile.Close()
			return err
		}
		_, err = io.Copy(dstFile, srcFile)
		srcFile.Close()
		dstFile.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

func createRsaKeyFileIfMissing(file string) error {
	_, err := os.Stat(file)
	if err == nil || !os.IsNotExist(err) {
		return err
	}
	key, err := rsa.GenerateKey(rand.Reader, 4096)
	if err != nil {
		return err
	}
	keyPEM := pem.EncodeToMemory(
		&pem.Block{
			Type:  "RSA PRIVATE KEY",
			Bytes: x509.MarshalPKCS1PrivateKey(key),
		},
	)

	err = os.WriteFile(file, keyPEM, 0700)
	if err != nil {
		return err
	}
	return nil
}
