package toolimage

import (
	_ "embed" // for the dockerd scripts
	"fmt"

	"github.com/dylanvgils/agentic-cli/internal/image/buildsteps"
	df "github.com/dylanvgils/agentic-cli/internal/image/dockerfile"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

const (
	// dockerdConfigDir is the tool's DOCKER_CONFIG in the VM, kept off any host mount as its proxy URL holds the token.
	dockerdConfigDir = "/tmp/agentic-docker"
)

// dockerdEntrypointScriptText is DockerdEntrypoint's script.
//
//go:embed dockerd-entrypoint.sh
var dockerdEntrypointScriptText string

// dockerdInitScriptText is DockerdInit's script.
//
//go:embed dockerd-init.sh
var dockerdInitScriptText string

// dockerdEntrypointVars are the values dockerd-entrypoint.sh references.
type dockerdEntrypointVars struct {
	Entrypoint     string
	HostAlias      string
	ConfigDir      string
	ConfigEnv      string
	SkipEntrypoint string
}

// DockerdImage returns the name of the dockerd image derived from the tool image.
func DockerdImage(image string) string {
	return image + "-" + DockerdImageSuffix
}

// GenerateDockerdDockerfile returns the Dockerfile that adds dockerd to parent, a local tool image whose user is user.
func GenerateDockerdDockerfile(parent, user string) string {
	return df.File{Stages: []df.Stage{dockerdStage(parent, user)}}.Render()
}

// dockerdStage installs the Docker daemon on top of parent, for microsandbox VMs where it runs as root next to the tool.
// The parent has the docker layer, so its apt repository, CLI and plugins are already there.
func dockerdStage(parent, user string) df.Stage {
	return df.NewStage(df.From{Image: parent, As: DockerdImageSuffix}).
		Add(df.User{Name: "root"}).
		// Pin the daemon to the installed CLI release
		Add(buildsteps.AptInstallRun([]string{
			`"docker-ce=$(dpkg-query --show --showformat='${Version}' docker-ce-cli)"`,
			`containerd.io`,
			`iptables`,
			// poweroff for the init, which the image lacks without systemd
			`busybox`,
		})).
		Add(df.Run{Blocks: []df.Block{
			{Comment: "Give the tool user's primary group the socket, so dockerd needs no flags", Lines: []string{
				fmt.Sprintf(`printf '{"group": "%%s"}\n' "$(id -g %s)" > /etc/docker/daemon.json`, user),
			}},
		}}).
		Add(dockerdInitScript()).
		Add(dockerdEntrypointScript()).
		Add(buildsteps.VersionCheckScript("dockerd", "dockerd --version")).
		Add(df.User{Name: user}).
		Add(df.Entrypoint{Cmd: []string{DockerdEntrypoint}}).
		Build()
}

// dockerdEntrypointScript writes the docker client config, then runs the tool's entrypoint.
func dockerdEntrypointScript() df.Heredoc {
	lines := buildsteps.RenderScript("dockerd-entrypoint.sh", dockerdEntrypointScriptText, defaultDockerdEntrypointVars())
	return df.Heredoc{Dest: DockerdEntrypoint, Lines: lines}
}

// dockerdInitScript is the VM's PID 1: msb asks it to power off with a signal dockerd may ignore (e.g. SIGRTMIN+4) and
// then waits for the guest to power off, so it passes any shutdown signal on as SIGTERM and powers off once dockerd exits.
func dockerdInitScript() df.Heredoc {
	lines := buildsteps.RenderScript("dockerd-init.sh", dockerdInitScriptText, nil)
	return df.Heredoc{Dest: DockerdInit, Lines: lines}
}

// defaultDockerdEntrypointVars returns the dockerdEntrypointVars the dockerd image bakes in.
func defaultDockerdEntrypointVars() dockerdEntrypointVars {
	return dockerdEntrypointVars{
		Entrypoint:     entrypointPath,
		HostAlias:      MicrosandboxHostAlias,
		ConfigDir:      dockerdConfigDir,
		ConfigEnv:      sandbox.DockerConfigDataEnv,
		SkipEntrypoint: sandbox.SkipEntrypointEnv,
	}
}
