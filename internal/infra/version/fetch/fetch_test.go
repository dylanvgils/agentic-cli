package fetch

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_fetchText(t *testing.T) {
	// Arrange
	url := serveVersion(t, http.StatusOK, "2.1.185\n")

	// Act
	version, err := fetchText(http.DefaultClient, url)

	// Assert
	require.NoError(t, err)
	assert.Equal(t, "2.1.185", version)
}

func Test_fetchJSON(t *testing.T) {
	t.Run("returns the version field", func(t *testing.T) {
		// Arrange
		url := serveVersion(t, http.StatusOK, `{"channel":"latest","version":"2.0.31"}`)

		// Act
		version, err := fetchJSON(http.DefaultClient, url)

		// Assert
		require.NoError(t, err)
		assert.Equal(t, "2.0.31", version)
	})

	t.Run("returns error when version is missing", func(t *testing.T) {
		// Arrange
		url := serveVersion(t, http.StatusOK, `{"channel":"latest"}`)

		// Act
		_, err := fetchJSON(http.DefaultClient, url)

		// Assert
		assert.Error(t, err)
	})
}

func Test_fetchBody(t *testing.T) {
	t.Run("returns body of a 200 response", func(t *testing.T) {
		// Arrange
		url := serveVersion(t, http.StatusOK, "body")

		// Act
		body, err := fetchBody(http.DefaultClient, url)

		// Assert
		require.NoError(t, err)
		assert.Equal(t, "body", string(body))
	})

	t.Run("returns error on non-200 response", func(t *testing.T) {
		// Arrange
		url := serveVersion(t, http.StatusNotFound, "")

		// Act
		_, err := fetchBody(http.DefaultClient, url)

		// Assert
		assert.Error(t, err)
	})
}
