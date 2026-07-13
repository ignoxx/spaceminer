package server

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/anthdm/hollywood/actor"
	"github.com/ignoxx/spaceminer/internal/persistence"
	"github.com/ignoxx/spaceminer/internal/session"
)

type chatProbe struct {
	joined   chan chatJoined
	messages chan ChatMessageUpdate
	rejected chan ChatRejected
	mutes    chan ActiveMutesUpdate
}

func (p *chatProbe) Receive(ctx *actor.Context) {
	switch m := ctx.Message().(type) {
	case chatJoined:
		p.joined <- m
	case ChatMessageUpdate:
		p.messages <- m
	case ChatRejected:
		p.rejected <- m
	case ActiveMutesUpdate:
		p.mutes <- m
	}
}
func spawnChatProbe(t *testing.T, engine *actor.Engine, name string) (*actor.PID, *chatProbe) {
	t.Helper()
	p := &chatProbe{make(chan chatJoined, 2), make(chan ChatMessageUpdate, 256), make(chan ChatRejected, 16), make(chan ActiveMutesUpdate, 4)}
	return engine.Spawn(func() actor.Receiver { return p }, "probe", actor.WithID(name)), p
}
func receive[T any](t *testing.T, ch <-chan T) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(time.Second):
		var zero T
		t.Fatal("timed out waiting for actor message")
		return zero
	}
}
func startChatTest(t *testing.T, c ChatConfig, repo persistence.Repository) (*actor.Engine, *actor.PID) {
	t.Helper()
	engine, err := actor.NewEngine(actor.NewEngineConfig())
	if err != nil {
		t.Fatal(err)
	}
	persist := engine.Spawn(newPersistenceActor(repo, slog.Default()), "persistence", actor.WithID("chat-test"))
	pid := engine.Spawn(newChatActor(c, persist), "chat", actor.WithID("test"))
	t.Cleanup(func() { <-engine.Poison(pid).Done() })
	return engine, pid
}
func joinChatTest(t *testing.T, engine *actor.Engine, chat *actor.PID, name, account string) (*actor.PID, *chatProbe, chatJoined) {
	t.Helper()
	pid, p := spawnChatProbe(t, engine, name)
	engine.Send(chat, joinChat{identity: session.Identity{SessionID: name, AccountID: account, DisplayName: name}, session: pid})
	joined := receive(t, p.joined)
	return pid, p, joined
}

func TestChatOrdersGloballyAndJoinGetsOnlyLastHundredBeforeLive(t *testing.T) {
	c := defaultChatConfig()
	c.RateLimitCount = 200
	engine, chat := startChatTest(t, c, persistence.NewMemoryRepository())
	first, fp, _ := joinChatTest(t, engine, chat, "first", "account:first")
	base := time.Unix(100, 0)
	for i := 0; i < 105; i++ {
		engine.Send(chat, publishChat{session: first, text: "message", at: base.Add(time.Duration(i) * time.Millisecond)})
		got := receive(t, fp.messages).Message
		if got.ID != uint64(i+1) || got.Timestamp != base.Add(time.Duration(i)*time.Millisecond) {
			t.Fatalf("message %d = %+v", i, got)
		}
	}
	_, _, joined := joinChatTest(t, engine, chat, "second", "account:second")
	if len(joined.history) != 100 || joined.history[0].ID != 6 || joined.history[99].ID != 105 {
		t.Fatalf("history len/ids=%d/%d/%d", len(joined.history), joined.history[0].ID, joined.history[len(joined.history)-1].ID)
	}
}

