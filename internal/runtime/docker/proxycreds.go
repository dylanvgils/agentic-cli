package docker

import (
	"archive/tar"
	"bytes"
	"fmt"
	"path"
	"time"

	"github.com/dylanvgils/agentic-cli/internal/infra/platform"
	"github.com/dylanvgils/agentic-cli/internal/network/proxy"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

// archiveFile is one file written into a tar archive.
type archiveFile struct {
	name    string
	content []byte
}

// copyCredentials streams the run's CA, its key and the credential list, which may be empty, into the created
// container's volume, which lives on the Docker host's disk until the proxy deletes the secret files at startup; a
// no-op when the proxy doesn't decrypt.
func (h proxyHandle) copyCredentials() error {
	if !h.decrypts() {
		return nil
	}

	archive, err := credentialArchive(*h.ca, h.credentials, h.user)
	if err != nil {
		return err
	}

	// --archive keeps the tar's owner, so the proxy user can read the 0600 files and delete them from its 0700 dir
	dest := h.container + ":" + proxyRunMountDir
	if _, err := h.client.runWithStdin(bytes.NewReader(archive), "cp", arg("archive"), "-", dest); err != nil {
		return fmt.Errorf("copy proxy credentials: %w", err)
	}
	return nil
}

// credentialArchive returns a tar of ca, its key and creds in proxyCredentialsSubdir, all owned by owner.
func credentialArchive(ca sandbox.ProxyCA, creds []proxy.Credential, owner platform.User) ([]byte, error) {
	files, err := credentialFiles(ca, creds)
	if err != nil {
		return nil, err
	}
	return tarFiles(proxyCredentialsSubdir, files, owner.UID, owner.GID)
}

// credentialFiles returns ca, its key and creds as proxy files.
func credentialFiles(ca sandbox.ProxyCA, creds []proxy.Credential) ([]archiveFile, error) {
	credsJSON, err := proxy.MarshalCredentials(creds)
	if err != nil {
		return nil, fmt.Errorf("encode proxy credentials: %w", err)
	}

	return []archiveFile{
		{proxy.CACertFile, ca.CertPEM},
		{proxy.CAKeyFile, ca.KeyPEM},
		{proxyCredentialsFile, credsJSON},
	}, nil
}

// tarFiles returns a tar of files as 0600 regular files in a 0700 dir, all owned by uid:gid.
func tarFiles(dir string, files []archiveFile, uid, gid int) ([]byte, error) {
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)

	dirHeader := &tar.Header{
		Typeflag: tar.TypeDir,
		Name:     dir + "/",
		Mode:     0o700,
		Uid:      uid,
		Gid:      gid,
		ModTime:  time.Now(),
	}
	if err := tw.WriteHeader(dirHeader); err != nil {
		return nil, fmt.Errorf("archive proxy %s: %w", dir, err)
	}

	for _, file := range files {
		header := &tar.Header{
			Name:    path.Join(dir, file.name),
			Mode:    0o600,
			Size:    int64(len(file.content)),
			Uid:     uid,
			Gid:     gid,
			ModTime: time.Now(),
		}
		if err := tw.WriteHeader(header); err != nil {
			return nil, fmt.Errorf("archive proxy %s: %w", file.name, err)
		}
		if _, err := tw.Write(file.content); err != nil {
			return nil, fmt.Errorf("archive proxy %s: %w", file.name, err)
		}
	}
	if err := tw.Close(); err != nil {
		return nil, fmt.Errorf("archive proxy credentials: %w", err)
	}

	return buf.Bytes(), nil
}

// proxyCredentials gives each credential a random placeholder for this run and returns the proxy's credentials plus the
// tool env setting each credential's env vars to its placeholder, plus its host env.
func proxyCredentials(creds []sandbox.Credential) ([]proxy.Credential, []string, error) {
	var proxyCreds []proxy.Credential
	var env []string
	for _, cred := range creds {
		placeholder, err := sandbox.NewPlaceholder(cred.Format)
		if err != nil {
			return nil, nil, err
		}

		proxyCreds = append(proxyCreds, proxy.Credential{
			Hosts:       cred.Hosts,
			Headers:     cred.Headers,
			Placeholder: placeholder,
			Secret:      cred.Secret,
			Registry:    cred.IsRegistryLogin(),
		})
		env = append(env, credentialEnv(cred, placeholder)...)
	}

	if err := proxy.ValidateCredentials(proxyCreds); err != nil {
		return nil, nil, fmt.Errorf("proxy credentials: %w", err)
	}
	return proxyCreds, env, nil
}

// registryLogins returns creds' registry logins; injected has their placeholders, in the same order.
func registryLogins(creds []sandbox.Credential, injected []proxy.Credential) []sandbox.RegistryLogin {
	var logins []sandbox.RegistryLogin
	for i, cred := range creds {
		if cred.IsRegistryLogin() {
			logins = append(logins, cred.RegistryLogin(injected[i].Placeholder))
		}
	}
	return logins
}

// credentialEnv returns the tool env for cred, with placeholder as its value; none for a registry login.
func credentialEnv(cred sandbox.Credential, placeholder string) []string {
	if cred.IsRegistryLogin() {
		return nil
	}

	var env []string
	for _, name := range append([]string{cred.Name}, cred.Aliases...) {
		env = append(env, sandbox.EnvEntry(name, placeholder))
	}
	return append(env, cred.HostEnv...)
}
