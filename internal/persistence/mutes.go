package persistence

import "time"

type Mute struct {
	AccountID, DisplayName, MutedBy string
	ExpiresAt                       time.Time
}