func TestChatRateLengthMutePersistenceAndServerAuthorization(t *testing.T) {
	repo := persistence.NewMemoryRepository()
	c := defaultChatConfig()
	c.MaxMessageLength = 4
	c.RateLimitCount = 1
	c.RateLimitWindow = time.Minute
	c.AdministratorAccountIDs = []string{"admin"}
	engine, chat := startChatTest(t, c, repo)
	admin, ap, adminJoined := joinChatTest(t, engine, chat, "admin-session", "admin")
	player, pp, playerJoined := joinChatTest(t, engine, chat, "player-session", "player")
	if !adminJoined.administrator || playerJoined.administrator {
		t.Fatalf("chat permissions admin=%v player=%v", adminJoined.administrator, playerJoined.administrator)
	}
	now := time.Unix(200, 0)
	engine.Send(chat, publishChat{session: player, text: "12345", at: now})
	if receive(t, pp.rejected).Reason != "chat message is too long" {
		t.Fatal("length rejection not deterministic")
	}
	engine.Send(chat, publishChat{session: player, text: "ok", at: now})
	receive(t, pp.messages)
	receive(t, ap.messages)
	engine.Send(chat, publishChat{session: player, text: "no", at: now.Add(time.Second)})
	if receive(t, pp.rejected).Reason != "chat rate limit exceeded" {
		t.Fatal("rate rejection not deterministic")
	}
	engine.Send(chat, muteChatAccount{session: player, accountID: "admin", duration: time.Hour, at: now})
	if receive(t, pp.rejected).Reason != "administrator authorization required" {
		t.Fatal("modified client gained admin authority")
	}
	engine.Send(chat, muteChatAccount{session: admin, accountID: "player", duration: time.Hour, at: now})
	time.Sleep(10 * time.Millisecond)
	engine.Send(chat, listChatMutes{session: admin, at: now})
	listed := receive(t, ap.mutes)
	if len(listed.Mutes) != 1 || listed.Mutes[0].AccountID != "player" {
		t.Fatalf("mutes=%+v", listed.Mutes)
	}
	engine.Send(chat, publishChat{session: player, text: "ok", at: now.Add(2 * time.Minute)})
	if receive(t, pp.rejected).Reason != "account is muted" {
		t.Fatal("mute did not block publishing")
	}
	engine.Send(chat, unmuteChatAccount{session: admin, accountID: "player", at: now})
	time.Sleep(10 * time.Millisecond)
	engine.Send(chat, publishChat{session: player, text: "ok", at: now.Add(2 * time.Minute)})
	receive(t, pp.messages)
}

func TestChatReloadsMuteAndAppliesItAfterReconnect(t *testing.T) {
	repo := persistence.NewMemoryRepository()
	now := time.Now()
	if err := repo.UpsertMute(context.Background(), persistence.Mute{AccountID: "player", DisplayName: "Pilot", MutedBy: "admin", ExpiresAt: now.Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	c := defaultChatConfig()
	engine, chat := startChatTest(t, c, repo)
	player, probe, _ := joinChatTest(t, engine, chat, "first-session", "player")
	engine.Send(chat, publishChat{session: player, text: "blocked", at: now})
	if receive(t, probe.rejected).Reason != "account is muted" {
		t.Fatal("restart-loaded mute did not block")
	}
	engine.Send(chat, leaveChat{session: player})
	reconnected, reprobe, _ := joinChatTest(t, engine, chat, "second-session", "player")
	engine.Send(chat, publishChat{session: reconnected, text: "still blocked", at: now.Add(time.Second)})
	if receive(t, reprobe.rejected).Reason != "account is muted" {
		t.Fatal("reconnect bypassed mute")
	}
}

func TestSQLiteMuteSurvivesRepositoryRestart(t *testing.T) {
	path := t.TempDir() + "/chat.db"
	ctx := context.Background()
	first, err := persistence.OpenSQLite(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	expires := time.Now().Add(time.Hour)
	if err = first.UpsertMute(ctx, persistence.Mute{AccountID: "player", DisplayName: "Pilot", MutedBy: "admin", ExpiresAt: expires}); err != nil {
		t.Fatal(err)
	}
	if err = first.Close(); err != nil {
		t.Fatal(err)
	}
	second, err := persistence.OpenSQLite(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	mutes, err := second.ListActiveMutes(ctx, time.Now())
	if err != nil || len(mutes) != 1 || mutes[0].AccountID != "player" {
		t.Fatalf("restart mutes=%+v err=%v", mutes, err)
	}
}
