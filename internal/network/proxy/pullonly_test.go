package proxy

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testRegistryHost = "registry.example.test"

func TestServerPullOnly(t *testing.T) {
	echoMethod := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, r.Method)
	})
	upstream := httptest.NewTLSServer(echoMethod)
	t.Cleanup(upstream.Close)
	plain := httptest.NewServer(echoMethod)
	t.Cleanup(plain.Close)

	host, port := splitHostPort(upstream.Listener.Addr().String())
	_, plainPort := splitHostPort(plain.Listener.Addr().String())
	stubDefaultPorts(t, port, plainPort)

	// start returns a proxy with cred, an HTTPS client and the log.
	start := func(t *testing.T, cred Credential) (*httptest.Server, *http.Client, *syncBuffer) {
		t.Helper()
		inject, roots := newTestInjector(t, upstream, []Credential{cred})
		log := &syncBuffer{}
		server := NewServer(NewAllowlist(hostRules(host)), NewLogger(log), false, inject)
		proxy := startProxy(t, allowLocal(server))
		return proxy, httpsClientVia(t, proxy.URL, roots), log
	}

	t.Run("pull forwards and push gets 405 on the same tunnel", func(t *testing.T) {
		// Arrange
		_, client, log := start(t, pullOnlyCredential(host))

		// Act
		pull, pullErr := client.Get(upstream.URL + "/v2/project/app/manifests/latest")
		push, pushErr := client.Post(upstream.URL+"/v2/project/app/blobs/uploads/?token=test-secret", "", nil)

		// Assert
		require.NoError(t, pullErr)
		defer pull.Body.Close() //nolint:errcheck
		assert.Equal(t, http.StatusOK, pull.StatusCode)

		require.NoError(t, pushErr)
		defer push.Body.Close() //nolint:errcheck
		assert.Equal(t, http.StatusMethodNotAllowed, push.StatusCode)
		assert.Equal(t, "GET, HEAD", push.Header.Get("Allow"))
		want := `"method":"POST","path":"/v2/project/app/blobs/uploads/","reason":"pull-only"`
		assert.Contains(t, log.String(), want)
		assert.NotContains(t, log.String(), "test-secret")
	})

	t.Run("plain http push gets 405", func(t *testing.T) {
		// Arrange
		proxy, _, log := start(t, pullOnlyCredential(host))
		req, err := http.NewRequest(http.MethodPut, plain.URL+"/v2/project/app/manifests/latest", nil)
		require.NoError(t, err)

		// Act
		resp := proxyDo(t, proxy.URL, req)
		defer resp.Body.Close() //nolint:errcheck

		// Assert
		assert.Equal(t, http.StatusMethodNotAllowed, resp.StatusCode)
		assert.Contains(t, log.String(), `"reason":"pull-only"`)
	})

	t.Run("a login with push may push", func(t *testing.T) {
		// Arrange
		cred := pullOnlyCredential(host)
		cred.PullOnly = false
		proxy, client, log := start(t, cred)
		req, err := http.NewRequest(http.MethodPut, plain.URL+"/v2/project/app/manifests/latest", nil)
		require.NoError(t, err)

		// Act
		push, pushErr := client.Post(upstream.URL+"/v2/project/app/blobs/uploads/", "", nil)
		plainPush := proxyDo(t, proxy.URL, req)
		defer plainPush.Body.Close() //nolint:errcheck

		// Assert
		require.NoError(t, pushErr)
		defer push.Body.Close() //nolint:errcheck
		assert.Equal(t, http.StatusOK, push.StatusCode)
		assert.Equal(t, http.StatusOK, plainPush.StatusCode)
		assert.NotContains(t, log.String(), "pull-only")
	})

	t.Run("tunnel the proxy doesn't decrypt gets 405", func(t *testing.T) {
		// Arrange
		proxy, _, log := start(t, pullOnlyCredential(host))

		// Act
		resp := connect(t, proxy.Listener.Addr().String(), plain.Listener.Addr().String())
		defer resp.Body.Close() //nolint:errcheck

		// Assert
		assert.Equal(t, http.StatusMethodNotAllowed, resp.StatusCode)
		assert.Contains(t, log.String(), `"reason":"pull-only"`)
	})
}

