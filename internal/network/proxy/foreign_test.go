package proxy

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestServerForeign_withoutConnect(t *testing.T) {
	upstream := httptest.NewTLSServer(http.NotFoundHandler())
	t.Cleanup(upstream.Close)
	plain := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(plain.Close)

	host, port := splitHostPort(upstream.Listener.Addr().String())
	_, plainPort := splitHostPort(plain.Listener.Addr().String())
	stubDefaultPorts(t, port, plainPort)

	for _, tc := range []struct {
		name string
		url  string
	}{
		{
			name: "an https url",
			url:  upstream.URL,
		},
		{
			name: "a plain http url",
			url:  plain.URL,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			log := &syncBuffer{}
			cred := testPlaceholderCredential(host, testPlaceholder)
			inject, _ := newTestInjector(t, upstream, []Credential{cred})
			server := NewServer(NewAllowlist(hostRules(host)), NewLogger(log), false, inject)
			req := httptest.NewRequest(http.MethodGet, tc.url, nil)
			req.Header.Set("X-Api-Key", "foreign-key")
			rec := httptest.NewRecorder()

			// Act
			allowLocal(server).ServeHTTP(rec, req)

			// Assert
			assert.Equal(t, http.StatusForbidden, rec.Code)
			assert.Equal(t, foreignText+"\n", rec.Body.String())
			assert.Equal(t, []string{"foreign-credential"}, loggedReasons(t, log))
		})
	}
}

func Test_Server_passForeign(t *testing.T) {
	const host = "api.example.test"
	exchanging := testPlaceholderCredential(host, testPlaceholder)
	exchanging.ExchangesToken = true

	for _, tc := range []struct {
		name     string
		cred     Credential
		key      string
		monitor  bool
		want     bool
		wantCode int
		wantBody string
		wantLog  string
	}{
		{
			name:     "a foreign key is refused and logged without its value",
			cred:     testPlaceholderCredential(host, testPlaceholder),
			key:      "foreign-key",
			wantCode: http.StatusForbidden,
			wantBody: foreignText + "\n",
			wantLog: `{"time":"0001-01-01T00:00:00Z","protocol":"","host":"api.example.test","port":"443",` +
				`"decision":"deny","enforced":true,"intercepted":true,"reason":"foreign-credential"}` + "\n",
		},
		{
			name:     "monitor mode only logs it",
			cred:     testPlaceholderCredential(host, testPlaceholder),
			key:      "foreign-key",
			monitor:  true,
			want:     true,
			wantCode: http.StatusOK,
			wantLog: `{"time":"0001-01-01T00:00:00Z","protocol":"","host":"api.example.test","port":"443",` +
				`"decision":"deny","enforced":false,"intercepted":true,"reason":"foreign-credential"}` + "\n",
		},
		{
			name:     "the placeholder passes unlogged",
			cred:     testPlaceholderCredential(host, testPlaceholder),
			key:      testPlaceholder,
			want:     true,
			wantCode: http.StatusOK,
		},
		{
			name:     "a host that exchanges the key passes another token",
			cred:     exchanging,
			key:      "exchanged-token",
			want:     true,
			wantCode: http.StatusOK,
		},
		{
			name:     "a path rule host without a credential passes any key",
			key:      "Bearer own-key",
			want:     true,
			wantCode: http.StatusOK,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			log := &syncBuffer{}
			logger := NewLogger(log)
			logger.now = func() time.Time { return time.Time{} }
			s := NewServer(NewAllowlist(hostRules(host)), logger, tc.monitor, nil)
			entry := Entry{
				Host:        host,
				Port:        portHTTPS,
				Intercepted: true,
			}
			req := httptest.NewRequest(http.MethodGet, "https://"+host+"/", nil)
			req.Header.Set("X-Api-Key", tc.key)
			rec := httptest.NewRecorder()

			// Act
			got := s.passForeign(rec, entry, tc.cred, req)

			// Assert
			assert.Equal(t, tc.want, got)
			assert.Equal(t, tc.wantCode, rec.Code)
			assert.Equal(t, tc.wantBody, rec.Body.String())
			assert.Equal(t, tc.wantLog, log.String())
		})
	}
}

