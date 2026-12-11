package tools

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/image/script/scripttest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_javaTrustBlock(t *testing.T) {
	dir := t.TempDir()
	vars := defaultJavaTrustVars()
	vars.TrustStore = filepath.Join(dir, "store")
	vars.MsbCA = filepath.Join(dir, "msb-ca.pem")
	jdk := filepath.Join(dir, "jdk")
	path := scripttest.StubCommand(t, filepath.Join(jdk, "bin"), "keytool")
	require.NoError(t, os.MkdirAll(filepath.Join(jdk, "lib", "security"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(jdk, "lib", "security", "cacerts"), []byte("test-jdk-roots"), 0o444))
	log := filepath.Join(dir, "keytool.log")
	env := []string{path, "TEST_LOG=" + log}
	probe := printVars("JDK_JAVA_OPTIONS")
	options := "JDK_JAVA_OPTIONS=-Djavax.net.ssl.trustStore=" + vars.TrustStore + " -Djavax.net.ssl.trustStorePassword=changeit"
	importCert := "-importcert -noprompt -keystore " + vars.TrustStore + " -storepass changeit"

	t.Run("imports the proxy CA from stdin and keeps the user's options", func(t *testing.T) {
		// Act
		out, _ := scripttest.Run(t, scripttest.Script{
			Text:  scriptText("javatrust.sh"),
			Vars:  vars,
			Probe: probe,
			Env:   append(env, ProxyCAEnvName+"=test-proxy-ca", "JDK_JAVA_OPTIONS=-Dtest=1"),
		})

		// Assert
		assert.Equal(t, options+" -Dtest=1\n", out)
		assert.Equal(t, importCert+" -alias agentic-proxy\ntest-proxy-ca\n", readFile(t, log))
	})

	t.Run("imports the msb CA from its file", func(t *testing.T) {
		// Arrange
		resetFiles(t, vars.TrustStore, log)
		require.NoError(t, os.WriteFile(vars.MsbCA, []byte("test-msb-ca"), 0o644))
		t.Cleanup(func() { _ = os.Remove(vars.MsbCA) })

		// Act
		out, _ := scripttest.Run(t, scripttest.Script{
			Text:  scriptText("javatrust.sh"),
			Vars:  vars,
			Probe: probe,
			Env:   env,
		})

		// Assert
		assert.Equal(t, options+"\n", out)
		assert.Equal(t, importCert+" -alias agentic-msb -file "+vars.MsbCA+"\n", readFile(t, log))
	})

	t.Run("without a CA changes nothing", func(t *testing.T) {
		// Arrange
		resetFiles(t, vars.TrustStore, log)

		// Act
		out, _ := scripttest.Run(t, scripttest.Script{
			Text:  scriptText("javatrust.sh"),
			Vars:  vars,
			Probe: probe,
			Env:   env,
		})

		// Assert
		assert.Equal(t, "JDK_JAVA_OPTIONS=\n", out)
		assert.NoFileExists(t, vars.TrustStore)
	})

	t.Run("warns and starts anyway when keytool fails", func(t *testing.T) {
		// Act
		out, stderr := scripttest.Run(t, scripttest.Script{
			Text:  scriptText("javatrust.sh"),
			Vars:  vars,
			Probe: probe,
			Env:   append(env, ProxyCAEnvName+"=test-proxy-ca", "TEST_KEYTOOL_FAIL=1"),
		})

		// Assert
		assert.Equal(t, "JDK_JAVA_OPTIONS=\n", out)
		assert.Equal(t, "warning: Java won't trust the proxy CA\n", stderr)
	})
}

func TestToolEntrypoints_trustProxyCA(t *testing.T) {
	example := testTool("example")

	for _, tc := range []struct {
		name     string
		extras   []string
		wantJava bool
	}{
		{
			name:     "builds the Java store before exec on the java extra",
			extras:   []string{"java"},
			wantJava: true,
		},
		{
			name: "leaves Java out without the java extra",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			result := renderStage(buildToolStage(example, "base", ImageInfo{Extras: tc.extras}))

			// Assert
			java := strings.Index(result, "export JDK_JAVA_OPTIONS=")
			assert.Equal(t, tc.wantJava, java != -1)
			if tc.wantJava {
				assert.Less(t, java, strings.Index(result, "exec example"))
			}
			assert.Contains(t, result, "LABEL "+ProxyTrustLabel+"=true", "run checks the label before passing the CA")
		})
	}
}
