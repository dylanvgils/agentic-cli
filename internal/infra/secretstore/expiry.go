package secretstore

import "time"

// expiryWarning is how long before its expiry date a secret starts to warn.
const expiryWarning = 7 * 24 * time.Hour

// ExpiryNotice returns a warning when e has expired or expires within a week of now, empty otherwise.
func (e Entry) ExpiryNotice(now time.Time) string {
	if e.Expires.IsZero() {
		return ""
	}

	date := e.Expires.Format(time.DateOnly)
	dayAfter := e.Expires.AddDate(0, 0, 1)
	warnBy := now.Add(expiryWarning)
	switch {
	case !now.Before(dayAfter):
		return "secret " + e.Name + " expired on " + date + "; replace it with: agentic secret set " + e.Name
	case warnBy.After(e.Expires):
		return "secret " + e.Name + " expires on " + date + "; replace it with: agentic secret set " + e.Name
	default:
		return ""
	}
}
