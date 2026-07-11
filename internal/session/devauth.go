package session

import (
	"fmt"
	"strings"
)

const DefaultLocalIdentity = "local-player"

func AuthenticateDevelopment(localIdentity string, sequence uint64) (Identity, error) {
	localIdentity = strings.TrimSpace(localIdentity)
	if localIdentity == "" {
		return Identity{}, fmt.Errorf("development identity must not be empty")
	}
	return Identity{
		AccountID:   "dev:" + localIdentity,
		SessionID:   fmt.Sprintf("dev:%s:%d", localIdentity, sequence),
		DisplayName: localIdentity,
	}, nil
}
