package proxy

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"net/http/httputil"
	"net/textproto"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestServerConnectInject(t *testing.T) {
	release := make(chan struct{})
	hung := make(chan struct{}, 1)
	mux := http.NewServeMux()
	mux.HandleFunc("/echo", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, r.Header.Get("X-Api-Key")+"|"+r.Host)
	})
	mux.HandleFunc("/aliases", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, strings.Join(r.Header.Values("X_Api_Key"), ","))
	})
	mux.HandleFunc("/sse", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: one\n\n")
		w.(http.Flusher).Flush()
		<-release
	})
	mux.HandleFunc("/reflect", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Echo-Api-Key", r.Header.Get("X-Api-Key"))
	})
	mux.HandleFunc("/reflect-late", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Hint", r.Header.Get("X-Api-Key"))
		w.WriteHeader(http.StatusEarlyHints)
		w.Header().Del("X-Hint")
		w.Header().Set("Trailer", "X-Echo-Api-Key")
		_, _ = io.WriteString(w, "ok")
		w.Header().Set("X-Echo-Api-Key", r.Header.Get("X-Api-Key"))
	})
	mux.HandleFunc("/private", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Api-Key") != "real-secret" {
			w.WriteHeader(http.StatusUnauthorized)
		}
	})
	mux.HandleFunc("/hang", func(_ http.ResponseWriter, r *http.Request) {
		hung <- struct{}{}
		<-r.Context().Done()
	})
	mux.HandleFunc("/drop", func(w http.ResponseWriter, _ *http.Request) {
		conn, _, _ := w.(http.Hijacker).Hijack()
		_ = conn.Close()
	})
	upstream := httptest.NewTLSServer(mux)
	t.Cleanup(upstream.Close)

	upstreamAddr := upstream.Listener.Addr().String()
	upstreamHost, upstreamPort := splitHostPort(upstreamAddr)
	stubDefaultPorts(t, upstreamPort)
	creds := []Credential{{Hosts: []string{upstreamHost}, Headers: []string{"X-Api-Key"}, Placeholder: testPlaceholder, Secret: "real-secret"}}

	// startInjecting starts a proxy allowing the upstream that swaps creds, logging to w, and a client trusting its CA
	startInjecting := func(t *testing.T, w io.Writer) (*httptest.Server, *http.Client, *Injector) {
		inject, roots := newTestInjector(t, upstream, creds)
		proxy := startProxy(t, NewServer(NewAllowlist(hostRules(upstreamHost)), NewLogger(w), false, inject))
		return proxy, httpsClientVia(t, proxy.URL, roots), inject
	}
	// withKey returns a GET for path sending key as X-Api-Key, or no key when empty
	withKey := func(t *testing.T, path, key string) *http.Request {
		req := mustGet(t, upstream.URL+path)
		if key != "" {
			req.Header.Set("X-Api-Key", key)
		}
		return req
	}

	t.Run("placeholder in the client's header is swapped for the secret", func(t *testing.T) {
		// Arrange
		var logBuf syncBuffer
		_, client, _ := startInjecting(t, &logBuf)

		// Act
		resp, err := client.Do(withKey(t, "/echo", testPlaceholder))

		// Assert
		require.NoError(t, err)
		defer resp.Body.Close() //nolint:errcheck
		body, _ := io.ReadAll(resp.Body)
		assert.Equal(t, "real-secret|"+upstreamAddr, string(body))
		// The open line is written behind the tunnel
		assert.Eventually(t, func() bool { return strings.Contains(logBuf.String(), `"intercepted":true`) }, 5*time.Second, 10*time.Millisecond)
	})

	t.Run("intercepted request is served while the log write is held", func(t *testing.T) {
		// Arrange
		_, client, _ := startInjecting(t, stubBlockedLog(t))

		// Act
		resp, err := client.Do(withKey(t, "/echo", testPlaceholder))

		// Assert
		require.NoError(t, err)
		defer resp.Body.Close() //nolint:errcheck
		assert.Equal(t, http.StatusOK, resp.StatusCode)
	})

	t.Run("h2 client multiplexes concurrent requests on one tunnel", func(t *testing.T) {
		// Arrange
		_, client, _ := startInjecting(t, io.Discard)
		client.Transport.(*http.Transport).ForceAttemptHTTP2 = true
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		hanging := make(chan error, 1)
		go func() {
			req := withKey(t, "/hang", testPlaceholder).WithContext(ctx)
			resp, err := client.Do(req)
			if err == nil {
				_ = resp.Body.Close()
			}
			hanging <- err
		}()
		<-hung

		var reused bool
		trace := &httptrace.ClientTrace{GotConn: func(info httptrace.GotConnInfo) { reused = info.Reused }}
		req := withKey(t, "/echo", testPlaceholder)

		// Act
		resp, err := client.Do(req.WithContext(httptrace.WithClientTrace(req.Context(), trace)))

		// Assert
		require.NoError(t, err)
		defer resp.Body.Close() //nolint:errcheck
		body, _ := io.ReadAll(resp.Body)
		assert.Equal(t, 2, resp.ProtoMajor)
		assert.Equal(t, "real-secret|"+upstreamAddr, string(body))
		assert.True(t, reused, "second request opened its own tunnel")
		cancel()
		assert.ErrorIs(t, <-hanging, context.Canceled)
	})

	t.Run("credentialed host resolving to a blocked address returns 403 and logs the reason", func(t *testing.T) {
		// Arrange
		inject, roots := newTestInjector(t, upstream, creds)
		guarded := upstream.Client().Transport.(*http.Transport).Clone()
		guarded.DialContext = newUpstream(blockedAddr).dialer.DialContext
		inject.transport = guarded
		var logBuf syncBuffer
		proxy := startProxy(t, NewServer(NewAllowlist(hostRules(upstreamHost)), NewLogger(&logBuf), false, inject))

		// Act
		resp, err := httpsClientVia(t, proxy.URL, roots).Get(upstream.URL + "/echo")

		// Assert
		require.NoError(t, err)
		defer resp.Body.Close() //nolint:errcheck
		assert.Equal(t, http.StatusForbidden, resp.StatusCode)
		assert.Contains(t, logBuf.String(), `"decision":"deny","enforced":true,"intercepted":true,"reason":"blocked-address"`)
	})

	t.Run("failed upstream returns a fixed 502 and logs the error", func(t *testing.T) {
		// Arrange
		var logBuf syncBuffer
		_, client, _ := startInjecting(t, &logBuf)

		// Act
		resp, err := client.Get(upstream.URL + "/drop")

		// Assert
		require.NoError(t, err)
		defer resp.Body.Close() //nolint:errcheck
		body, _ := io.ReadAll(resp.Body)
		assert.Equal(t, http.StatusBadGateway, resp.StatusCode)
		assert.Equal(t, "upstream unreachable via agentic proxy\n", string(body))
		assert.Contains(t, logBuf.String(), `"reason":"upstream-failed","error":`)
	})

	for _, tc := range []struct {
		name       string
		keys       []string
		wantLogged bool
	}{
		{name: "rejected tunnel that never sent the placeholder is logged once it closes", keys: []string{""}, wantLogged: true},
		{name: "accepted tunnel that never sent the placeholder is not logged", keys: []string{testPlaceholder}},
		{name: "tunnel that sent the placeholder after an unauthenticated request is not logged", keys: []string{"", testPlaceholder}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			var logBuf syncBuffer
			_, client, _ := startInjecting(t, &logBuf)

			// Act
			for _, key := range tc.keys {
				resp, err := client.Do(withKey(t, "/private", key))
				require.NoError(t, err)
				_, _ = io.ReadAll(resp.Body)
				resp.Body.Close() //nolint:errcheck
			}
			client.CloseIdleConnections()

			// Assert
			logged := func() bool { return strings.Contains(logBuf.String(), `"intercepted":true,"reason":"no-placeholder"`) }
			if tc.wantLogged {
				assert.Eventually(t, logged, 2*time.Second, 10*time.Millisecond)
			} else {
				assert.Never(t, logged, 200*time.Millisecond, 10*time.Millisecond)
			}
		})
	}

	for _, tc := range []struct {
		name string
		key  string
	}{
		{name: "secret", key: testPlaceholder},
		{name: "basic-encoded secret", key: "Basic " + base64.StdEncoding.EncodeToString([]byte("x-access-token:"+testPlaceholder))},
	} {
		t.Run(tc.name+" echoed in a response header reaches the tool as the placeholder", func(t *testing.T) {
			// Arrange
			_, client, _ := startInjecting(t, io.Discard)

			// Act
			resp, err := client.Do(withKey(t, "/reflect", tc.key))

			// Assert
			require.NoError(t, err)
			defer resp.Body.Close() //nolint:errcheck
			assert.Equal(t, tc.key, resp.Header.Get("X-Echo-Api-Key"))
		})
	}

	t.Run("secret echoed in a 1xx header or trailer reaches the tool as the placeholder", func(t *testing.T) {
		// Arrange
		_, client, _ := startInjecting(t, io.Discard)
		var hint string
		trace := &httptrace.ClientTrace{Got1xxResponse: func(_ int, header textproto.MIMEHeader) error {
			hint = header.Get("X-Hint")
			return nil
		}}
		req := withKey(t, "/reflect-late", testPlaceholder)
		req = req.WithContext(httptrace.WithClientTrace(req.Context(), trace))

		// Act
		resp, err := client.Do(req)

		// Assert
		require.NoError(t, err)
		defer resp.Body.Close() //nolint:errcheck
		_, err = io.ReadAll(resp.Body)
		require.NoError(t, err)
		assert.Equal(t, testPlaceholder, hint)
		assert.Equal(t, testPlaceholder, resp.Trailer.Get("X-Echo-Api-Key"))
	})

	t.Run("request host header cannot redirect the upstream", func(t *testing.T) {
		// Arrange
		_, client, _ := startInjecting(t, io.Discard)
		req := withKey(t, "/echo", testPlaceholder)
		req.Host = "evil.test"

		// Act
		resp, err := client.Do(req)

		// Assert
		require.NoError(t, err)
		defer resp.Body.Close() //nolint:errcheck
		body, _ := io.ReadAll(resp.Body)
		assert.Equal(t, "real-secret|"+upstreamAddr, string(body))
	})

	t.Run("sse events stream before the response ends", func(t *testing.T) {
		// Arrange
		_, client, _ := startInjecting(t, io.Discard)
		defer close(release)

		// Act
		resp, err := client.Get(upstream.URL + "/sse")
		require.NoError(t, err)
		defer resp.Body.Close() //nolint:errcheck
		line, err := bufio.NewReader(resp.Body).ReadString('\n')

		// Assert
		require.NoError(t, err)
		assert.Equal(t, "data: one\n", line)
	})

	t.Run("underscore alias of a credential header is stripped", func(t *testing.T) {
		// Arrange
		_, client, _ := startInjecting(t, io.Discard)
		req := mustGet(t, upstream.URL+"/aliases")
		req.Header.Set("X_Api_Key", testPlaceholder)

		// Act
		resp, err := client.Do(req)

		// Assert
		require.NoError(t, err)
		defer resp.Body.Close() //nolint:errcheck
		body, _ := io.ReadAll(resp.Body)
		assert.Empty(t, string(body))
	})

	t.Run("failed hijack returns a fixed 500 and logs the error", func(t *testing.T) {
		// Arrange
		inject, _ := newTestInjector(t, upstream, creds)
		var logBuf syncBuffer
		server := NewServer(NewAllowlist(hostRules(upstreamHost)), NewLogger(&logBuf), false, inject)
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodConnect, "http://"+upstreamAddr, nil)
		req.Host = upstreamAddr

		// Act
		server.ServeHTTP(w, req)

		// Assert
		assert.Equal(t, http.StatusInternalServerError, w.Code)
		assert.Equal(t, proxyFailedText+"\n", w.Body.String())
		assert.Contains(t, logBuf.String(), `"reason":"proxy-failed","error":"connection does not support hijacking"`)
		assert.NotContains(t, logBuf.String(), `"intercepted"`)
	})

	t.Run("client rejecting the cert is logged as not intercepted", func(t *testing.T) {
		// Arrange
		var logBuf syncBuffer
		proxy, _, _ := startInjecting(t, &logBuf)

		// Act
		_, err := httpsClientVia(t, proxy.URL, x509.NewCertPool()).Get(upstream.URL + "/echo")

		// Assert
		require.Error(t, err)
		assert.Eventually(t, func() bool { return strings.Contains(logBuf.String(), `"reason":"proxy-failed","error":`) }, 5*time.Second, 10*time.Millisecond)
		assert.NotContains(t, logBuf.String(), `"intercepted"`)
	})

	t.Run("failed client handshake logs what the client offered", func(t *testing.T) {
		// Arrange
		var logBuf syncBuffer
		proxy, _, _ := startInjecting(t, &logBuf)
		conn := rawConnect(t, proxy.Listener.Addr().String(), upstreamAddr)
		client := tls.Client(conn, &tls.Config{
			ServerName:       upstreamHost,
			RootCAs:          x509.NewCertPool(),
			NextProtos:       []string{"http/1.1"},
			CurvePreferences: []tls.CurveID{tls.X25519},
		})

		// Act
		err := client.Handshake()

		// Assert
		require.Error(t, err)
		_ = client.Close()
		want := `"client_hello":"versions=TLS 1.3,TLS 1.2 groups=X25519 alpn=http/1.1 ciphers=`
		assert.Eventually(t, func() bool { return strings.Contains(logBuf.String(), want) }, 5*time.Second, 10*time.Millisecond)
	})

	t.Run("client closing during the handshake is logged as client-closed", func(t *testing.T) {
		// Arrange
		var logBuf syncBuffer
		proxy, _, _ := startInjecting(t, &logBuf)

		// Act
		conn := rawConnect(t, proxy.Listener.Addr().String(), upstreamAddr)
		_ = conn.Close()

		// Assert
		assert.Eventually(t, func() bool { return strings.Contains(logBuf.String(), `"reason":"client-closed"`) }, 5*time.Second, 10*time.Millisecond)
		assert.NotContains(t, logBuf.String(), `"intercepted"`)
	})

	t.Run("client cancelling a request is logged as client-closed", func(t *testing.T) {
		// Arrange
		var logBuf syncBuffer
		_, client, _ := startInjecting(t, &logBuf)
		ctx, cancel := context.WithCancel(context.Background())
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, upstream.URL+"/hang", nil)
		require.NoError(t, err)
		go func() {
			<-hung
			cancel()
		}()

		// Act
		_, err = client.Do(req)

		// Assert
		require.ErrorIs(t, err, context.Canceled)
		assert.Eventually(t, func() bool { return strings.Contains(logBuf.String(), `"reason":"client-closed"`) }, 5*time.Second, 10*time.Millisecond)
		assert.NotContains(t, logBuf.String(), `"upstream-failed"`)
	})

	t.Run("trace is refused before reaching the upstream", func(t *testing.T) {
		// Arrange
		_, client, _ := startInjecting(t, io.Discard)
		req, err := http.NewRequest(http.MethodTrace, upstream.URL+"/echo", nil)
		require.NoError(t, err)

		// Act
		resp, err := client.Do(req)

		// Assert
		require.NoError(t, err)
		defer resp.Body.Close() //nolint:errcheck
		body, _ := io.ReadAll(resp.Body)
		assert.Equal(t, http.StatusMethodNotAllowed, resp.StatusCode)
		assert.NotContains(t, string(body), "real-secret")
	})

	t.Run("trailing-dot host shares the normalized cert", func(t *testing.T) {
		// Arrange
		proxy, _, inject := startInjecting(t, io.Discard)

		// Act
		conn := rawConnect(t, proxy.Listener.Addr().String(), net.JoinHostPort(upstreamHost+".", upstreamPort))
		defer conn.Close() //nolint:errcheck

		// Assert
		assert.Len(t, inject.leaves, 1)
		assert.Contains(t, inject.leaves, upstreamHost)
	})

	t.Run("monitor mode still swaps for a denied host", func(t *testing.T) {
		// Arrange
		inject, roots := newTestInjector(t, upstream, creds)
		var logBuf syncBuffer
		proxy := startProxy(t, NewServer(NewAllowlist(nil), NewLogger(&logBuf), true, inject))

		// Act
		resp, err := httpsClientVia(t, proxy.URL, roots).Do(withKey(t, "/echo", testPlaceholder))

		// Assert
		require.NoError(t, err)
		defer resp.Body.Close() //nolint:errcheck
		body, _ := io.ReadAll(resp.Body)
		assert.Equal(t, "real-secret|"+upstreamAddr, string(body))
		// The open line is written behind the tunnel
		assert.Eventually(t, func() bool {
			return strings.Contains(logBuf.String(), `"decision":"deny","enforced":false,"intercepted":true`)
		}, 5*time.Second, 10*time.Millisecond)
	})

	t.Run("denied credentialed host is refused without issuing a cert", func(t *testing.T) {
		// Arrange
		inject, _ := newTestInjector(t, upstream, creds)
		var logBuf syncBuffer
		proxy := startProxy(t, NewServer(NewAllowlist(nil), NewLogger(&logBuf), false, inject))

		// Act
		resp := connect(t, proxy.Listener.Addr().String(), upstreamAddr)
		defer resp.Body.Close() //nolint:errcheck

		// Assert
		assert.Equal(t, http.StatusForbidden, resp.StatusCode)
		assert.Empty(t, inject.leaves)
		assert.NotContains(t, logBuf.String(), `"intercepted"`)
	})

	for _, tc := range []struct {
		name     string
		credHost func(echoHost string) string
	}{
		{name: "host without a credential tunnels without issuing a cert", credHost: func(string) string { return "other.test" }},
		{name: "credentialed host on another port tunnels without issuing a cert", credHost: func(echoHost string) string { return echoHost }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			echoHost, echoPort := startEchoServer(t)
			stubDefaultPorts(t, echoPort)
			echoCreds := []Credential{{Hosts: []string{tc.credHost(echoHost)}, Headers: creds[0].Headers, Placeholder: testPlaceholder, Secret: "real-secret"}}
			inject, _ := newTestInjector(t, upstream, echoCreds)
			var logBuf syncBuffer
			proxy := startProxy(t, allowLocal(NewServer(NewAllowlist(hostRules(echoHost)), NewLogger(&logBuf), false, inject)))
			hello := clientHello(t, "")

			// Act
			conn := rawConnect(t, proxy.Listener.Addr().String(), net.JoinHostPort(echoHost, echoPort))
			defer conn.Close() //nolint:errcheck
			echo, err := echoed(t, conn, hello)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, hello, echo)
			assert.Empty(t, inject.leaves)
			assert.NotContains(t, logBuf.String(), `"intercepted"`)
		})
	}

	t.Run("plain http to a credentialed host is not intercepted", func(t *testing.T) {
		// Arrange
		plain := httptest.NewServer(mux)
		t.Cleanup(plain.Close)
		plainHost, plainPort := splitHostPort(plain.Listener.Addr().String())
		stubDefaultPorts(t, plainPort)
		inject, _ := newTestInjector(t, upstream, creds)
		var logBuf syncBuffer
		proxy := startProxy(t, allowLocal(NewServer(NewAllowlist(hostRules(plainHost)), NewLogger(&logBuf), false, inject)))

		// Act
		resp := proxyGet(t, proxy.URL, plain.URL+"/echo")
		defer resp.Body.Close() //nolint:errcheck
		body, _ := io.ReadAll(resp.Body)

		// Assert
		assert.Equal(t, "|"+plain.Listener.Addr().String(), string(body))
		assert.NotContains(t, logBuf.String(), `"intercepted"`)
	})
}

