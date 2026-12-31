package precedence

import (
	"os"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/config/agentichome"
	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNamespace(t *testing.T) {
	rc := &agenticrc.Config{Namespace: "fromrc"}

	for _, tc := range []struct {
		name string
		flag string
		rc   *agenticrc.Config
		want string
	}{
		{name: "flag takes priority over rc", flag: "fromflag", rc: rc, want: "fromflag"},
		{name: "rc value used when flag absent", rc: rc, want: "fromrc"},
		{name: "falls back to default when nothing set", want: agenticrc.DefaultNamespace},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			result := Namespace(tc.flag, tc.rc)

			// Assert
			assert.Equal(t, tc.want, result)
		})
	}
}

func TestRegistry(t *testing.T) {
	for _, tc := range []struct {
		name    string
		flag    string
		config  string
		want    string
		wantErr bool
	}{
		{
			name:   "flag takes priority over config",
			flag:   "flag.example.com",
			config: `{"registry":"config.example.com"}`,
			want:   "flag.example.com",
		},
		{
			name:   "falls back to agentic.json when flag not set",
			config: `{"registry":"config.example.com"}`,
			want:   "config.example.com",
		},
		{name: "empty when neither set"},
		{
			name:    "error when agentic.json is invalid",
			config:  "invalid json",
			wantErr: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			homeDir := t.TempDir()
			if tc.config != "" {
				require.NoError(t, os.WriteFile(agentichome.ConfigFile(homeDir), []byte(tc.config), 0o640))
			}

			// Act
			result, err := Registry(tc.flag, homeDir)

			// Assert
			assert.Equal(t, tc.wantErr, err != nil)
			assert.Equal(t, tc.want, result)
		})
	}
}

func TestDockerContext(t *testing.T) {
	rc := &agenticrc.Config{DockerContext: "fromrc"}
	fromConfig := `{"docker_context":"fromconfig"}`

	for _, tc := range []struct {
		name    string
		rc      *agenticrc.Config
		config  string
		want    string
		wantErr bool
	}{
		{name: "rc value wins over agentic.json", rc: rc, config: fromConfig, want: "fromrc"},
		{name: "agentic.json wins when rc unset", config: fromConfig, want: "fromconfig"},
		{name: "empty when nothing set"},
		{
			name:    "error when agentic.json is invalid",
			config:  "invalid json",
			wantErr: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			homeDir := t.TempDir()
			if tc.config != "" {
				require.NoError(t, os.WriteFile(agentichome.ConfigFile(homeDir), []byte(tc.config), 0o640))
			}

			// Act
			result, err := DockerContext(tc.rc, homeDir)

			// Assert
			assert.Equal(t, tc.wantErr, err != nil)
			assert.Equal(t, tc.want, result)
		})
	}
}

func Test_setTrue_setFalse(t *testing.T) {
	on := true
	off := false

	for _, tc := range []struct {
		name      string
		value     *bool
		wantTrue  bool
		wantFalse bool
	}{
		{name: "unset is neither"},
		{name: "true", value: &on, wantTrue: true},
		{name: "false", value: &off, wantFalse: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			isTrue := setTrue(tc.value)
			isFalse := setFalse(tc.value)

			// Assert
			assert.Equal(t, tc.wantTrue, isTrue)
			assert.Equal(t, tc.wantFalse, isFalse)
		})
	}
}
