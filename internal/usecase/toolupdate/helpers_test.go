package toolupdate

import (
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
)

// fakeUpstream implements Upstream with the func itself.
type fakeUpstream func(tool, installedLabel string) (string, bool, bool)

func (f fakeUpstream) LatestToolVersion(tool, installedLabel string) (string, bool, bool) {
	return f(tool, installedLabel)
}

// newRequest returns a Request for claude with an empty rc and a temp data dir.
func newRequest(t *testing.T) Request {
	t.Helper()
	return Request{
		Home:  t.TempDir(),
		RC:    &agenticrc.Config{},
		Tool:  "claude",
		Image: "agentic-claude",
	}
}

// fakePrompter answers OfferToolUpdate with its func.
type fakePrompter func(tool, installed, latest string) bool

func (f fakePrompter) OfferToolUpdate(tool, installed, latest string) bool {
	return f(tool, installed, latest)
}