func TestServerConnectInject_upstreamReuse(t *testing.T) {
	const burst = 8
	arrived := make(chan struct{}, burst)
	var release atomic.Pointer[chan struct{}]
	var newConns atomic.Int64
	upstream := httptest.NewUnstartedServer(http.HandlerFunc(func(_ http.ResponseWriter, _ *http.Request) {
		gate := *release.Load()
		arrived <- struct{}{}
		<-gate
	}))
	upstream.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateNew {
			newConns.Add(1)
		}
	}
	upstream.StartTLS() // HTTP/1.1 only, so each concurrent request needs its own upstream conn
	t.Cleanup(upstream.Close)

	upstreamHost, upstreamPort := splitHostPort(upstream.Listener.Addr().String())
	stubDefaultPorts(t, upstreamPort)
	inject, roots := newTestInjector(t, upstream, nil, upstreamHost)
	// The injector's own transport, only pointed at the loopback upstream and its CA
	transport := NewInjector(newTestProxyCA(t, upstreamHost), nil).transport.(*http.Transport).Clone()
	transport.DialContext = (&net.Dialer{}).DialContext
	transport.TLSClientConfig = upstream.Client().Transport.(*http.Transport).TLSClientConfig.Clone()
	t.Cleanup(transport.CloseIdleConnections)
	inject.transport = transport
	rules := []Rule{{Host: upstreamHost, Paths: []string{"/**"}}}
	proxy := startProxy(t, NewServer(NewAllowlist(rules), NewLogger(nil), false, inject))
	client := httpsClientVia(t, proxy.URL, roots)

	// runBurst sends burst concurrent requests held at the upstream until all arrive, returning the upstream conns it opened
	runBurst := func(t *testing.T) int64 {
		before := newConns.Load()
		gate := make(chan struct{})
		release.Store(&gate)
		var wg sync.WaitGroup
		for range burst {
			wg.Go(func() {
				resp, err := client.Get(upstream.URL)
				if assert.NoError(t, err) {
					_, _ = io.Copy(io.Discard, resp.Body)
					_ = resp.Body.Close()
				}
			})
		}
		for range burst {
			<-arrived
		}
		close(gate)
		wg.Wait()
		return newConns.Load() - before
	}
	first := runBurst(t)

	// Act
	second := runBurst(t)

	// Assert
	assert.Equal(t, int64(burst), first)
	assert.LessOrEqual(t, second, int64(2), "a burst's idle upstream conns serve the next one")
}