func TestServerPullOnly_monitor(t *testing.T) {
	var received []string
	recordMethod := http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		received = append(received, r.Method)
	})
	upstream := httptest.NewTLSServer(recordMethod)
	t.Cleanup(upstream.Close)
	plain := httptest.NewServer(recordMethod)
	t.Cleanup(plain.Close)

	host, port := splitHostPort(upstream.Listener.Addr().String())
	_, plainPort := splitHostPort(plain.Listener.Addr().String())
	stubDefaultPorts(t, port, plainPort)

	pushLogin := pullOnlyCredential(host)
	pushLogin.PullOnly = false

	for _, tc := range []struct {
		name     string
		cred     Credential
		method   string
		upstream string
		want     int
		wantSent []string // methods that reach the upstream
	}{
		{
			name:     "a pull passes",
			cred:     pullOnlyCredential(host),
			method:   http.MethodGet,
			upstream: upstream.URL,
			want:     http.StatusOK,
			wantSent: []string{http.MethodGet},
		},
		{
			name:     "PUT is refused",
			cred:     pullOnlyCredential(host),
			method:   http.MethodPut,
			upstream: upstream.URL,
			want:     http.StatusMethodNotAllowed,
		},
		{
			name:     "POST is refused",
			cred:     pullOnlyCredential(host),
			method:   http.MethodPost,
			upstream: upstream.URL,
			want:     http.StatusMethodNotAllowed,
		},
		{
			name:     "DELETE is refused",
			cred:     pullOnlyCredential(host),
			method:   http.MethodDelete,
			upstream: upstream.URL,
			want:     http.StatusMethodNotAllowed,
		},
		{
			name:     "a plain http push is refused",
			cred:     pullOnlyCredential(host),
			method:   http.MethodPut,
			upstream: plain.URL,
			want:     http.StatusMethodNotAllowed,
		},
		{
			name:     "a login with push may push",
			cred:     pushLogin,
			method:   http.MethodPut,
			upstream: upstream.URL,
			want:     http.StatusOK,
			wantSent: []string{http.MethodPut},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			received = nil
			inject, roots := newTestInjector(t, upstream, []Credential{tc.cred})
			server := NewServer(NewAllowlist(hostRules(host)), NewLogger(nil), true, inject)
			proxy := startProxy(t, allowLocal(server))
			client := httpsClientVia(t, proxy.URL, roots)
			req, err := http.NewRequest(tc.method, tc.upstream+"/v2/project/app/manifests/latest", nil)
			require.NoError(t, err)

			// Act
			resp, err := client.Do(req)

			// Assert
			require.NoError(t, err)
			defer resp.Body.Close() //nolint:errcheck
			assert.Equal(t, tc.want, resp.StatusCode)
			assert.Equal(t, tc.wantSent, received)
		})
	}

	t.Run("a tunnel the proxy doesn't decrypt is refused", func(t *testing.T) {
		// Arrange
		inject, _ := newTestInjector(t, upstream, []Credential{pullOnlyCredential(host)})
		server := NewServer(NewAllowlist(hostRules(host)), NewLogger(nil), true, inject)
		proxy := startProxy(t, allowLocal(server))

		// Act
		resp := connect(t, proxy.Listener.Addr().String(), plain.Listener.Addr().String())
		defer resp.Body.Close() //nolint:errcheck

		// Assert
		assert.Equal(t, http.StatusMethodNotAllowed, resp.StatusCode)
	})
}

func TestServerPullOnly_summary(t *testing.T) {
	// Arrange
	upstream := httptest.NewTLSServer(http.NotFoundHandler())
	t.Cleanup(upstream.Close)
	host, port := splitHostPort(upstream.Listener.Addr().String())
	stubDefaultPorts(t, port)

	logFile, path := createAccessLog(t)
	inject, roots := newTestInjector(t, upstream, []Credential{pullOnlyCredential(host)})
	server := NewServer(NewAllowlist(hostRules(host)), NewLogger(logFile), false, inject)
	proxy := startProxy(t, allowLocal(server))
	client := httpsClientVia(t, proxy.URL, roots)

	login, err := client.PostForm(upstream.URL+"/service/token", url.Values{"password": {testPlaceholder}})
	require.NoError(t, err)
	require.NoError(t, login.Body.Close())

	req, err := http.NewRequest(http.MethodPost, upstream.URL+"/api/v2.0/projects/app/robots", nil)
	require.NoError(t, err)
	req.Header.Set("Authorization", "Bearer "+testPlaceholder)
	create, err := client.Do(req)
	require.NoError(t, err)
	require.NoError(t, create.Body.Close())

	// Act
	summary := ReadSummary(path)

	// Assert
	assert.Equal(t, 1, summary.Pushes.Count, "docker's login attempt isn't a push")
	assert.Equal(t, []string{host}, summary.Pushes.Hosts)

	log, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, 1, strings.Count(string(log), `"has_authorization":true`))
	assert.NotContains(t, string(log), testPlaceholder)
	assert.NotContains(t, string(log), "test-secret")
}

