package proxy

import (
	"encoding/base64"
	"net/http"
	"slices"
	"strings"
)

// foreignText is the body of a 403 for a credential other than the placeholder.
const foreignText = "credential blocked by agentic proxy: this host only accepts the key agentic injects; " +
	"the tool may still use a saved login instead of that key"

// credentialHeaders are checked on every credential host, next to its own headers.
var credentialHeaders = []string{"Authorization", "X-Api-Key"}

// passForeign reports whether r may go on, refusing any credential but the placeholder.
func (s *Server) passForeign(w http.ResponseWriter, entry Entry, cred Credential, r *http.Request) bool {
	if !cred.refusesForeign() || !hasForeign(r.Header, cred) {
		return true
	}

	s.blockForeign(w, entry)
	return s.monitor
}

// blockForeign logs entry as foreign and answers 403; monitor mode only logs it.
func (s *Server) blockForeign(w http.ResponseWriter, entry Entry) {
	blocked := s.refusedUnlessMonitor(entry, ReasonForeignCredential)
	s.logger.Log(blocked)

	if blocked.Enforced {
		http.Error(w, foreignText, http.StatusForbidden)
	}
}

// refusesForeign reports whether c has a placeholder and no other credential may be sent.
func (c Credential) refusesForeign() bool {
	return c.Placeholder != "" && !c.ExchangesToken
}

// hasForeign reports whether a credential header holds anything but the placeholder.
func hasForeign(header http.Header, cred Credential) bool {
	checked := make(map[string]bool)
	for _, name := range slices.Concat(credentialHeaders, cred.Headers) {
		checked[headerAlias(name)] = true
	}

	isForeign := func(value string) bool { return foreignValue(value, cred.Placeholder) }
	for name, values := range header {
		if checked[headerAlias(name)] && slices.ContainsFunc(values, isForeign) {
			return true
		}
	}
	return false
}

// foreignValue reports whether value is anything but placeholder, its scheme aside.
func foreignValue(value, placeholder string) bool {
	isEmpty := value == "" || strings.EqualFold(value, "Bearer")
	if isEmpty || value == placeholder {
		return false
	}

	scheme, credential, _ := strings.Cut(value, " ")
	isScheme := validHeaderName(scheme) && !keySized(scheme)
	if isScheme && strings.TrimSpace(credential) == placeholder {
		return false
	}

	return !basicHolds(value, placeholder)
}

// basicHolds reports whether value is a Basic credential with placeholder as its key.
func basicHolds(value, placeholder string) bool {
	encoded, ok := basicCredential(value)
	if !ok {
		return false
	}

	decoded, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return false
	}

	username, password, _ := strings.Cut(string(decoded), ":")
	if username == placeholder {
		return !keySized(password)
	}
	return password == placeholder
}

// keySized reports whether value is long enough to be a key of its own.
func keySized(value string) bool {
	return len(value) >= minPlaceholderLen
}
