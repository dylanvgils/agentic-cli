package toolimage

import (
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/image/layers"
	"github.com/stretchr/testify/assert"
)

func Test_bases(t *testing.T) {
	set := layers.Builtin()
	rc := &agenticrc.Config{Build: agenticrc.Build{Bases: []string{"java"}}}

	for _, tc := range []struct {
		name string
		in   BuildFlags
		rc   *agenticrc.Config
		want []string
	}{
		{name: "rc bases are included", rc: rc, want: []string{"java"}},
		{
			name: "flag appends to rc bases in canonical order",
			in:   BuildFlags{Bases: []string{"dotnet"}},
			rc:   rc,
			want: []string{"dotnet", "java"},
		},
		{
			name: "exact flag replaces rc bases in canonical order",
			in:   BuildFlags{BasesExact: &[]string{"node", "dotnet"}},
			rc:   rc,
			want: []string{"dotnet", "node"},
		},
		{name: "empty when no sources set", rc: &agenticrc.Config{}, want: []string{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			result := bases(tc.in, tc.rc, set)

			// Assert
			assert.Equal(t, tc.want, result)
		})
	}
}

func Test_layerVersions(t *testing.T) {
	configured := map[string]string{"java": "17"}

	for _, tc := range []struct {
		name       string
		flags      map[string]string
		configured map[string]string
		want       map[string]string
	}{
		{name: "rc versions used as defaults", configured: configured, want: map[string]string{"java": "17"}},
		{
			name:       "flag overrides rc version",
			flags:      map[string]string{"java": "21"},
			configured: configured,
			want:       map[string]string{"java": "21"},
		},
		{
			name:       "empty flag value keeps rc version",
			flags:      map[string]string{"java": ""},
			configured: configured,
			want:       map[string]string{"java": "17"},
		},
		{name: "empty when no sources set", want: map[string]string{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			result := layerVersions(tc.flags, tc.configured)

			// Assert
			assert.Equal(t, tc.want, result)
		})
	}
}

func Test_aptPackages(t *testing.T) {
	rc := &agenticrc.Config{Build: agenticrc.Build{AptPackages: []string{"make"}}}

	for _, tc := range []struct {
		name string
		in   BuildFlags
		rc   *agenticrc.Config
		want []string
	}{
		{name: "rc packages are included", rc: rc, want: []string{"make"}},
		{
			name: "flag appends to config packages",
			in:   BuildFlags{AptPackages: []string{"gcc"}},
			rc:   rc,
			want: []string{"make", "gcc"},
		},
		{
			name: "exact flag replaces config packages without duplicates",
			in:   BuildFlags{AptPackagesExact: &[]string{"jq", "gcc", "jq"}},
			rc:   rc,
			want: []string{"jq", "gcc"},
		},
		{name: "empty when no sources set", rc: &agenticrc.Config{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			result := aptPackages(tc.in, tc.rc)

			// Assert
			assert.Equal(t, tc.want, result)
		})
	}
}

