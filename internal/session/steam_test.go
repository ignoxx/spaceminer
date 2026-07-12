package session

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSteamProviderVerifiesTicketAndBuildsStableAccount(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-WebAPI-Key") != "server-secret" {
			t.Errorf("publisher key header missing")
		}
		switch r.URL.Path {
		case "/ISteamUserAuth/AuthenticateUserTicket/v1/":
			if r.URL.Query().Get("appid") != "480" || r.URL.Query().Get("ticket") != "deadbeef" {
				t.Errorf("auth query = %v", r.URL.Query())
			}
			_, _ = w.Write([]byte(`{"response":{"params":{"result":"OK","steamid":"76561198000000001"}}}`))
		case "/ISteamUser/GetPlayerSummaries/v2/":
			_, _ = w.Write([]byte(`{"response":{"players":[{"personaname":"Prospector"}]}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	provider := &SteamProvider{AppID: 480, PublisherKey: "server-secret", BaseURL: server.URL, HTTPClient: server.Client()}
	first, err := provider.Authenticate(context.Background(), Credentials{SteamWebAPITicket: []byte{0xde, 0xad, 0xbe, 0xef}}, 4)
	if err != nil {
		t.Fatal(err)
	}
	second, err := provider.Authenticate(context.Background(), Credentials{SteamWebAPITicket: []byte{0xde, 0xad, 0xbe, 0xef}}, 5)
	if err != nil {
		t.Fatal(err)
	}
	if first.AccountID != "steam:76561198000000001" || second.AccountID != first.AccountID || first.DisplayName != "Prospector" || first.SessionID == second.SessionID {
		t.Fatalf("identities = %+v %+v", first, second)
	}
}

func TestSteamProviderUsesNeutralPersonaFallback(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "AuthenticateUserTicket") {
			_, _ = w.Write([]byte(`{"response":{"params":{"result":"OK","steamid":"76561198000000002"}}}`))
			return
		}
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
	}))
	defer server.Close()
	provider := &SteamProvider{AppID: 480, PublisherKey: "secret", BaseURL: server.URL, HTTPClient: server.Client()}
	identity, err := provider.Authenticate(context.Background(), Credentials{SteamWebAPITicket: []byte{1}}, 1)
	if err != nil {
		t.Fatal(err)
	}
	if identity.DisplayName != "Steam player 000002" {
		t.Fatalf("fallback = %q", identity.DisplayName)
	}
}

func TestSteamProviderRejectsInvalidTicket(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"response":{"error":{"errorcode":101,"errordesc":"Invalid ticket"}}}`))
	}))
	defer server.Close()
	provider := &SteamProvider{AppID: 480, PublisherKey: "secret", BaseURL: server.URL, HTTPClient: server.Client()}
	if _, err := provider.Authenticate(context.Background(), Credentials{SteamWebAPITicket: []byte{1}}, 1); err == nil {
		t.Fatal("invalid ticket was accepted")
	}
}
