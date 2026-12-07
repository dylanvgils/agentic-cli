package github

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams/iostreamstest"
	"github.com/dylanvgils/agentic-cli/internal/infra/redact"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestToken_Value(t *testing.T) {
	for _, tc := range []struct {
		name       string
		env        string
		store      Store
		want       redact.String
		wantStderr string
	}{
		{
			name:  "host GITHUB_TOKEN wins over the stored secret",
			env:   "env-secret",
			store: fakeStore{"github-public": "stored-secret"},
			want:  "env-secret",
		},
		{
			name:  "uses the stored github-public secret without GITHUB_TOKEN",
			store: fakeStore{"github-public": "stored-secret"},
			want:  "stored-secret",
		},
		{
			name: "warns when the stored secret has expired",
			store: fakeStore{
				"github-public": "stored-secret",
				expiredKey:      "github-public",
			},
			want:       "stored-secret",
			wantStderr: "agentic: warning: secret github-public expired on 2020-01-01; replace it with: agentic secret set github-public\n",
		},
		{
			name:  "no token without either",
			store: fakeStore{},
		},
		{
			name:       "a store failure warns and gives no token",
			store:      failingStore{err: errors.New("keychain locked")},
			wantStderr: "agentic: warning: reading the GitHub token, continuing without it: keychain locked\n",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			t.Setenv("GITHUB_TOKEN", tc.env)
			stderr := iostreamstest.StubErr(t)

			// Act
			token := NewToken(tc.store).Value()

			// Assert
			assert.Equal(t, tc.want, token)
			assert.Equal(t, tc.wantStderr, stderr.String())
		})
	}

	t.Run("reads the store once", func(t *testing.T) {
		// Arrange
		t.Setenv("GITHUB_TOKEN", "")
		store := &countingStore{Store: fakeStore{"github-public": "stored-secret"}}
		token := NewToken(store)

		// Act
		first := token.Value()
		second := token.Value()

		// Assert
		assert.Equal(t, redact.String("stored-secret"), first)
		assert.Equal(t, first, second)
		assert.Equal(t, 1, store.gets)
	})
}

func Test_transport_RoundTrip(t *testing.T) {
	for _, tc := range []struct {
		name     string
		url      string
		auth     string
		token    redact.String
		wantAuth string
	}{
		{
			name:     "sends the token to the GitHub API",
			url:      "https://api.github.com/repos/example/tool/releases/latest",
			token:    "test-secret",
			wantAuth: "Bearer test-secret",
		},
		{
			name:     "sends the token to github.com",
			url:      "https://github.com/example/tool/releases/download/v1.0.0/checksums.txt",
			token:    "test-secret",
			wantAuth: "Bearer test-secret",
		},
		{
			name:  "sends no token to another host",
			url:   "https://example.test/latest",
			token: "test-secret",
		},
		{
			name:  "sends no token over plain http",
			url:   "http://api.github.com/repos/example/tool/releases/latest",
			token: "test-secret",
		},
		{
			name:     "keeps a request's own Authorization",
			url:      "https://api.github.com/user",
			auth:     "Bearer own-secret",
			token:    "test-secret",
			wantAuth: "Bearer own-secret",
		},
		{
			name: "sends no Authorization without a token",
			url:  "https://api.github.com/repos/example/tool/releases/latest",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			t.Setenv("GITHUB_TOKEN", string(tc.token))
			base := &recordingTransport{}
			rt := transport{
				token: NewToken(fakeStore{}),
				base:  base,
			}
			req, err := http.NewRequest(http.MethodGet, tc.url, nil)
			require.NoError(t, err)
			if tc.auth != "" {
				req.Header.Set("Authorization", tc.auth)
			}

			// Act
			resp, err := rt.RoundTrip(req)

			// Assert
			require.NoError(t, err)
			defer resp.Body.Close() //nolint:errcheck
			assert.Equal(t, tc.wantAuth, base.req.Header.Get("Authorization"))
			assert.Equal(t, tc.auth, req.Header.Get("Authorization"))
		})
	}
}

func Test_transport_RoundTrip_rejectedToken(t *testing.T) {
	const url = "https://api.github.com/repos/example/tool/releases/latest"
	const warning = "agentic: warning: " + rejectedWarning + "\n"

	t.Run("retries a GET without the token and warns once", func(t *testing.T) {
		// Arrange
		t.Setenv("GITHUB_TOKEN", "test-secret")
		stderr := iostreamstest.StubErr(t)
		base := &rejectingTransport{}
		rt := transport{
			token: NewToken(fakeStore{}),
			base:  base,
		}
		first, err := http.NewRequest(http.MethodGet, url, nil)
		require.NoError(t, err)
		second, err := http.NewRequest(http.MethodGet, url, nil)
		require.NoError(t, err)

		// Act
		firstResp, firstErr := rt.RoundTrip(first)
		secondResp, secondErr := rt.RoundTrip(second)

		// Assert
		require.NoError(t, firstErr)
		require.NoError(t, secondErr)
		defer firstResp.Body.Close()  //nolint:errcheck
		defer secondResp.Body.Close() //nolint:errcheck
		assert.Equal(t, http.StatusOK, firstResp.StatusCode)
		assert.Equal(t, http.StatusOK, secondResp.StatusCode)
		require.Len(t, base.reqs, 4)
		assert.Equal(t, "Bearer test-secret", base.reqs[0].Header.Get("Authorization"))
		assert.Empty(t, base.reqs[1].Header.Get("Authorization"))
		assert.Equal(t, warning, stderr.String())
	})

	t.Run("returns the 401 of a request with a body", func(t *testing.T) {
		// Arrange
		t.Setenv("GITHUB_TOKEN", "test-secret")
		stderr := iostreamstest.StubErr(t)
		base := &rejectingTransport{}
		rt := transport{
			token: NewToken(fakeStore{}),
			base:  base,
		}
		body := strings.NewReader("{}")
		req, err := http.NewRequest(http.MethodPost, url, body)
		require.NoError(t, err)

		// Act
		resp, err := rt.RoundTrip(req)

		// Assert
		require.NoError(t, err)
		defer resp.Body.Close() //nolint:errcheck
		assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
		assert.Len(t, base.reqs, 1)
		assert.Empty(t, stderr.String())
	})
}
