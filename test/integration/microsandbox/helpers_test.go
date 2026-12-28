//go:build integration

package microsandbox

import (
	"encoding/json"
	"net"
	"net/http"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// writableScript prints <label>=rw when path can be created (and removes it again), <label>=ro otherwise.
func writableScript(label, path string) string {
	return "touch " + path + " 2>/dev/null && rm " + path + " && echo " + label + "=rw || echo " + label + "=ro"
}

// hostFilesScript creates files and a symlink in dir and checks the host file's owner.
func hostFilesScript(dir string) string {
	return "set -e; umask 022; cd " + dir + "; touch plain executable; chmod 755 executable; ln -s plain link; " +
		`[ "$(stat -c %u host)" = "$(id -u)" ] && echo owner=same || echo owner=other`
}

// reachableScript prints <label>=ok when a request to url succeeds, <label>=blocked otherwise.
func reachableScript(label, url string) string {
	return "curl --fail --silent --show-error --max-time 20 --output /dev/null " + url + " && echo " + label + "=ok || echo " + label + "=blocked"
}

// serveHost serves 200 on all host interfaces and returns its URL as the guest sees the host.
func serveHost(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", ":0")
	require.NoError(t, err)

	server := &http.Server{
		Handler:           http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}),
		ReadHeaderTimeout: time.Second,
	}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })

	port := listener.Addr().(*net.TCPAddr).Port
	return "http://host.microsandbox.internal:" + strconv.Itoa(port)
}

// valueAfter returns the integer that follows prefix on its line in out.
func valueAfter(t *testing.T, out, prefix string) int {
	t.Helper()
	_, rest, ok := strings.Cut(out, prefix)
	require.True(t, ok, "no %q in output", prefix)
	line, _, _ := strings.Cut(rest, "\n")
	value, err := strconv.Atoi(strings.TrimSpace(line))
	require.NoError(t, err)
	return value
}

// runningVMs returns the names of the running VMs of run id.
func runningVMs(t *testing.T, id string) []string {
	t.Helper()
	out, err := exec.Command("msb", "ls", "--running", "--label", "agentic.run="+id, "--format", "json").Output()
	require.NoError(t, err)

	var vms []struct {
		Name string `json:"name"`
	}
	if len(strings.TrimSpace(string(out))) > 0 {
		require.NoError(t, json.Unmarshal(out, &vms))
	}

	names := make([]string, 0, len(vms))
	for _, vm := range vms {
		names = append(names, vm.Name)
	}
	return names
}

// diskScript prints dir's owner, entry count and filesystem type, then adds a marker file.
func diskScript(dir string) string {
	return "set -e; cd " + dir + `; [ "$(stat -c %u .)" = "$(id -u)" ] && echo owner=same || echo owner=other; ` +
		`echo entries=$(ls -A | wc -l); echo type=$(stat -f -c %T .); touch marker`
}

// removeDisksOf removes the msb volumes of dir's sandbox dirs when the test ends.
func removeDisksOf(t *testing.T, dir string) {
	t.Helper()
	prefix := "agentic-" + filepath.Base(dir) + "-"

	t.Cleanup(func() {
		out, err := exec.Command("msb", "volume", "ls", "--quiet").Output()
		require.NoError(t, err)

		for _, name := range strings.Fields(string(out)) {
			if strings.HasPrefix(name, prefix) {
				removeErr := exec.Command("msb", "volume", "rm", name).Run()
				assert.NoError(t, removeErr)
			}
		}
	})
}
