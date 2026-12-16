package agenticrc

import (
	"strings"
	"testing"

	"github.com/BurntSushi/toml"
	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc/agenticrctest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestConfig_Encode(t *testing.T) {
	t.Run("round-trips every key but tools", func(t *testing.T) {
		// Arrange
		rc := agenticrctest.Filled[Config]("test-value")
		rc.Root = false
		rc.Run.Instructions.Custom = "Use make.\nRun lint.\n"
		rc.Run.Proxy.AllowedHosts = strings.Split(strings.Repeat("host.example.test,", 10), ",")

		// Act
		out, err := rc.Encode()

		// Assert
		require.NoError(t, err)
		var decoded Config
		md, err := toml.Decode(out, &decoded)
		require.NoError(t, err)
		assert.Empty(t, md.Undecoded())
		rc.Root = true
		rc.Tools = nil
		assert.Equal(t, rc, decoded)
	})

	t.Run("empty config is only root", func(t *testing.T) {
		// Arrange
		rc := &Config{}

		// Act
		out, err := rc.Encode()

		// Assert
		require.NoError(t, err)
		assert.Equal(t, "root = true\n", out)
	})

	t.Run("leaves out empty tables and lists", func(t *testing.T) {
		// Arrange
		rc := mergeConfigs([]*Config{{Namespace: "test-ns"}})

		// Act
		out, err := rc.Encode()

		// Assert
		require.NoError(t, err)
		assert.Equal(t, "root = true\nnamespace = \"test-ns\"\n", out)
	})
}

func Test_tidy(t *testing.T) {
	for _, tc := range []struct {
		name string
		doc  string
		want string
	}{
		{
			name: "one blank line before each table",
			doc:  "root = true\n[run]\ncpus = \"4\"\n\n\n[run.dind]\nenabled = true\n",
			want: "root = true\n\n[run]\ncpus = \"4\"\n\n[run.dind]\nenabled = true\n",
		},
		{
			name: "no blank line before a leading table",
			doc:  "\n[run]\ncpus = \"4\"\n",
			want: "[run]\ncpus = \"4\"\n",
		},
		{
			name: "short array stays on one line",
			doc:  "apt_packages = [\"make\", \"gcc\"]\n",
			want: "apt_packages = [\"make\", \"gcc\"]\n",
		},
		{
			name: "long array gets one item per line",
			doc:  "allowed_hosts = [\"first.example.test\", \"second.example.test\", \"third.example.test\", \"x\"]\n",
			want: "allowed_hosts = [\n  \"first.example.test\",\n  \"second.example.test\",\n  \"third.example.test\",\n  \"x\",\n]\n",
		},
		{
			name: "string with newlines becomes multi-line",
			doc:  "custom = \"Use make.\\nRun lint.\\n\"\n",
			want: "custom = '''\nUse make.\nRun lint.\n'''\n",
		},
		{
			name: "string with triple quotes stays escaped",
			doc:  "custom = \"a\\n'''\"\n",
			want: "custom = \"a\\n'''\"\n",
		},
		{
			name: "string with control chars stays escaped",
			doc:  "custom = \"a\\n\\u0001\"\n",
			want: "custom = \"a\\n\\u0001\"\n",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			out, err := tidy(tc.doc)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tc.want, out)
		})
	}
}