func TestServerConnectSubstitute(t *testing.T) {
	placeholder := testPlaceholder
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, r.Header.Get("Authorization")+"|"+r.Header.Get("X-Other"))
	}))
	t.Cleanup(upstream.Close)

	upstreamHost, upstreamPort := splitHostPort(upstream.Listener.Addr().String())
	stubDefaultPorts(t, upstreamPort)
	inject, roots := newTestInjector(t, upstream, []Credential{testPlaceholderCredential(upstreamHost, placeholder)})
	proxy := startProxy(t, NewServer(NewAllowlist(hostRules(upstreamHost)), NewLogger(io.Discard), false, inject))

	cases := map[string]struct{ authorization, want string }{
		"bearer placeholder is swapped": {"Bearer " + placeholder, "Bearer test-secret"},
		"basic placeholder is swapped":  {"Basic " + base64.StdEncoding.EncodeToString([]byte("x-access-token:"+placeholder)), "Basic " + base64.StdEncoding.EncodeToString([]byte("x-access-token:test-secret"))},
		"the tool's own value passes":   {"Bearer own-token", "Bearer own-token"},
		"no header stays absent":        {"", ""},
	}

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			// Arrange
			req, err := http.NewRequest(http.MethodGet, upstream.URL, nil)
			require.NoError(t, err)
			if c.authorization != "" {
				req.Header.Set("Authorization", c.authorization)
			}
			req.Header.Set("X-Other", placeholder)

			// Act
			resp, err := httpsClientVia(t, proxy.URL, roots).Do(req)

			// Assert
			require.NoError(t, err)
			defer resp.Body.Close() //nolint:errcheck
			body, err := io.ReadAll(resp.Body)
			require.NoError(t, err)
			assert.Equal(t, c.want+"|"+placeholder, string(body), "headers the credential doesn't list keep the placeholder")
		})
	}
}

