package server

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/anthdm/hollywood/actor"
	"github.com/ignoxx/spaceminer/internal/persistence"
	"github.com/ignoxx/spaceminer/internal/protocol"
	"github.com/ignoxx/spaceminer/internal/session"
)

const chatHistoryLimit = 100

type ChatConfig struct {
	MaxMessageLength        int
	RateLimitCount          int
	RateLimitWindow         time.Duration
	AdministratorAccountIDs []string
}

func defaultChatConfig() ChatConfig {
	return ChatConfig{MaxMessageLength: 500, RateLimitCount: 5, RateLimitWindow: 10 * time.Second}
}
func (c ChatConfig) validate() error {
	if c.MaxMessageLength <= 0 {
		return fmt.Errorf("chat maximum message length must be positive")
	}
	if c.RateLimitCount <= 0 || c.RateLimitWindow <= 0 {
		return fmt.Errorf("chat rate limit count and window must be positive")
	}
	return nil
}

type joinChat struct {
	identity session.Identity
	session  *actor.PID
}
type chatJoined struct {
	history       []protocol.ChatMessage
	administrator bool
}
type leaveChat struct{ session *actor.PID }
type publishChat struct {
	session *actor.PID
	text    string
	at      time.Time
}
type muteChatAccount struct {
	session   *actor.PID
	accountID string
	duration  time.Duration
	at        time.Time
}
type listChatMutes struct {
	session *actor.PID
	at      time.Time
}
type unmuteChatAccount struct {
	session   *actor.PID
	accountID string
	at        time.Time
}
type ChatMessageUpdate struct{ Message protocol.ChatMessage }
type ChatRejected struct{ Reason string }
type ActiveMutesUpdate struct{ Mutes []protocol.ActiveMute }

type chatParticipant struct {
	identity session.Identity
	session  *actor.PID
}
type chatActor struct {
	config            ChatConfig
	persistence       *actor.PID
	participants      map[string]chatParticipant
	history           []protocol.ChatMessage
	nextID            uint64
	mutes             map[string]persistence.Mute
	admins            map[string]struct{}
	rate              map[string][]time.Time
	known             map[string]string
	pendingModeration map[string]*actor.PID
}

