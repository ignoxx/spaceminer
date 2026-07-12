package session

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const defaultSteamWebAPIBaseURL = "https://partner.steam-api.com"
const maxSteamWebAPIResponseBytes = 1 << 20

// SteamProvider validates Web API tickets and fetches persona names exclusively
// from the trusted server. PublisherKey must never be supplied to a client.
type SteamProvider struct {
	AppID        uint32
	PublisherKey string
	Identity     string
	HTTPClient   *http.Client
	baseURL      string
	mu           sync.RWMutex
	personas     map[string]string
}

func (p *SteamProvider) Validate() error {
	if p == nil || p.AppID == 0 {
		return fmt.Errorf("Steam application ID must be positive")
	}
	if strings.TrimSpace(p.PublisherKey) == "" {
		return fmt.Errorf("STEAM_WEB_API_PUBLISHER_KEY must be set for Steam authentication")
	}
	if strings.TrimSpace(p.Identity) == "" {
		return fmt.Errorf("Steam Web API identity must not be empty")
	}
	if len(p.Identity) > 128 {
		return fmt.Errorf("Steam Web API identity must not exceed 128 bytes")
	}
	return nil
}

func (p *SteamProvider) Authenticate(ctx context.Context, credentials Credentials, sequence uint64) (Identity, error) {
	if err := p.Validate(); err != nil {
		return Identity{}, err
	}
	if strings.TrimSpace(credentials.DevelopmentIdentity) != "" || len(credentials.SteamWebAPITicket) == 0 {
		return Identity{}, fmt.Errorf("Steam Web API ticket required")
	}
	if p.AppID == 0 || strings.TrimSpace(p.PublisherKey) == "" {
		return Identity{}, fmt.Errorf("Steam authentication is not configured")
	}
	steamID, err := p.authenticateTicket(ctx, credentials.SteamWebAPITicket)
	if err != nil {
		return Identity{}, err
	}
	name := p.cachedPersona(steamID)
	if fetched, fetchErr := p.fetchPersona(ctx, steamID); fetchErr == nil && fetched != "" {
		name = fetched
		p.cachePersona(steamID, name)
	}
	if name == "" {
		name = NeutralSteamName(steamID)
	}
	return Identity{AccountID: "steam:" + steamID, SessionID: fmt.Sprintf("steam:%s:%d", steamID, sequence), DisplayName: name}, nil
}

func (p *SteamProvider) authenticateTicket(ctx context.Context, ticket []byte) (string, error) {
	values := url.Values{"appid": {strconv.FormatUint(uint64(p.AppID), 10)}, "identity": {p.Identity}, "ticket": {hex.EncodeToString(ticket)}}
	var response struct {
		Response struct {
			Params struct {
				Result  string `json:"result"`
				SteamID string `json:"steamid"`
			} `json:"params"`
			Error *struct {
				ErrorCode int    `json:"errorcode"`
				ErrorDesc string `json:"errordesc"`
			} `json:"error"`
		} `json:"response"`
	}
	if err := p.get(ctx, "/ISteamUserAuth/AuthenticateUserTicket/v1/?"+values.Encode(), &response); err != nil {
		return "", fmt.Errorf("validate Steam ticket: %w", err)
	}
	if response.Response.Error != nil {
		return "", fmt.Errorf("validate Steam ticket: %s", response.Response.Error.ErrorDesc)
	}
	if response.Response.Params.Result != "OK" || response.Response.Params.SteamID == "" {
		return "", fmt.Errorf("Steam ticket was not accepted")
	}
	return response.Response.Params.SteamID, nil
}

func (p *SteamProvider) fetchPersona(ctx context.Context, steamID string) (string, error) {
	values := url.Values{"steamids": {steamID}}
	var response struct {
		Response struct {
			Players []struct {
				PersonaName string `json:"personaname"`
			} `json:"players"`
		} `json:"response"`
	}
	if err := p.get(ctx, "/ISteamUser/GetPlayerSummaries/v2/?"+values.Encode(), &response); err != nil {
		return "", err
	}
	if len(response.Response.Players) == 0 {
		return "", fmt.Errorf("Steam persona was not found")
	}
	return strings.TrimSpace(response.Response.Players[0].PersonaName), nil
}

func (p *SteamProvider) get(ctx context.Context, path string, target any) error {
	base := strings.TrimRight(p.baseURL, "/")
	if base == "" {
		base = defaultSteamWebAPIBaseURL
	}
	parsedBase, err := url.Parse(base)
	if err != nil {
		return fmt.Errorf("invalid Steam Web API endpoint: %w", err)
	}
	if p.baseURL == "" && (parsedBase.Scheme != "https" || parsedBase.Host != "partner.steam-api.com" || parsedBase.Path != "") {
		return fmt.Errorf("invalid production Steam Web API endpoint")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("X-WebAPI-Key", p.PublisherKey)
	client := p.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	} else {
		copy := *client
		client = &copy
		if client.Timeout == 0 {
			client.Timeout = 10 * time.Second
		}
	}
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, err := client.Do(req)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("Steam Web API returned %s", response.Status)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, maxSteamWebAPIResponseBytes+1))
	if err != nil {
		return fmt.Errorf("read Steam Web API response: %w", err)
	}
	if len(body) > maxSteamWebAPIResponseBytes {
		return fmt.Errorf("Steam Web API response exceeds %d bytes", maxSteamWebAPIResponseBytes)
	}
	if err := json.Unmarshal(body, target); err != nil {
		return fmt.Errorf("decode Steam Web API response: %w", err)
	}
	return nil
}

func (p *SteamProvider) cachedPersona(id string) string {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.personas[id]
}
func (p *SteamProvider) cachePersona(id, name string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.personas == nil {
		p.personas = make(map[string]string)
	}
	p.personas[id] = name
}