func TestNewInjector(t *testing.T) {
	// Act
	inject := NewInjector(newTestProxyCA(t, "api.example.test"), nil)

	// Assert
	transport, ok := inject.transport.(*http.Transport)
	require.True(t, ok)
	assert.Equal(t, idleTimeout, transport.IdleConnTimeout)
	assert.Equal(t, maxIdleConnsPerHost, transport.MaxIdleConnsPerHost)
	assert.Equal(t, &http.HTTP2Config{
		SendPingTimeout: upstreamUserTimeout,
		PingTimeout:     pingTimeout,
	}, transport.HTTP2)
}

func Test_credentialFor(t *testing.T) {
	cred := testPlaceholderCredential("api.example.test", testPlaceholder)
	inject := NewInjector(newTestProxyCA(t, "api.example.test"), []Credential{cred})

	t.Run("nil injector has no credential", func(t *testing.T) {
		// Arrange
		var none *Injector

		// Act
		_, ok := none.credentialFor("api.example.test", "443")

		// Assert
		assert.False(t, ok)
	})

	t.Run("exact host matches regardless of case and trailing dot", func(t *testing.T) {
		// Act
		got, ok := inject.credentialFor("API.example.test.", "443")

		// Assert
		require.True(t, ok)
		assert.Equal(t, cred, got)
	})

	for _, tc := range []struct {
		name string
		host string
		port string
	}{
		{
			name: "subdomain of a credentialed host has no credential",
			host: "evil.api.example.test",
			port: "443",
		},
		{
			name: "unmatched host has no credential",
			host: "example-test.evil",
			port: "443",
		},
		{
			name: "credentialed host on port 80 has no credential",
			host: "api.example.test",
			port: "80",
		},
		{
			name: "credentialed host on port 8443 has no credential",
			host: "api.example.test",
			port: "8443",
		},
		{
			name: "credentialed host without a port has no credential",
			host: "api.example.test",
			port: "",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			_, ok := inject.credentialFor(tc.host, tc.port)

			// Assert
			assert.False(t, ok)
		})
	}
}

