package run

import (
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/config/precedence"
	"github.com/stretchr/testify/assert"
)

func Test_proxySource(t *testing.T) {
	enabled := true
	monitorLayer := agenticrc.Layer{Path: "/example.test/outer/.agenticrc.toml", Config: &agenticrc.Config{}}
	monitorLayer.Config.Run.Proxy.Mode = agenticrc.ModeMonitor
	enabledLayer := agenticrc.Layer{Path: "/example.test/inner/.agenticrc.toml", Config: &agenticrc.Config{}}
	enabledLayer.Config.Run.Proxy.Enabled = &enabled

	for _, tc := range []struct {
		name   string
		flags  precedence.ProxyInput
		rc     agenticrc.Config
		layers []agenticrc.Layer
		want   string
	}{
		{
			name:  "names the monitor flag over the proxy flag",
			flags: precedence.ProxyInput{ProxyFlag: true, MonitorFlag: true},
			want:  "--proxy-monitor",
		},
		{
			name:   "names the monitor mode and its layer",
			rc:     agenticrc.Config{Run: agenticrc.Run{Proxy: agenticrc.Proxy{Mode: agenticrc.ModeMonitor, Enabled: &enabled}}},
			layers: []agenticrc.Layer{monitorLayer, enabledLayer},
			want:   "[run.proxy] mode in /example.test/outer/.agenticrc.toml",
		},
		{
			name:   "names enabled and its layer",
			rc:     agenticrc.Config{Run: agenticrc.Run{Proxy: agenticrc.Proxy{Enabled: &enabled}}},
			layers: []agenticrc.Layer{enabledLayer},
			want:   "[run.proxy] enabled in /example.test/inner/.agenticrc.toml",
		},
		{
			name: "says it's the default when nothing asks for it",
			want: "on by default",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			req := Request{Project: agenticrc.Project{Config: &tc.rc, Layers: tc.layers}, Flags: Flags{Proxy: tc.flags}}

			// Act
			source := proxySource(req)

			// Assert
			assert.Equal(t, tc.want, source)
		})
	}
}

func Test_noProxySource(t *testing.T) {
	disabled := false
	layer := agenticrc.Layer{Path: "/example.test/.agenticrc.toml", Config: &agenticrc.Config{}}
	layer.Config.Run.Proxy.Enabled = &disabled

	for _, tc := range []struct {
		name  string
		flags precedence.ProxyInput
		want  string
	}{
		{
			name:  "names the flag over the config",
			flags: precedence.ProxyInput{NoProxy: true},
			want:  "--no-proxy",
		},
		{
			name: "names the key and its layer",
			want: "[run.proxy] enabled = false in /example.test/.agenticrc.toml",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			req := Request{Flags: Flags{Proxy: tc.flags}}
			req.Project.Layers = []agenticrc.Layer{layer}

			// Act
			source := noProxySource(req)

			// Assert
			assert.Equal(t, tc.want, source)
		})
	}
}

func Test_dindSource(t *testing.T) {
	// Arrange
	enabled := true
	layer := agenticrc.Layer{Path: "/example.test/.agenticrc.toml", Config: &agenticrc.Config{}}
	layer.Config.Run.Dind.Enabled = &enabled
	req := Request{Project: agenticrc.Project{Layers: []agenticrc.Layer{layer}}}

	// Act
	source := dindSource(req)

	// Assert
	assert.Equal(t, "[run.dind] enabled in /example.test/.agenticrc.toml", source)
}

func Test_runtimeSource(t *testing.T) {
	// Arrange
	rc := &agenticrc.Config{Run: agenticrc.Run{Runtime: "microsandbox"}}
	req := Request{
		Project: agenticrc.Project{
			Config: rc,
			Layers: []agenticrc.Layer{{Path: "/example.test/.agenticrc.toml", Config: rc}},
		},
	}

	// Act
	source := runtimeSource(req)

	// Assert
	assert.Equal(t, `[run] runtime = "microsandbox" in /example.test/.agenticrc.toml`, source)
}

func Test_layerSource(t *testing.T) {
	hasCustom := func(rc *agenticrc.Config) bool { return rc.Run.Instructions.Custom != "" }
	outer := agenticrc.Layer{Path: "/example.test/.agenticrc.toml", Config: &agenticrc.Config{}}
	outer.Config.Run.Instructions.Custom = "outer"
	inner := agenticrc.Layer{Path: "/example.test/project/.agenticrc.toml", Config: &agenticrc.Config{}}
	inner.Config.Run.Instructions.Custom = "inner"

	t.Run("the innermost layer setting the key wins", func(t *testing.T) {
		// Act
		source := layerSource([]agenticrc.Layer{outer, inner}, "custom", hasCustom)

		// Assert
		assert.Equal(t, "custom in /example.test/project/.agenticrc.toml", source)
	})

	t.Run("skips layers that don't set the key", func(t *testing.T) {
		// Arrange
		unset := agenticrc.Layer{Path: "/example.test/project/sub/.agenticrc.toml", Config: &agenticrc.Config{}}

		// Act
		source := layerSource([]agenticrc.Layer{outer, unset}, "custom", hasCustom)

		// Assert
		assert.Equal(t, "custom in /example.test/.agenticrc.toml", source)
	})

	t.Run("falls back to the key alone", func(t *testing.T) {
		// Act
		source := layerSource(nil, "custom", hasCustom)

		// Assert
		assert.Equal(t, "custom", source)
	})
}
