package layers

import (
	"github.com/dylanvgils/agentic-cli/internal/image/buildsteps"
	df "github.com/dylanvgils/agentic-cli/internal/image/dockerfile"
)

// nodeLayer returns the Node.js layer at version, installed with nvm at nvmVersion, pinned by nvmChecksum.
func nodeLayer(version, nvmVersion, nvmChecksum string) Layer {
	return Layer{
		Name:        NodeName,
		Title:       "Node.js",
		Version:     version,
		AptPackages: []string{"libatomic1"},
		Stage: func(prevStage, ver string) df.Stage {
			return nodeStage(prevStage, ver, nvmVersion, nvmChecksum)
		},
	}
}

// nodeStage installs Node.js ver with nvm FROM prevStage.
func nodeStage(prevStage, ver, nvmVersion, nvmChecksum string) df.Stage {
	versionArg := df.Arg{Key: "NODE_VERSION", Default: ver}

	nvmArg := df.Arg{Key: "NVM_VERSION", Default: nvmVersion}
	nvmChecksumArg := df.Arg{Key: "NVM_CHECKSUM", Default: nvmChecksum}

	return df.NewStage(df.From{Image: prevStage, As: NodeName}).
		Add(versionArg).
		Add(nvmArg).
		Add(nvmChecksumArg).
		Add(df.Env{Key: "NVM_DIR", Value: "/usr/local/nvm"}).
		Add(buildsteps.PipefailShell()).
		Add(df.Run{Blocks: []df.Block{
			{Lines: []string{`mkdir -p "$NVM_DIR"`}},
			{Comment: "Download, verify and install NVM", Chain: true, Lines: []string{
				`curl -fsSL "https://raw.githubusercontent.com/nvm-sh/nvm/v${NVM_VERSION}/install.sh" -o /tmp/nvm_install.sh`,
				`echo "${NVM_CHECKSUM}  /tmp/nvm_install.sh" | sha256sum -c --quiet -`,
				`echo "nvm install script checksum verified OK"`,
				`NVM_DIR="$NVM_DIR" bash /tmp/nvm_install.sh`,
				`rm /tmp/nvm_install.sh`,
			}},
			{Comment: "Install Node.js and symlink to /usr/local/bin", Chain: true, Lines: []string{
				`. "$NVM_DIR/nvm.sh"`,
				`nvm install "${NODE_VERSION}"`,
				`nvm alias default "${NODE_VERSION}"`,
				`NODE_BIN="$(nvm which default | xargs dirname)"`,
				`ln -sf "$NODE_BIN/node" /usr/local/bin/node`,
				`ln -sf "$NODE_BIN/npm"  /usr/local/bin/npm`,
				`ln -sf "$NODE_BIN/npx"  /usr/local/bin/npx`,
				`nvm cache clear`,
			}},
		}}).
		Add(buildsteps.VersionCheckScript(NodeName, "node --version")).
		Build()
}