func TestBuildOptionsFor(t *testing.T) {
	set := layers.Builtin()

	t.Run("merges the flags with rc", func(t *testing.T) {
		// Arrange
		rc := &agenticrc.Config{Build: agenticrc.Build{
			Bases:          []string{"java"},
			AptPackages:    []string{"jq"},
			AquaPackages:   []string{"example/tool@v1.0.0", "example/tool@v1.0.0"},
			Versions:       map[string]string{"java": "17"},
			CustomInstalls: []agenticrc.CustomInstall{{Name: "foo"}},
		}}
		in := BuildFlags{
			Bases:               []string{"dotnet"},
			VersionOverrides:    map[string]string{"node": "24"},
			AptPackages:         []string{"make"},
			NoCache:             true,
			Pull:                true,
			CacheFrom:           []string{"type=local,src=/cache"},
			CacheTo:             []string{"type=local,dest=/cache"},
			Registry:            "registry.example.test",
			SkipInstallChecksum: true,
		}

		// Act
		opts := BuildOptionsFor(in, rc, set)

		// Assert
		assert.Equal(t, BuildOptions{
			BaseOverride:        []string{"dotnet", "java"},
			Versions:            map[string]string{"java": "17", "node": "24"},
			AptPackages:         []string{"jq", "make"},
			VerifyApt:           true,
			AquaPackages:        []string{"example/tool@v1.0.0"},
			NoCache:             true,
			Pull:                true,
			CacheFrom:           []string{"type=local,src=/cache"},
			CacheTo:             []string{"type=local,dest=/cache"},
			Registry:            "registry.example.test",
			CustomInstalls:      rc.Build.CustomInstalls,
			SkipInstallChecksum: true,
		}, opts)
	})

	rc := &agenticrc.Config{Build: agenticrc.Build{Bases: []string{"java"}, AptPackages: []string{"make"}}}

	for _, tc := range []struct {
		name       string
		basesExact []string
		aptExact   []string
		wantBases  []string
		wantApt    []string
	}{
		{
			name:       "base-exact overrides rc bases entirely",
			basesExact: []string{"node"},
			wantBases:  []string{"node"},
			wantApt:    []string{"make"},
		},
		{name: "empty base-exact clears rc bases", basesExact: []string{}, wantApt: []string{"make"}},
		{
			name:      "apt-exact overrides rc apt entirely",
			aptExact:  []string{"gcc"},
			wantBases: []string{"java"},
			wantApt:   []string{"gcc"},
		},
		{name: "empty apt-exact clears rc apt and disables verify", aptExact: []string{}, wantBases: []string{"java"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			var in BuildFlags
			if tc.basesExact != nil {
				in.BasesExact = &tc.basesExact
			}
			if tc.aptExact != nil {
				in.AptPackagesExact = &tc.aptExact
			}

			// Act
			opts := BuildOptionsFor(in, rc, set)

			// Assert
			assert.ElementsMatch(t, tc.wantBases, opts.BaseOverride)
			assert.ElementsMatch(t, tc.wantApt, opts.AptPackages)
			assert.Equal(t, tc.basesExact != nil, opts.BaseExact)
			assert.Equal(t, tc.aptExact != nil, opts.AptExact)
			assert.Equal(t, len(tc.wantApt) > 0, opts.VerifyApt)
		})
	}
}

func TestUpdateOptionsFor(t *testing.T) {
	set := layers.Builtin()

	rc := &agenticrc.Config{Build: agenticrc.Build{
		Bases:        []string{"java"},
		AptPackages:  []string{"jq"},
		AquaPackages: []string{"example/tool@v1.0.0"},
	}}

	t.Run("config bases and apt are dropped without a flag", func(t *testing.T) {
		// Act
		opts := UpdateOptionsFor(BuildFlags{}, false, false, rc, set)

		// Assert - the image keeps what it was built with
		assert.Nil(t, opts.BaseOverride)
		assert.Nil(t, opts.AptPackages)
	})

	t.Run("config aqua packages are always dropped", func(t *testing.T) {
		// Act
		opts := UpdateOptionsFor(BuildFlags{}, true, true, rc, set)

		// Assert - the update usecase recovers them from the image label
		assert.Nil(t, opts.AquaPackages)
	})

	t.Run("config versions are dropped, flag versions kept", func(t *testing.T) {
		// Arrange
		rc := &agenticrc.Config{Build: agenticrc.Build{Versions: map[string]string{"java": "17", "node": "22"}}}

		// Act
		opts := UpdateOptionsFor(BuildFlags{VersionOverrides: map[string]string{"node": "24"}}, false, false, rc, set)

		// Assert
		assert.Equal(t, map[string]string{"node": "24"}, opts.Versions)
	})

	t.Run("the other flags and the config's custom installs are kept", func(t *testing.T) {
		// Arrange
		rc := &agenticrc.Config{Build: agenticrc.Build{CustomInstalls: []agenticrc.CustomInstall{{Name: "foo"}}}}
		in := BuildFlags{
			BasesExact:          &[]string{},
			AptPackagesExact:    &[]string{},
			NoCache:             true,
			Pull:                true,
			CacheFrom:           []string{"type=local,src=/cache"},
			CacheTo:             []string{"type=local,dest=/cache"},
			Registry:            "registry.example.test",
			SkipInstallChecksum: true,
		}

		// Act
		opts := UpdateOptionsFor(in, false, false, rc, set)

		// Assert
		assert.Equal(t, BuildOptions{
			BaseExact:           true,
			AptExact:            true,
			Versions:            map[string]string{},
			NoCache:             true,
			Pull:                true,
			CacheFrom:           []string{"type=local,src=/cache"},
			CacheTo:             []string{"type=local,dest=/cache"},
			Registry:            "registry.example.test",
			CustomInstalls:      rc.Build.CustomInstalls,
			SkipInstallChecksum: true,
		}, opts)
	})

	t.Run("a set but empty flag keeps the config values", func(t *testing.T) {
		// Act
		opts := UpdateOptionsFor(BuildFlags{}, true, true, rc, set)

		// Assert
		assert.Equal(t, []string{"java"}, opts.BaseOverride)
		assert.Equal(t, []string{"jq"}, opts.AptPackages)
	})
}
