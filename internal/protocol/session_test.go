package protocol

import (
	"testing"

	"github.com/ignoxx/spaceminer/internal/session"
	spaceminerpb "github.com/ignoxx/spaceminer/proto/spaceminer/v1"
)

func TestProtocolRoundTrip(t *testing.T) {
	helloBytes, err := MarshalClientHello(CurrentCompatibilityVersion)
	if err != nil {
		t.Fatal(err)
	}
	hello, err := UnmarshalClient(helloBytes)
	if err != nil {
		t.Fatal(err)
	}
	if hello.CompatibilityVersion != CurrentCompatibilityVersion {
		t.Fatalf("compatibility version = %d", hello.CompatibilityVersion)
	}

	want := session.InitialState{
		Identity: session.Identity{AccountID: "dev:miner", SessionID: "dev:miner:1", DisplayName: "miner"},
		Content:  session.PublicContent{Version: "content-7", Ships: []session.ShipDefinition{{ID: "starter", Name: "Starter Ship"}}},
		World:    session.WorldSnapshot{UniverseID: "shared-universe", PlayerShipID: "ship:dev:miner", X: 12, Y: -8},
	}
	messages, err := MarshalInitialState(want)
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != 4 {
		t.Fatalf("message count = %d, want 4", len(messages))
	}
	for i, data := range messages {
		envelope, err := UnmarshalServer(data)
		if err != nil {
			t.Fatalf("message %d: %v", i, err)
		}
		switch i {
		case 0:
			if got := envelope.GetAuthenticated().GetAccountId(); got != want.Identity.AccountID {
				t.Fatalf("account = %q", got)
			}
		case 1:
			if got := envelope.GetPublicContent().GetShips()[0].GetId(); got != want.Content.Ships[0].ID {
				t.Fatalf("ship = %q", got)
			}
		case 2:
			if got := envelope.GetWorld().GetX(); got != want.World.X {
				t.Fatalf("x = %d", got)
			}
		case 3:
			if _, ok := envelope.Payload.(*spaceminerpb.ServerEnvelope_InputEnabled); !ok {
				t.Fatalf("last payload = %T", envelope.Payload)
			}
		}
	}
}