func Test_reverseProxy(t *testing.T) {
	inject := NewInjector(newTestProxyCA(t, "api.example.test"), nil)
	cases := map[string]struct{ host, port string }{
		"api.example.test":      {"api.example.test", "443"},
		"api.example.test:8443": {"api.example.test", "8443"},
		"[::1]":                 {"::1", "443"},
		"[::1]:8443":            {"::1", "8443"},
		"127.0.0.1":             {"127.0.0.1", "443"},
	}

	for want, target := range cases {
		t.Run("targets "+want, func(t *testing.T) {
			// Arrange
			in := httptest.NewRequest(http.MethodGet, "https://evil.test/path", nil)
			pr := &httputil.ProxyRequest{In: in, Out: in.Clone(in.Context())}

			// Act
			inject.reverseProxy(target.host, target.port, Credential{}, strings.NewReplacer(), func(*http.Response) {}).Rewrite(pr)

			// Assert
			assert.Equal(t, want, pr.Out.URL.Host)
			assert.Equal(t, "/path", pr.Out.URL.Path)
		})
	}
}

func Test_leaf(t *testing.T) {
	t.Run("caches the cert per host", func(t *testing.T) {
		// Arrange
		inject := NewInjector(newTestProxyCA(t, "api.example.test"), nil)
		first, err := inject.leaf("api.example.test")
		require.NoError(t, err)

		// Act
		again, err := inject.leaf("api.example.test")

		// Assert
		require.NoError(t, err)
		assert.Same(t, first, again)
		assert.Equal(t, []string{"api.example.test"}, again.Leaf.DNSNames)
	})

	t.Run("an IP host gets an IP SAN and a CN that isn't a hostname", func(t *testing.T) {
		// Arrange
		inject := NewInjector(newTestProxyCA(t, "203.0.113.7"), nil)

		// Act
		cert, err := inject.leaf("203.0.113.7")

		// Assert
		require.NoError(t, err)
		assert.Equal(t, "agentic proxy", cert.Leaf.Subject.CommonName)
		assert.Empty(t, cert.Leaf.DNSNames)
		require.Len(t, cert.Leaf.IPAddresses, 1)
		assert.Equal(t, "203.0.113.7", cert.Leaf.IPAddresses[0].String())
	})
}