func newChatActor(config ChatConfig, persistenceActor *actor.PID) actor.Producer {
	return func() actor.Receiver {
		admins := make(map[string]struct{}, len(config.AdministratorAccountIDs))
		for _, id := range config.AdministratorAccountIDs {
			if id = strings.TrimSpace(id); id != "" {
				admins[id] = struct{}{}
			}
		}
		return &chatActor{config: config, persistence: persistenceActor, participants: make(map[string]chatParticipant), mutes: make(map[string]persistence.Mute), admins: admins, rate: make(map[string][]time.Time), known: make(map[string]string), pendingModeration: make(map[string]*actor.PID)}
	}
}
func (a *chatActor) Receive(ctx *actor.Context) {
	switch m := ctx.Message().(type) {
	case actor.Started:
		ctx.Send(a.persistence, loadChatMutes{replyTo: ctx.PID()})
	case chatMutesLoaded:
		if m.err != nil {
			panic(m.err)
		}
		for _, mute := range m.mutes {
			a.mutes[mute.AccountID] = mute
			a.known[mute.AccountID] = mute.DisplayName
		}
	case joinChat:
		a.participants[m.identity.SessionID] = chatParticipant{identity: m.identity, session: m.session}
		a.known[m.identity.AccountID] = m.identity.DisplayName
		_, administrator := a.admins[m.identity.AccountID]
		ctx.Send(m.session, chatJoined{history: append([]protocol.ChatMessage(nil), a.history...), administrator: administrator})
	case leaveChat:
		for id, p := range a.participants {
			if p.session == m.session {
				delete(a.participants, id)
				break
			}
		}
		a.prune(time.Now())
	case publishChat:
		a.publish(ctx, m)
	case muteChatAccount:
		a.mute(ctx, m)
	case listChatMutes:
		a.list(ctx, m)
	case unmuteChatAccount:
		a.unmute(ctx, m)
	case chatMuteStored:
		requester := a.pendingModeration[m.mute.AccountID]
		delete(a.pendingModeration, m.mute.AccountID)
		if m.err != nil {
			a.reject(ctx, requester, "could not persist mute")
		} else {
			a.mutes[m.mute.AccountID] = m.mute
		}
	case chatMuteRemoved:
		requester := a.pendingModeration[m.accountID]
		delete(a.pendingModeration, m.accountID)
		if m.err != nil {
			a.reject(ctx, requester, "could not persist unmute")
		} else {
			delete(a.mutes, m.accountID)
		}
	}
}
func (a *chatActor) prune(now time.Time) {
	known := make(map[string]string)
	for _, p := range a.participants {
		known[p.identity.AccountID] = p.identity.DisplayName
	}
	for _, m := range a.history {
		known[m.AccountID] = m.DisplayName
	}
	for id, m := range a.mutes {
		if m.ExpiresAt.After(now) {
			known[id] = m.DisplayName
		}
	}
	a.known = known
	for id, times := range a.rate {
		recent := times[:0]
		for _, at := range times {
			if at.After(now.Add(-a.config.RateLimitWindow)) {
				recent = append(recent, at)
			}
		}
		if len(recent) == 0 {
			delete(a.rate, id)
		} else {
			a.rate[id] = recent
		}
	}
}
func (a *chatActor) participant(pid *actor.PID) (chatParticipant, bool) {
	for _, p := range a.participants {
		if p.session == pid {
			return p, true
		}
	}
	return chatParticipant{}, false
}
func (a *chatActor) reject(ctx *actor.Context, pid *actor.PID, reason string) {
	ctx.Send(pid, ChatRejected{Reason: reason})
}
func (a *chatActor) publish(ctx *actor.Context, m publishChat) {
	p, ok := a.participant(m.session)
	if !ok {
		return
	}
	text := strings.TrimSpace(m.text)
	if text == "" {
		a.reject(ctx, m.session, "chat message must not be empty")
		return
	}
	if len([]rune(text)) > a.config.MaxMessageLength {
		a.reject(ctx, m.session, "chat message is too long")
		return
	}
	if mute, muted := a.mutes[p.identity.AccountID]; muted {
		if mute.ExpiresAt.After(m.at) {
			a.reject(ctx, m.session, "account is muted")
			return
		}
		delete(a.mutes, p.identity.AccountID)
		ctx.Send(a.persistence, removeChatMute{accountID: p.identity.AccountID, replyTo: ctx.PID()})
	}
	cutoff := m.at.Add(-a.config.RateLimitWindow)
	recent := a.rate[p.identity.AccountID][:0]
	for _, at := range a.rate[p.identity.AccountID] {
		if at.After(cutoff) {
			recent = append(recent, at)
		}
	}
	if len(recent) >= a.config.RateLimitCount {
		a.rate[p.identity.AccountID] = recent
		a.reject(ctx, m.session, "chat rate limit exceeded")
		return
	}
	a.rate[p.identity.AccountID] = append(recent, m.at)
	a.nextID++
	message := protocol.ChatMessage{ID: a.nextID, Timestamp: m.at, DisplayName: p.identity.DisplayName, AccountID: p.identity.AccountID, Text: text}
	a.history = append(a.history, message)
	if len(a.history) > chatHistoryLimit {
		a.history = a.history[len(a.history)-chatHistoryLimit:]
	}
	for _, recipient := range a.participants {
		ctx.Send(recipient.session, ChatMessageUpdate{Message: message})
	}
}
func (a *chatActor) authorized(pid *actor.PID) (chatParticipant, bool) {
	p, ok := a.participant(pid)
	if !ok {
		return p, false
	}
	_, ok = a.admins[p.identity.AccountID]
	return p, ok
}
func (a *chatActor) mute(ctx *actor.Context, m muteChatAccount) {
	admin, ok := a.authorized(m.session)
	if !ok {
		a.reject(ctx, m.session, "administrator authorization required")
		return
	}
	if m.duration <= 0 {
		a.reject(ctx, m.session, "mute duration must be positive")
		return
	}
	targetName, known := a.known[m.accountID]
	if !known {
		a.reject(ctx, m.session, "mute target is not a known chat identity")
		return
	}
	mute := persistence.Mute{AccountID: m.accountID, DisplayName: targetName, MutedBy: admin.identity.AccountID, ExpiresAt: m.at.Add(m.duration)}
	ctx.Send(a.persistence, storeChatMute{mute: mute, replyTo: ctx.PID()})
	a.pendingModeration[m.accountID] = m.session
}
func (a *chatActor) list(ctx *actor.Context, m listChatMutes) {
	if _, ok := a.authorized(m.session); !ok {
		a.reject(ctx, m.session, "administrator authorization required")
		return
	}
	values := make([]protocol.ActiveMute, 0, len(a.mutes))
	for id, mute := range a.mutes {
		if !mute.ExpiresAt.After(m.at) {
			delete(a.mutes, id)
			ctx.Send(a.persistence, removeChatMute{accountID: id, replyTo: ctx.PID()})
			continue
		}
		values = append(values, protocol.ActiveMute{AccountID: id, DisplayName: mute.DisplayName, ExpiresAt: mute.ExpiresAt})
	}
	sort.Slice(values, func(i, j int) bool { return values[i].AccountID < values[j].AccountID })
	ctx.Send(m.session, ActiveMutesUpdate{Mutes: values})
}
func (a *chatActor) unmute(ctx *actor.Context, m unmuteChatAccount) {
	if _, ok := a.authorized(m.session); !ok {
		a.reject(ctx, m.session, "administrator authorization required")
		return
	}
	ctx.Send(a.persistence, removeChatMute{accountID: m.accountID, replyTo: ctx.PID()})
	a.pendingModeration[m.accountID] = m.session
}