func Test_Server_checkPull(t *testing.T) {
	for _, tc := range []struct {
		name    string
		method  string
		path    string
		monitor bool
		want    int
		wantLog string
	}{
		{
			name:   "GET passes",
			method: http.MethodGet,
			path:   "/v2/",
			want:   http.StatusOK,
		},
		{
			name:   "HEAD passes",
			method: http.MethodHead,
			path:   "/v2/app/manifests/latest",
			want:   http.StatusOK,
		},
		{
			name:    "DELETE is refused",
			method:  http.MethodDelete,
			path:    "/v2/app/manifests/latest",
			want:    http.StatusMethodNotAllowed,
			wantLog: `"decision":"deny","enforced":true,"method":"DELETE"`,
		},
		{
			name:    "a lowercase method is refused",
			method:  "delete",
			path:    "/v2/app/manifests/latest",
			want:    http.StatusMethodNotAllowed,
			wantLog: `"method":"delete"`,
		},
		{
			name:    "an unknown method is refused",
			method:  "MOVE",
			path:    "/v2/app",
			want:    http.StatusMethodNotAllowed,
			wantLog: `"method":"MOVE"`,
		},
		{
			name:    "docker's login POST is refused, so it falls back to GET",
			method:  http.MethodPost,
			path:    "/service/token",
			want:    http.StatusMethodNotAllowed,
			wantLog: `"path":"/service/token"`,
		},
		{
			name:    "the registry's management API is covered",
			method:  http.MethodPut,
			path:    "/api/v2.0/projects/1",
			want:    http.StatusMethodNotAllowed,
			wantLog: `"path":"/api/v2.0/projects/1"`,
		},
		{
			name:    "monitor mode refuses a push too",
			method:  http.MethodPut,
			path:    "/v2/app/manifests/latest",
			monitor: true,
			want:    http.StatusMethodNotAllowed,
			wantLog: `"decision":"deny","enforced":true,"method":"PUT"`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			var log syncBuffer
			s := NewServer(NewAllowlist(nil), NewLogger(&log), tc.monitor, nil)
			next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusOK)
			})
			handler := s.checkPull(next, Entry{Host: testRegistryHost})
			req := httptest.NewRequest(tc.method, "https://"+testRegistryHost+tc.path, nil)
			recorder := httptest.NewRecorder()

			// Act
			handler.ServeHTTP(recorder, req)

			// Assert
			assert.Equal(t, tc.want, recorder.Code)
			assert.Contains(t, log.String(), tc.wantLog)
			assert.Equal(t, tc.wantLog != "", strings.Contains(log.String(), "pull-only"))
		})
	}

	t.Run("drops an upgrade that would skip the check", func(t *testing.T) {
		// Arrange
		s := NewServer(NewAllowlist(nil), NewLogger(nil), false, nil)
		upgrade := "unset"
		next := http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			upgrade = r.Header.Get("Upgrade")
		})
		handler := s.checkPull(next, Entry{Host: testRegistryHost})
		req := httptest.NewRequest(http.MethodGet, "https://"+testRegistryHost+"/v2/", nil)
		req.Header.Set("Upgrade", "h2c")

		// Act
		handler.ServeHTTP(httptest.NewRecorder(), req)

		// Assert
		assert.Empty(t, upgrade)
	})
}

func Test_Entry_refusedPush(t *testing.T) {
	for _, tc := range []struct {
		name  string
		entry Entry
		want  bool
	}{
		{
			name: "an upload",
			entry: Entry{
				Reason: ReasonPullOnly,
				Method: http.MethodPost,
				Path:   "/v2/app/blobs/uploads/",
			},
			want: true,
		},
		{
			name: "an upload with a login",
			entry: Entry{
				Reason:           ReasonPullOnly,
				Method:           http.MethodPost,
				HasAuthorization: true,
				Path:             "/v2/app/blobs/uploads/",
			},
			want: true,
		},
		{
			name: "a POST with a login to the registry's management API",
			entry: Entry{
				Reason:           ReasonPullOnly,
				Method:           http.MethodPost,
				HasAuthorization: true,
				Path:             "/api/v2.0/projects/app/robots",
			},
			want: true,
		},
		{
			name: "a delete",
			entry: Entry{
				Reason: ReasonPullOnly,
				Method: http.MethodDelete,
				Path:   "/v2/app/manifests/latest",
			},
			want: true,
		},
		{
			name: "a delete through the registry's management API",
			entry: Entry{
				Reason: ReasonPullOnly,
				Method: http.MethodDelete,
				Path:   "/api/v2.0/projects/1",
			},
			want: true,
		},
		{
			name:  "a tunnel, which has no path",
			entry: Entry{Reason: ReasonPullOnly},
			want:  true,
		},
		{
			name: "docker's login attempt",
			entry: Entry{
				Reason: ReasonPullOnly,
				Method: http.MethodPost,
				Path:   "/service/token",
			},
		},
		{
			name:  "another refusal",
			entry: Entry{Reason: ReasonPathBlocked, Path: "/v2/app"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			got := tc.entry.refusedPush()

			// Assert
			assert.Equal(t, tc.want, got)
		})
	}
}

// pullOnlyCredential returns a pull-only registry login for host.
func pullOnlyCredential(host string) Credential {
	cred := testPlaceholderCredential(host, testPlaceholder)
	cred.Registry = true
	cred.PullOnly = true
	return cred
}
