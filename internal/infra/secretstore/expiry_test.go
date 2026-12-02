package secretstore

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestEntry_ExpiryNotice(t *testing.T) {
	expires := time.Date(2027, 3, 10, 0, 0, 0, 0, time.UTC)

	for _, tc := range []struct {
		name    string
		expires time.Time
		now     time.Time
		want    string
	}{
		{
			name: "says nothing without an expiry date",
			now:  expires,
		},
		{
			name:    "says nothing more than a week ahead",
			expires: expires,
			now:     expires.AddDate(0, 0, -8),
		},
		{
			name:    "warns within a week",
			expires: expires,
			now:     expires.AddDate(0, 0, -3),
			want:    "secret github expires on 2027-03-10; replace it with: agentic secret set github",
		},
		{
			name:    "still valid on its expiry date",
			expires: expires,
			now:     expires.Add(23 * time.Hour),
			want:    "secret github expires on 2027-03-10; replace it with: agentic secret set github",
		},
		{
			name:    "warns after expiry",
			expires: expires,
			now:     expires.AddDate(0, 0, 1),
			want:    "secret github expired on 2027-03-10; replace it with: agentic secret set github",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			entry := Entry{Name: "github", Expires: tc.expires}

			// Act
			notice := entry.ExpiryNotice(tc.now)

			// Assert
			assert.Equal(t, tc.want, notice)
		})
	}
}
