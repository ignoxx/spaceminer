package session

import "testing"

func TestAuthenticateDevelopment(t *testing.T) {
	identity, err := AuthenticateDevelopment("  miner  ", 7)
	if err != nil {
		t.Fatal(err)
	}
	if identity.AccountID != "dev:miner" || identity.SessionID != "dev:miner:7" || identity.DisplayName != "miner" {
		t.Fatalf("identity = %+v", identity)
	}
}

func TestAuthenticateDevelopmentRejectsEmptyIdentity(t *testing.T) {
	for _, identity := range []string{"", "   \t\n"} {
		if _, err := AuthenticateDevelopment(identity, 1); err == nil {
			t.Fatalf("AuthenticateDevelopment(%q) unexpectedly succeeded", identity)
		}
	}
}