func Test_blockMethods(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	handler := blockMethods(next)

	t.Run("header-reflecting and tunnel methods are refused in any case", func(t *testing.T) {
		for _, method := range []string{http.MethodTrace, "trace", "Track", http.MethodConnect} {
			// Arrange
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(method, "https://api.example.test/", nil)

			// Act
			handler.ServeHTTP(rec, req)

			// Assert
			assert.Equal(t, http.StatusMethodNotAllowed, rec.Code, method)
		}
	})

	t.Run("other methods are forwarded", func(t *testing.T) {
		for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodOptions} {
			// Arrange
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(method, "https://api.example.test/", nil)

			// Act
			handler.ServeHTTP(rec, req)

			// Assert
			assert.Equal(t, http.StatusNoContent, rec.Code, method)
		}
	})
}

func Test_authWatch_missedPlaceholder(t *testing.T) {
	cred := testPlaceholderCredential("api.example.test", testPlaceholder)
	withPlaceholder := http.Header{"Authorization": {"Bearer " + testPlaceholder}}
	unauthorized := &http.Response{StatusCode: http.StatusUnauthorized}

	cases := map[string]struct {
		cred     Credential
		header   http.Header
		response *http.Response
		want     bool
	}{
		"auth failure without placeholder": {cred, http.Header{}, unauthorized, true},
		"auth failure with placeholder":    {cred, withPlaceholder, unauthorized, false},
		"no auth failure":                  {cred, http.Header{}, &http.Response{StatusCode: http.StatusOK}, false},
		"credential without headers":       {Credential{Placeholder: testPlaceholder}, http.Header{}, unauthorized, false},
	}

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			// Arrange
			watch := &authWatch{}
			watch.request(c.header, c.cred)
			watch.response(c.response)

			// Act
			got := watch.missedPlaceholder(c.cred)

			// Assert
			assert.Equal(t, c.want, got)
		})
	}
}

func Test_awaitFirstByte(t *testing.T) {
	t.Run("replays the first byte after waiting for it", func(t *testing.T) {
		// Arrange
		client, server := net.Pipe()
		defer client.Close() //nolint:errcheck
		go func() {
			time.Sleep(20 * time.Millisecond)
			_, _ = io.WriteString(client, "GET / HTTP/1.1")
		}()

		// Act
		conn, err := awaitFirstByte(server, time.Second)
		require.NoError(t, err)
		got := make([]byte, len("GET / HTTP/1.1"))
		_, readErr := io.ReadFull(conn, got)

		// Assert
		require.NoError(t, readErr)
		assert.Equal(t, "GET / HTTP/1.1", string(got))
	})

	t.Run("gives up after the timeout", func(t *testing.T) {
		// Arrange
		client, server := net.Pipe()
		defer client.Close() //nolint:errcheck

		// Act
		_, err := awaitFirstByte(server, 10*time.Millisecond)

		// Assert
		require.ErrorIs(t, err, os.ErrDeadlineExceeded)
	})
}
