package proxy

import (
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/dylanvgils/agentic-cli/internal/infra/hostfs"
	"github.com/dylanvgils/agentic-cli/internal/infra/redact"
	"github.com/dylanvgils/agentic-cli/internal/network/certs"
)

// ConfigFromEnv builds a Config from the proxy environment variables.
func ConfigFromEnv() (Config, error) {
	rulesJSON := os.Getenv(EnvRules)
	rules, err := LoadRules(rulesJSON)
	if err != nil {
		return Config{}, err
	}

	offset, _ := strconv.Atoi(os.Getenv(EnvTZOffset))
	monitor, _ := strconv.ParseBool(os.Getenv(EnvMonitor))
	clientNets := splitEnvValues(os.Getenv(EnvClientNets))

	return Config{
		Addr:            os.Getenv(EnvAddr),
		Rules:           rules,
		LogPath:         os.Getenv(EnvLog),
		TZOffsetSeconds: offset,
		Monitor:         monitor,
		CADir:           os.Getenv(EnvCADir),
		CredentialsPath: os.Getenv(EnvCredentials),
		ClientNets:      clientNets,
		AuthToken:       redact.String(os.Getenv(EnvAuthToken)),
	}, nil
}

// Config controls a proxy run.
type Config struct {
	Addr            string        // listen address, required
	Rules           []Rule        // allow rules; none blocks everything unless Monitor; hosts with paths need CADir
	LogPath         string        // JSON-lines access log file; entries are always logged too
	TZOffsetSeconds int           // host UTC offset for log times; the JSON log always stays UTC
	Monitor         bool          // log the allowlist verdict without enforcing it
	CADir           string        // per-run CA dir; set with CredentialsPath, which may list no credentials
	CredentialsPath string        // JSON credential list; empty disables injection
	ClientNets      []string      // CIDRs allowed to use the proxy; empty allows any client
	AuthToken       redact.String // token every client must send; empty asks for none
}

// Location returns the host's time zone from TZOffsetSeconds, for log times.
func (c Config) Location() *time.Location {
	return time.FixedZone("", c.TZOffsetSeconds)
}

// Run starts the forward proxy and blocks until it stops serving.
func Run(cfg Config) error {
	if cfg.Addr == "" {
		return fmt.Errorf("%s is not set", EnvAddr)
	}

	logFile, closeLog, err := openLog(cfg.LogPath)
	if err != nil {
		return err
	}
	defer closeLog()

	inject, err := loadInjector(cfg.CADir, cfg.CredentialsPath, len(pathRuleHosts(cfg.Rules)) > 0)
	if err != nil {
		return err
	}

	server := NewServer(NewAllowlist(cfg.Rules), NewLogger(logFile), cfg.Monitor, inject)

	handler, err := clientHandler(server, cfg.ClientNets, cfg.AuthToken, inject != nil)
	if err != nil {
		return err
	}

	listener, err := net.Listen("tcp", cfg.Addr)
	if err != nil {
		return err
	}
	slog.Info(ReadyMessage, "addr", listener.Addr().String())

	httpServer := newHTTPServer(handler)
	return httpServer.Serve(listener)
}

// openLog opens the JSON-lines log file; an empty path means none, a nil writer (entries are still logged).
func openLog(path string) (file io.Writer, closeFn func(), err error) {
	if path == "" {
		return nil, func() { /* no file to close */ }, nil
	}

	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, hostfs.Private.File())
	if err != nil {
		return nil, nil, fmt.Errorf("open proxy log %q: %w", path, err)
	}
	return f, func() { _ = f.Close() }, nil
}

// loadInjector loads the CA and credentials, nil when neither is set, then deletes the key and credential files.
func loadInjector(caDir, credsPath string, pathRules bool) (*Injector, error) {
	if caDir == "" && credsPath == "" {
		if pathRules {
			return nil, fmt.Errorf("%s with paths needs %s and %s to decrypt their hosts", EnvRules, EnvCADir, EnvCredentials)
		}
		return nil, nil
	}
	if caDir == "" || credsPath == "" {
		return nil, fmt.Errorf("%s and %s must be set together", EnvCADir, EnvCredentials)
	}

	ca, err := loadCA(caDir)
	if err != nil {
		return nil, err
	}

	creds, err := LoadCredentials(credsPath)
	if err != nil {
		return nil, err
	}

	keyPath := filepath.Join(caDir, CAKeyFile)
	removeSecretFiles(keyPath, credsPath)
	return NewInjector(ca, creds), nil
}

// removeSecretFiles deletes paths, warning instead of failing since the volume is removed with the container anyway.
func removeSecretFiles(paths ...string) {
	for _, path := range paths {
		if err := os.Remove(path); err != nil {
			slog.Warn("could not remove secret file", "path", path, "err", err)
		}
	}
}

// loadCA reads the CA from CACertFile and CAKeyFile in dir.
func loadCA(dir string) (certs.CA, error) {
	certPath := filepath.Join(dir, CACertFile)
	certPEM, err := os.ReadFile(certPath)
	if err != nil {
		return certs.CA{}, fmt.Errorf("read proxy CA: %w", err)
	}

	keyPath := filepath.Join(dir, CAKeyFile)
	keyPEM, err := os.ReadFile(keyPath)
	if err != nil {
		return certs.CA{}, fmt.Errorf("read proxy CA key: %w", err)
	}

	ca, err := certs.LoadCA(certPEM, keyPEM)
	if err != nil {
		return certs.CA{}, fmt.Errorf("load proxy CA: %w", err)
	}
	if !ca.Scoped() {
		return certs.CA{}, fmt.Errorf("proxy CA must be name-constrained to the hosts it decrypts")
	}
	return ca, nil
}

// splitEnvValues splits a comma-separated value string and skips empty parts.
func splitEnvValues(value string) []string {
	var result []string

	for pair := range strings.SplitSeq(value, ",") {
		pair = strings.TrimSpace(pair)
		if pair == "" {
			continue
		}
		result = append(result, pair)
	}

	return result
}