func Test_hasForeign(t *testing.T) {
	cred := Credential{
		Headers:     []string{"X-Own-Key"},
		Placeholder: testPlaceholder,
	}

	for _, tc := range []struct {
		name   string
		header http.Header
		want   bool
	}{
		{
			name: "no credential",
			header: http.Header{
				"Accept": {"foreign-key"},
			},
		},
		{
			name: "the placeholder in the entry's header",
			header: http.Header{
				"X-Own-Key": {testPlaceholder},
			},
		},
		{
			name: "a foreign key in the entry's header",
			header: http.Header{
				"X-Own-Key": {"foreign-key"},
			},
			want: true,
		},
		{
			name: "a foreign key in Authorization",
			header: http.Header{
				"Authorization": {"Bearer foreign-key"},
			},
			want: true,
		},
		{
			name: "a foreign key in X-Api-Key",
			header: http.Header{
				"X-Api-Key": {"foreign-key"},
			},
			want: true,
		},
		{
			name: "a foreign key next to the placeholder",
			header: http.Header{
				"X-Own-Key":     {testPlaceholder},
				"Authorization": {"Bearer foreign-key"},
			},
			want: true,
		},
		{
			name: "a foreign key in a second value",
			header: http.Header{
				"X-Own-Key": {testPlaceholder, "foreign-key"},
			},
			want: true,
		},
		{
			name: "a foreign key in an alias of a header",
			header: http.Header{
				"X_api_key": {"foreign-key"},
			},
			want: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			got := hasForeign(tc.header, cred)

			// Assert
			assert.Equal(t, tc.want, got)
		})
	}
}

func Test_foreignValue(t *testing.T) {
	for _, tc := range []struct {
		name  string
		value string
		want  bool
	}{
		{
			name: "empty",
		},
		{
			name:  "a scheme without a credential",
			value: "Bearer",
		},
		{
			name:  "the placeholder",
			value: testPlaceholder,
		},
		{
			name:  "the placeholder after a scheme",
			value: "token " + testPlaceholder,
		},
		{
			name:  "the placeholder as Basic password",
			value: basicAuth("x-access-token", testPlaceholder),
		},
		{
			name:  "the placeholder as Basic username",
			value: basicAuth(testPlaceholder, "x-oauth-basic"),
		},
		{
			name:  "a foreign key",
			value: "foreign-key",
			want:  true,
		},
		{
			name:  "a foreign key after a scheme",
			value: "Bearer foreign-key",
			want:  true,
		},
		{
			name:  "a foreign key with the placeholder appended",
			value: "Bearer foreign-key," + testPlaceholder,
			want:  true,
		},
		{
			name:  "a foreign key between the scheme and the placeholder",
			value: "Bearer foreign-key " + testPlaceholder,
			want:  true,
		},
		{
			name:  "a foreign Basic password",
			value: basicAuth("x-access-token", "foreign-key"),
			want:  true,
		},
		{
			name:  "a foreign Basic password with the placeholder appended",
			value: basicAuth("x-access-token", "foreign-key:"+testPlaceholder),
			want:  true,
		},
		{
			name:  "a foreign Basic password next to the placeholder",
			value: basicAuth(testPlaceholder, "foreign-key-0123456789"),
			want:  true,
		},
		{
			name:  "a foreign key after a tab, before the placeholder",
			value: "Bearer\tforeign-key " + testPlaceholder,
			want:  true,
		},
		{
			name:  "a foreign key and comma before the placeholder",
			value: "foreign-key, " + testPlaceholder,
			want:  true,
		},
		{
			name:  "a foreign key as the scheme",
			value: "foreign-key-0123456789 " + testPlaceholder,
			want:  true,
		},
		{
			name:  "a malformed Basic value",
			value: "Basic !foreign-key",
			want:  true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			got := foreignValue(tc.value, testPlaceholder)

			// Assert
			assert.Equal(t, tc.want, got)
		})
	}
}
