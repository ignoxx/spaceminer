package server

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	gamecontent "github.com/ignoxx/spaceminer/internal/content"
	"github.com/ignoxx/spaceminer/internal/exploration"
	"github.com/ignoxx/spaceminer/internal/interest"
	"github.com/ignoxx/spaceminer/internal/mining"
	"github.com/ignoxx/spaceminer/internal/movement"
	"github.com/ignoxx/spaceminer/internal/persistence"
	"github.com/ignoxx/spaceminer/internal/progression"
	"github.com/ignoxx/spaceminer/internal/protocol"
	"github.com/ignoxx/spaceminer/internal/session"

	"github.com/anthdm/hollywood/actor"
)

func TestApplicationLifecycle(t *testing.T) {
	app := New()
	if err := app.Start(); err != nil {
		t.Fatalf("Start() error = %v", err)
	}

	select {
	case <-app.Ready():
	case <-time.After(time.Second):
		t.Fatal("WorldActor did not become ready")
	}
	app.mu.Lock()
	engine := app.engine
	app.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := app.Close(ctx); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	select {
	case <-app.Stopped():
	case <-time.After(time.Second):
		t.Fatal("WorldActor did not report a clean stop")
	}
	if pid := engine.Registry.GetPID("world", "root"); pid != nil {
		t.Fatalf("WorldActor remained registered after shutdown: %v", pid)
	}
	if pid := engine.Registry.GetPID("sessions", "root"); pid != nil {
		t.Fatalf("session supervisor remained registered after shutdown: %v", pid)
	}

	if err := app.Close(ctx); err != nil {
		t.Fatalf("second Close() error = %v", err)
	}
}

func TestSafeLogoutEligibilityConditions(t *testing.T) {
	tests := []struct {
		name       string
		state      movement.State
		player     *mining.Player
		radiation  float64
		resistance float64
		want       string
	}{
		{name: "safe", player: &mining.Player{}, radiation: 10, resistance: 10},
		{name: "moving", state: movement.State{Speed: 1}, player: &mining.Player{}, want: "ship must be stationary"},
		{name: "mining intent", player: &mining.Player{MiningIntent: true}, want: "ship must not be mining"},
		{name: "actively mining", player: &mining.Player{MiningActive: true}, want: "ship must not be mining"},
		{name: "radiation", player: &mining.Player{}, radiation: 11, resistance: 10, want: "ship is taking radiation damage"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := safeLogoutReason(tt.state, tt.player, tt.radiation, tt.resistance); got != tt.want {
				t.Fatalf("reason = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRadiationHullHonorsSafeZoneAndResistanceBoundary(t *testing.T) {
	for _, test := range []struct {
		name                  string
		radiation, resistance float64
		safe                  bool
		want                  float64
	}{
		{name: "safe zone overrides harmful biome", radiation: 3, safe: true, want: 100},
		{name: "equal resistance is safe", radiation: 3, resistance: 3, want: 100},
		{name: "higher resistance is safe", radiation: 3, resistance: 4, want: 100},
		{name: "insufficient resistance damages", radiation: 3, resistance: 2, want: 95},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := radiationHull(100, test.radiation, test.resistance, 5, test.safe, 1); got != test.want {
				t.Fatalf("hull = %v, want %v", got, test.want)
			}
		})
	}
}

func TestProgressionNotificationsAreAuthoritativeDistinctAndIdempotent(t *testing.T) {
	before := persistence.Account{Discoveries: map[string]struct{}{}, Achievements: map[string]struct{}{}, Titles: map[string]struct{}{}}
	after := before.Clone()
	after.Discoveries["ferrite"] = struct{}{}
	after.Achievements["collector"] = struct{}{}
	after.Titles["Prospector"] = struct{}{}
	content := gamecontent.Public{Achievements: []gamecontent.Achievement{{ID: "collector", Name: "Collector", Condition: "discoveries", Title: "Prospector"}}, Ships: []gamecontent.Ship{{ID: "scout", Name: "Scout", RequiredAchievementID: "collector"}}}
	events := progressionNotificationUpdates(before, after, []string{"collector"}, content)
	if len(events) != 5 {
		t.Fatalf("events=%+v", events)
	}
	if repeated := progressionNotificationUpdates(after, after, nil, content); len(repeated) != 0 {
		t.Fatalf("repeated=%+v", repeated)
	}
}

func TestRadiationElapsedIsDelayedTickAndFrameRateIndependent(t *testing.T) {
	start := time.Unix(100, 0)
	if got := boundedSimulationElapsed(start, start.Add(350*time.Millisecond)); got != 350*time.Millisecond {
		t.Fatalf("delayed tick elapsed = %v", got)
	}
	if got := boundedSimulationElapsed(start.Add(350*time.Millisecond), start.Add(350*time.Millisecond)); got != 0 {
		t.Fatalf("backlog tick elapsed = %v, want zero", got)
	}
	if got := boundedSimulationElapsed(start, start.Add(time.Hour)); got != maxSimulationStep {
		t.Fatalf("long pause elapsed = %v, want cap %v", got, maxSimulationStep)
	}

	stepped := 100.0
	previous := start
	for frame := 1; frame <= 10; frame++ {
		now := start.Add(time.Duration(frame) * 100 * time.Millisecond)
		stepped = radiationHull(stepped, 2, 1, 5, false, boundedSimulationElapsed(previous, now).Seconds())
		previous = now
	}
	single := radiationHull(100, 2, 1, 5, false, boundedSimulationElapsed(start, start.Add(time.Second)).Seconds())
	if stepped != single || single != 95 {
		t.Fatalf("frame-rate-dependent damage: stepped=%v single=%v", stepped, single)
	}
}

func TestInsuranceModesRecoverAndConsumeExactly(t *testing.T) {
	for _, test := range []struct {
		name, mode                      string
		insured                         bool
		wantRecovered, wantStillInsured bool
	}{
		{name: "unlimited renews", mode: "unlimited", wantRecovered: true, wantStillInsured: true},
		{name: "included protection is consumed", mode: "one_time_included", insured: true, wantRecovered: true},
		{name: "consumed included protection does not recover", mode: "one_time_included"},
		{name: "never insurable is lost", mode: "never", insured: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			recovered, stillInsured := insuranceOutcome(test.mode, test.insured)
			if recovered != test.wantRecovered || stillInsured != test.wantStillInsured {
				t.Fatalf("outcome = (%v,%v), want (%v,%v)", recovered, stillInsured, test.wantRecovered, test.wantStillInsured)
			}
		})
	}
}

func TestInsuranceSettlementUsesCurrentWorldCredits(t *testing.T) {
	account := persistence.Account{Credits: 145, Ships: map[string]persistence.Ship{"scout": {Usable: true}}}
	if err := applyInsuranceToAccount(&account, "scout", 40); err != nil {
		t.Fatal(err)
	}
	if account.Credits != 105 || !account.Ships["scout"].Insured {
		t.Fatalf("settled account = %+v", account)
	}
}

func TestInsuranceAppliesAuthoritativelyBeforePersistenceConfirms(t *testing.T) {
	snapshot, err := gamecontent.Load(resolveDevelopmentPath("content/src"), resolveDevelopmentPath("content/assets"))
	if err != nil {
		t.Fatal(err)
	}
	base := persistence.NewMemoryRepository()
	ctx := context.Background()
	accountID := "dev:insurance-race"
	if _, err := base.ApplySale(ctx, persistence.Sale{OperationID: "insurance-race-fund", AccountID: accountID, CreditsEarned: 10000}); err != nil {
		t.Fatal(err)
	}
	account, err := base.LoadAccount(ctx, accountID)
	if err != nil {
		t.Fatal(err)
	}
	account.SelectedShipID = "horizon_survey"
	account.Ships[account.SelectedShipID] = persistence.Ship{Usable: true, Discoveries: map[string]struct{}{}}
	if err := base.SaveAccountFacts(ctx, account); err != nil {
		t.Fatal(err)
	}
	repository := &blockingInsuranceRepository{Repository: base, started: make(chan struct{}), release: make(chan struct{})}
	t.Cleanup(func() { repository.releaseOnce.Do(func() { close(repository.release) }) })
	app, err := NewWithRepository(DefaultConfig(), snapshot, repository, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	startTestApplication(t, app)
	probe := connectWorldProbe(t, app, "insurance-race", "insurance-race")
	app.engine.Send(app.world, buyInsurance{sessionID: probe.entered.state.Identity.SessionID, shipID: account.SelectedShipID})
	select {
	case <-repository.started:
	case <-time.After(time.Second):
		t.Fatal("insurance persistence did not begin")
	}
	app.engine.Send(app.world, moveTo{sessionID: probe.entered.state.Identity.SessionID, destination: movement.Point{X: 7000}, at: time.Now()})
	state := inspectExpeditionState(t, app, accountID, true)
	if state.Account.Credits >= account.Credits || !state.Account.Ships[account.SelectedShipID].Insured {
		t.Fatalf("authoritative insurance was not applied before persistence confirmation: %+v", state.Account)
	}
	repository.releaseOnce.Do(func() { close(repository.release) })
	select {
	case result := <-probe.insurance:
		if !result.Accepted || result.ShipID != account.SelectedShipID {
			t.Fatalf("insurance result = %+v", result)
		}
	case <-time.After(time.Second):
		t.Fatal("insurance confirmation did not arrive")
	}
	state = inspectExpeditionState(t, app, accountID, true)
	cost, ok := snapshot.Ship(account.SelectedShipID)
	if !ok {
		t.Fatal("authored insured ship disappeared")
	}
	wantCredits := account.Credits - gamecontent.InsuranceCost(cost)
	if state.Account.Credits != wantCredits || !state.Account.Ships[account.SelectedShipID].Insured {
		t.Fatalf("confirmed insurance state = %+v, want credits %d and insured ship", state.Account, wantCredits)
	}
}

type blockingInsuranceRepository struct {
	persistence.Repository
	started     chan struct{}
	release     chan struct{}
	once        sync.Once
	releaseOnce sync.Once
}

func (r *blockingInsuranceRepository) ApplyInsurance(ctx context.Context, purchase persistence.InsurancePurchase) (persistence.InsurancePurchaseResult, error) {
	r.once.Do(func() { close(r.started) })
	<-r.release
	return r.Repository.ApplyInsurance(ctx, purchase)
}

func TestAutomaticDeathMarkerUsesStableOrdinalAndPreTeleportPosition(t *testing.T) {
	position := movement.Point{X: -123.4, Y: 987.6}
	got := automaticDeathMarker(7, position)
	if got.ID != "death-7" || got.Label != "Wreck #7" || got.Point != position {
		t.Fatalf("automatic death marker = %+v", got)
	}
}

func TestNoUsableShipSelectsExistingOrGrantsStarterFallback(t *testing.T) {
	app := New()
	world := worldActor{content: app.activator}
	account := persistence.Account{SelectedShipID: "lost", Ships: map[string]persistence.Ship{"lost": {}, "scout": {Usable: true}}}
	world.ensureUsableSelectedShip(&account)
	if account.SelectedShipID != "scout" {
		t.Fatalf("selected ship = %q, want existing usable scout", account.SelectedShipID)
	}
	account.Ships["scout"] = persistence.Ship{}
	world.ensureUsableSelectedShip(&account)
	if account.SelectedShipID != "starter" || !account.Ships["starter"].Usable || !account.Ships["starter"].Insured {
		t.Fatalf("starter fallback = selected %q ship %+v", account.SelectedShipID, account.Ships["starter"])
	}
}

func TestRadiationDestructionRecoversUnlimitedShipOnceAndLosesCargo(t *testing.T) {
	app := startedTestApplication(t)
	probe := connectWorldProbe(t, app, "radiation", "radiation")
	accountID, sessionID := probe.entered.state.Identity.AccountID, probe.entered.state.Identity.SessionID
	shipID := probe.entered.state.World.PlayerShipID
	app.engine.Send(app.world, moveTo{sessionID: sessionID, destination: movement.Point{X: 7000}, at: time.Now().Add(-time.Minute)})
	inspectExpeditionState(t, app, accountID, false)
	app.engine.Send(app.world, setShipCargo{shipID: shipID, items: map[string]uint32{"ferrite": 3}})
	app.engine.Send(app.world, setShipCondition{shipID: shipID, hull: 0.1, energy: 50})
	destroyed := inspectExpeditionState(t, app, accountID, true)
	if destroyed.Account.Statistics.Deaths != 1 || destroyed.Account.Statistics.Expeditions != 1 {
		t.Fatalf("destruction statistics = %+v", destroyed.Account.Statistics)
	}
	starter := destroyed.Account.Ships["starter"]
	if !starter.Usable || !starter.Insured || destroyed.ShipID != "starter" {
		t.Fatalf("unlimited starter recovery = ship %+v selected %q", starter, destroyed.ShipID)
	}
	if destroyed.Energy < destroyed.MaxEnergy*.1 || destroyed.Energy >= destroyed.MaxEnergy {
		t.Fatalf("recovery energy = %v/%v", destroyed.Energy, destroyed.MaxEnergy*.1)
	}
	deathMap := waitForPersonalMap(t, probe.personalMaps, func(value exploration.Map) bool {
		_, exists := value.Markers["death-1"]
		return exists
	})
	deathMarker := deathMap.Markers["death-1"]
	if deathMarker.Label != "Wreck #1" || deathMarker.Point.X <= 0 || deathMarker.Point.X > 7000 || deathMarker.Point.Y != 0 {
		t.Fatalf("automatic death marker = %+v", deathMarker)
	}
	// Hull is set to the recovery percentage and then repairs over time while docked.
	if destroyed.Hull < destroyed.MaxHull*.1 || destroyed.Hull >= destroyed.MaxHull {
		t.Fatalf("recovery hull = %v/%v, want at least recovery percent and less than max", destroyed.Hull, destroyed.MaxHull)
	}
	deadline := time.After(time.Second)
	for {
		select {
		case cargo := <-probe.cargo:
			if cargo.Used == 0 && len(cargo.Items) == 0 {
				goto cargoLost
			}
		case <-deadline:
			t.Fatal("destroyed cargo was not cleared")
		}
	}
cargoLost:
	app.engine.Send(app.world, panicWorldActor{})
	retried := inspectExpeditionState(t, app, accountID, true)
	if retried.Account.Statistics.Deaths != 1 || retried.Account.Statistics.Expeditions != 1 || retried.CargoUsed != 0 {
		t.Fatalf("destruction retried = %+v", retried.Account.Statistics)
	}
	_ = connectWorldProbe(t, app, "radiation-reconnect", "radiation")
	reconnected := inspectExpeditionState(t, app, accountID, true)
	if reconnected.Account.Statistics.Deaths != 1 || !reconnected.Account.Ships["starter"].Insured {
		t.Fatalf("reconnected destruction state = %+v", reconnected.Account)
	}
}

func TestUninsuredShipIsRemovedAndLastShipLossGrantsStarter(t *testing.T) {
	source := copyContentTree(t, resolveDevelopmentPath("content/src"))
	starter, err := os.ReadFile(filepath.Join(source, "public/ships/starter.toml"))
	if err != nil {
		t.Fatal(err)
	}
	scout := strings.Replace(string(starter), `id = "starter"`, `id = "scout"`, 1)
	scout = strings.Replace(scout, `insurance_mode = "unlimited"`, `insurance_mode = "never"`, 1)
	if err := os.WriteFile(filepath.Join(source, "public/ships/scout.toml"), []byte(scout), 0o600); err != nil {
		t.Fatal(err)
	}
	snapshot, err := gamecontent.Load(source, resolveDevelopmentPath("content/assets"))
	if err != nil {
		t.Fatal(err)
	}
	repository := persistence.NewMemoryRepository()
	accountID := "dev:uninsured"
	account := persistence.Account{AccountID: accountID, SelectedShipID: "scout", PersonalMap: exploration.NewMap(), Ships: map[string]persistence.Ship{"scout": {Usable: true}}, Discoveries: map[string]struct{}{}, Achievements: map[string]struct{}{}, Titles: map[string]struct{}{}}
	if err := repository.SaveAccountFacts(context.Background(), account); err != nil {
		t.Fatal(err)
	}
	app, err := NewWithRepository(DefaultConfig(), snapshot, repository, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	startTestApplication(t, app)
	probe := connectWorldProbe(t, app, "uninsured", "uninsured")
	sessionID, shipID := probe.entered.state.Identity.SessionID, probe.entered.state.World.PlayerShipID
	app.engine.Send(app.world, moveTo{sessionID: sessionID, destination: movement.Point{X: 7000}, at: time.Now().Add(-time.Minute)})
	inspectExpeditionState(t, app, accountID, false)
	app.engine.Send(app.world, setShipCondition{shipID: shipID, hull: .1, energy: 50})
	destroyed := inspectExpeditionState(t, app, accountID, true)
	if destroyed.Account.Ships["scout"].Usable || destroyed.Account.Ships["scout"].Insured {
		t.Fatalf("uninsured scout remained in hangar: %+v", destroyed.Account.Ships["scout"])
	}
	if destroyed.Account.SelectedShipID != "starter" || !destroyed.Account.Ships["starter"].Usable {
		t.Fatalf("fallback state = selected %q ships %+v", destroyed.Account.SelectedShipID, destroyed.Account.Ships)
	}
	if destroyed.Account.Credits != 0 || destroyed.Account.LifetimeScore != 0 || destroyed.Account.Statistics.Deaths != 1 {
		t.Fatalf("loss mutated permanent economy incorrectly: %+v", destroyed.Account)
	}
	app.engine.Send(app.world, panicWorldActor{})
	restored := inspectExpeditionState(t, app, accountID, true)
	if restored.Account.Statistics.Deaths != 1 || restored.Account.Statistics.Expeditions != 1 || restored.Account.Ships["scout"].Usable || restored.CargoUsed != 0 {
		t.Fatalf("uninsured crash-window recovery = %+v", restored)
	}
}

func TestWorldActorRestoresSnapshotAfterPanicAndResynchronizes(t *testing.T) {
	app := startedTestApplication(t)
	live := connectWorldProbe(t, app, "recovery", "recovery")
	sessionID := live.entered.state.Identity.SessionID
	accountID := live.entered.state.Identity.AccountID
	now := time.Now()
	app.engine.Send(app.world, moveTo{sessionID: sessionID, destination: movement.Point{X: 250}, at: now, queuedAt: now})
	waitForMovement(t, live.updates, func(update MovementUpdate) bool { return update.State.Destination.X == 250 })
	inspectExpeditionState(t, app, accountID, false)
	done := make(chan struct{})
	app.engine.Send(app.world, forceRecoverySnapshot{done: done})
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("recovery snapshot was not taken")
	}
	app.engine.Send(app.world, panicWorldActor{})
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		state := inspectExpeditionState(t, app, accountID, false)
		if state.ShipID == "starter" {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("world did not restore after panic")
}

func TestPostDestructionSnapshotPreservesNewerLiveProgressionOverOlderDurablePatch(t *testing.T) {
	const accountID = "account"
	snapshot := worldRecoverySnapshot{Progression: map[string]persistence.Account{accountID: {AccountID: accountID, Statistics: persistence.Statistics{Deaths: 1}}}}
	durable := map[string]persistence.Account{accountID: {AccountID: accountID}}
	mergeDurableProgression(&snapshot, durable, map[string]struct{}{accountID: {}})
	if snapshot.Progression[accountID].Statistics.Deaths != 1 {
		t.Fatal("older durable patch replaced atomic destruction progression")
	}
	mergeDurableProgression(&snapshot, durable, nil)
	if snapshot.Progression[accountID].Statistics.Deaths != 0 {
		t.Fatal("ordinary periodic snapshot did not retain durable progression precedence")
	}
}

func TestSafeLogoutIsDistinctFromDisconnectGrace(t *testing.T) {
	app := startedTestApplication(t)
	player := connectWorldProbe(t, app, "safe-logout", "safe-logout")
	observer := connectWorldProbe(t, app, "safe-observer", "safe-observer")
	shipID := player.entered.state.World.PlayerShipID
	app.engine.Send(app.world, requestSafeLogout{sessionID: player.entered.state.Identity.SessionID, queuedAt: time.Now()})
	select {
	case result := <-player.safeLogouts:
		if !result.Accepted || result.Reason != "" {
			t.Fatalf("safe logout = %+v", result)
		}
	case <-time.After(time.Second):
		t.Fatal("safe logout result was not published")
	}
	select {
	case left := <-observer.leaves:
		if left.EntityID != shipID {
			t.Fatalf("left entity = %q, want %q", left.EntityID, shipID)
		}
	case <-time.After(time.Second):
		t.Fatal("safe logout did not remove world presence immediately")
	}
	reconnected := connectWorldProbe(t, app, "safe-reconnect", "safe-logout")
	if reconnected.entered.state.World.PlayerShipID != shipID {
		t.Fatalf("reconnected ship = %q", reconnected.entered.state.World.PlayerShipID)
	}
}

func TestWorldActorAppliesBalanceByShipDefinition(t *testing.T) {
	source := copyContentTree(t, resolveDevelopmentPath("content/src"))
	starterPath := filepath.Join(source, "public/ships/starter.toml")
	data, err := os.ReadFile(starterPath)
	if err != nil {
		t.Fatal(err)
	}
	scout := strings.Replace(string(data), `id = "starter"`, `id = "scout"`, 1)
	scout = strings.Replace(scout, `name = "Starter Ship"`, `name = "Scout"`, 1)
	scout = strings.Replace(scout, "\nspeed = 120\n", "\nspeed = 240\n", 1)
	if err := os.WriteFile(filepath.Join(source, "public/ships/scout.toml"), []byte(scout), 0o600); err != nil {
		t.Fatal(err)
	}
	snapshot, err := gamecontent.Load(source, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	content, err := gamecontent.NewActivator(snapshot, snapshot.CompatibilityVersion())
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	world := worldActor{
		content:         content,
		shipDefinitions: map[string]string{"ship:starter": "starter", "ship:scout": "scout"},
		ships: map[string]movement.State{
			"ship:starter": {Speed: 1, Destination: movement.Point{X: 1000}, UpdatedAt: now},
			"ship:scout":   {Speed: 1, Destination: movement.Point{X: 1000}, UpdatedAt: now},
		},
		versions: map[string]uint64{"ship:starter": 1, "ship:scout": 1},
	}
	world.applyActiveShipBalance(now)
	if got := world.ships["ship:starter"].Speed; got != 120 {
		t.Fatalf("starter speed = %v, want 120", got)
	}
	if got := world.ships["ship:scout"].Speed; got != 240 {
		t.Fatalf("scout speed = %v, want 240", got)
	}
}

func TestMoveToAdvancesAnalyticallyAndPublishesMovement(t *testing.T) {
	app := startedTestApplication(t)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	first := connectWorldProbe(t, app, "first", "first")
	second := connectWorldProbe(t, app, "second", "second")

	// publishMovementImmediate excludes the moving session; the mover
	// receives its own authoritative state on the next tick via
	// publishDueMovement.
	app.engine.Send(app.world, moveTo{sessionID: first.entered.state.Identity.SessionID, destination: movement.Point{X: 100}, at: time.Now()})
	for name, updates := range map[string]<-chan MovementUpdate{"first": first.updates, "second": second.updates} {
		for {
			select {
			case update := <-updates:
				if update.ShipID != first.entered.state.World.PlayerShipID {
					continue
				}
				if update.ShipID != first.entered.state.World.PlayerShipID || update.State.Destination.X != 100 {
					t.Fatalf("%s update = %+v", name, update)
				}
				if update.ShipDefinitionID != "starter" {
					t.Fatalf("%s update ship definition = %q", name, update.ShipDefinitionID)
				}
			case <-ctx.Done():
				t.Fatalf("%s did not receive broadcast", name)
			}
			break
		}
	}
	time.Sleep(10 * time.Millisecond)
	app.engine.Send(app.world, moveTo{sessionID: first.entered.state.Identity.SessionID, destination: movement.Point{Y: 100}, at: time.Now()})
	update := <-first.updates
	if update.State.Position.X <= 0 {
		t.Fatalf("replacement did not analytically advance: %+v", update.State)
	}
}

func TestArrivalBroadcastUsesUnifiedIdleMovementState(t *testing.T) {
	app := startedTestApplication(t)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	live := connectWorldProbe(t, app, "arrival", "arrival")
	app.engine.Send(app.world, moveTo{sessionID: live.entered.state.Identity.SessionID, destination: movement.Point{X: .1}, at: time.Now()})
	for {
		select {
		case update := <-live.updates:
			if update.State.Speed == 0 {
				if update.State.Position != update.State.Destination {
					t.Fatalf("idle state = %+v", update.State)
				}
				return
			}
		case <-ctx.Done():
			t.Fatal("arrival was not broadcast")
		}
	}
}

func TestAutopilotValidatesSavedDestinationAndSupportsInterruptionsReplacementAndArrival(t *testing.T) {
	app := startedTestApplication(t)
	live := connectWorldProbe(t, app, "autopilot", "autopilot")
	sessionID := live.entered.state.Identity.SessionID

	// A forged or undiscovered destination ID never becomes movement.
	app.engine.Send(app.world, startAutopilot{sessionID: sessionID, savedDestinationID: "unknown", at: time.Now(), queuedAt: time.Now()})
	select {
	case update := <-live.updates:
		if update.ShipID == live.entered.state.World.PlayerShipID && update.Mode == protocol.AutopilotTravel {
			t.Fatalf("unknown destination started autopilot: %+v", update)
		}
	case <-time.After(150 * time.Millisecond):
	}

	first := exploration.SavedCoordinate{ID: "first", Label: "First", Point: movement.Point{X: 500}}
	second := exploration.SavedCoordinate{ID: "second", Label: "Second", Point: movement.Point{X: 600}}
	app.engine.Send(app.world, saveCoordinate{sessionID: sessionID, kind: persistence.Marker, value: first, queuedAt: time.Now()})
	waitForPersonalMap(t, live.personalMaps, func(value exploration.Map) bool { _, ok := value.Markers[first.ID]; return ok })
	app.engine.Send(app.world, saveCoordinate{sessionID: sessionID, kind: persistence.Destination, value: second, queuedAt: time.Now()})
	waitForPersonalMap(t, live.personalMaps, func(value exploration.Map) bool { _, ok := value.Destinations[second.ID]; return ok })

	start := func(id string) MovementUpdate {
		now := time.Now()
		app.engine.Send(app.world, startAutopilot{sessionID: sessionID, savedDestinationID: id, at: now, queuedAt: now})
		return waitForMovement(t, live.updates, func(update MovementUpdate) bool {
			return update.ShipID == live.entered.state.World.PlayerShipID && update.Mode == protocol.AutopilotTravel && update.SavedDestinationID == id
		})
	}
	if update := start(first.ID); update.State.Destination != first.Point {
		t.Fatalf("autopilot destination = %+v", update)
	}
	start(second.ID)

	// Ordinary accepted travel replaces autopilot through the normal model.
	now := time.Now()
	app.engine.Send(app.world, moveTo{sessionID: sessionID, destination: movement.Point{X: 700}, at: now, queuedAt: now})
	ordinary := waitForMovement(t, live.updates, func(update MovementUpdate) bool {
		return update.State.Destination == (movement.Point{X: 700}) && update.Mode == protocol.OrdinaryTravel
	})
	if ordinary.SavedDestinationID != "" {
		t.Fatalf("ordinary movement retained autopilot identity: %+v", ordinary)
	}

	start(first.ID)
	app.engine.Send(app.world, stopAutopilot{sessionID: sessionID, queuedAt: time.Now()})
	explicitStop := waitForMovement(t, live.updates, func(update MovementUpdate) bool { return update.State.Speed == 0 })
	if explicitStop.Mode != protocol.OrdinaryTravel || explicitStop.State.Position != explicitStop.State.Destination {
		t.Fatalf("explicit interruption did not stop autopilot: %+v", explicitStop)
	}

	start(first.ID)
	if len(live.entered.asteroids) == 0 {
		t.Fatal("test world has no asteroid to select")
	}
	app.engine.Send(app.world, selectTarget{sessionID: sessionID, asteroidID: live.entered.asteroids[0].ID, queuedAt: time.Now()})
	stopped := waitForMovement(t, live.updates, func(update MovementUpdate) bool { return update.State.Speed == 0 })
	if stopped.Mode != protocol.OrdinaryTravel || stopped.State.Position != stopped.State.Destination {
		t.Fatalf("asteroid selection did not stop autopilot: %+v", stopped)
	}

	start(second.ID)
	app.engine.Send(app.world, deleteCoordinate{sessionID: sessionID, kind: persistence.Destination, id: second.ID, queuedAt: time.Now()})
	deletedStop := waitForMovement(t, live.updates, func(update MovementUpdate) bool { return update.State.Speed == 0 })
	if deletedStop.Mode != protocol.OrdinaryTravel || deletedStop.State.Position != deletedStop.State.Destination {
		t.Fatalf("deleting active destination did not stop autopilot: %+v", deletedStop)
	}
	waitForPersonalMap(t, live.personalMaps, func(value exploration.Map) bool {
		_, exists := value.Destinations[second.ID]
		return !exists
	})

	arrival := exploration.SavedCoordinate{ID: "arrival", Label: "Arrival", Point: stopped.State.Position}
	app.engine.Send(app.world, saveCoordinate{sessionID: sessionID, kind: persistence.Destination, value: arrival, queuedAt: time.Now()})
	waitForPersonalMap(t, live.personalMaps, func(value exploration.Map) bool { _, ok := value.Destinations[arrival.ID]; return ok })
	now = time.Now()
	app.engine.Send(app.world, startAutopilot{sessionID: sessionID, savedDestinationID: arrival.ID, at: now, queuedAt: now})
	idle := waitForMovement(t, live.updates, func(update MovementUpdate) bool {
		return update.State.Destination == arrival.Point && update.State.Speed == 0
	})
	if idle.Mode != protocol.OrdinaryTravel || idle.SavedDestinationID != "" {
		t.Fatalf("arrival retained autopilot: %+v", idle)
	}
}

func TestAutopilotReconnectRestoresAuthoritativeMovementMode(t *testing.T) {
	app := startedTestApplication(t)
	first := connectWorldProbe(t, app, "autopilot-first", "autopilot-reconnect")
	saved := exploration.SavedCoordinate{ID: "camp", Label: "Camp", Point: movement.Point{X: 500}}
	app.engine.Send(app.world, saveCoordinate{sessionID: first.entered.state.Identity.SessionID, kind: persistence.Destination, value: saved, queuedAt: time.Now()})
	waitForPersonalMap(t, first.personalMaps, func(value exploration.Map) bool { _, ok := value.Destinations[saved.ID]; return ok })
	now := time.Now()
	app.engine.Send(app.world, startAutopilot{sessionID: first.entered.state.Identity.SessionID, savedDestinationID: saved.ID, at: now, queuedAt: now})
	waitForMovement(t, first.updates, func(update MovementUpdate) bool { return update.Mode == protocol.AutopilotTravel })

	app.engine.Send(app.world, leaveUniverse{sessionID: first.entered.state.Identity.SessionID, queuedAt: time.Now()})
	reconnected := connectWorldProbe(t, app, "autopilot-second", "autopilot-reconnect")
	for _, update := range reconnected.entered.movement {
		if update.ShipID == reconnected.entered.state.World.PlayerShipID {
			if update.Mode != protocol.AutopilotTravel || update.SavedDestinationID != saved.ID || update.State.Destination != saved.Point {
				t.Fatalf("reconnected movement = %+v", update)
			}
			return
		}
	}
	t.Fatal("reconnect snapshot omitted player movement")
}

func waitForMovement(t *testing.T, updates <-chan MovementUpdate, matches func(MovementUpdate) bool) MovementUpdate {
	t.Helper()
	deadline := time.After(2 * time.Second)
	for {
		select {
		case update := <-updates:
			if matches(update) {
				return update
			}
		case <-deadline:
			t.Fatal("matching movement update did not arrive")
			return MovementUpdate{}
		}
	}
}

func TestMoveToRejectsDestinationOutsideWireRange(t *testing.T) {
	if validDestination(movement.Point{X: maxDestinationCoordinate + 1}) {
		t.Fatal("out-of-range destination passed validation")
	}
}

func TestExpeditionLifecycleRecoveryStatisticsAndRepeat(t *testing.T) {
	app := startedTestApplication(t)
	probe := connectWorldProbe(t, app, "expedition", "expedition")
	shipID, sessionID := probe.entered.state.World.PlayerShipID, probe.entered.state.Identity.SessionID
	accountID := probe.entered.state.Identity.AccountID
	select {
	case state := <-probe.stationStates:
		if !state.Docked || state.Account.SelectedShipID != "starter" {
			t.Fatalf("initial station state=%+v", state)
		}
	case <-time.After(time.Second):
		t.Fatal("initial station state timeout")
	}
	app.engine.Send(app.world, moveTo{sessionID: sessionID, destination: movement.Point{X: 120}, at: time.Now().Add(-time.Second)})
	active := inspectExpeditionState(t, app, accountID, false)
	if active.ShipID != "starter" {
		t.Fatalf("active ship = %q", active.ShipID)
	}
	select {
	case state := <-probe.stationStates:
		if state.Docked {
			t.Fatalf("departure station state=%+v", state)
		}
	case <-time.After(time.Second):
		t.Fatal("departure station state timeout")
	}
	time.Sleep(150 * time.Millisecond)
	mineCargoForSale(t, app, probe)
	app.engine.Send(app.world, setShipCondition{shipID: shipID, hull: 7, energy: 3})
	world := app.activator.Active().Public().World
	app.engine.Send(app.world, moveTo{sessionID: sessionID, destination: movement.Point{X: world.StationX, Y: world.StationY}, at: time.Now().Add(-time.Minute)})
	docked := inspectExpeditionState(t, app, accountID, true)
	if docked.Energy != docked.MaxEnergy {
		t.Fatalf("station energy recovery = %v/%v", docked.Energy, docked.MaxEnergy)
	}
	if docked.Hull >= docked.MaxHull {
		t.Fatalf("station hull repaired instantly: %v/%v", docked.Hull, docked.MaxHull)
	}
	if docked.Account.Statistics.Expeditions != 1 || docked.Account.Statistics.Distance < 200 || docked.Account.Statistics.FurthestPoint < 100 || docked.Account.Statistics.DurationMillis == 0 || docked.Account.Statistics.CargoUnits == 0 || len(docked.Account.Discoveries) == 0 {
		t.Fatalf("facts = %+v", docked.Account.Statistics)
	}
	select {
	case summary := <-probe.summaries:
		if summary.Summary.ID == "" || summary.Summary.ShipID != "starter" || len(summary.Summary.Cargo) == 0 || summary.Summary.ExpeditionNumber != 1 || summary.Summary.CargoCreditValue == 0 || summary.Summary.AccountStatistics.LargestCargoHaul == 0 || summary.Summary.ShipStatistics.LargestCargoHaul == 0 || len(summary.Summary.DiscoveryIDs) == 0 || len(summary.Summary.AchievementProgress) == 0 {
			t.Fatalf("summary=%+v", summary.Summary)
		}
	case <-time.After(time.Second):
		t.Fatal("expedition summary timeout")
	}
	firstCargoUnits := docked.Account.Statistics.CargoUnits
	app.engine.Send(app.world, moveTo{sessionID: sessionID, destination: movement.Point{X: 20}, at: time.Now().Add(-time.Second)})
	inspectExpeditionState(t, app, accountID, false)
	app.engine.Send(app.world, moveTo{sessionID: sessionID, destination: movement.Point{}, at: time.Now().Add(-time.Second)})
	repeated := inspectExpeditionState(t, app, accountID, true)
	if repeated.Account.Statistics.Expeditions != 2 || repeated.Account.Statistics.CargoUnits != firstCargoUnits || repeated.Account.Statistics.LargestCargoHaul != firstCargoUnits {
		t.Fatalf("repeat expedition facts = %+v", repeated.Account.Statistics)
	}
	app.engine.Send(app.world, sellCargo{sessionID: sessionID})
	select {
	case result := <-probe.sales:
		if !result.Accepted {
			t.Fatalf("sale = %+v", result)
		}
	case <-time.After(time.Second):
		t.Fatal("sale timeout")
	}
	account := inspectExpeditionState(t, app, accountID, true).Account
	if account.Statistics.CreditsEarned == 0 || account.Ships["starter"].CreditsEarned == 0 || len(account.Ships["starter"].Discoveries) == 0 {
		t.Fatalf("ship outcomes = %+v", account.Ships["starter"])
	}
drainStationStates:
	for {
		select {
		case <-probe.stationStates:
		default:
			break drainStationStates
		}
	}
	for range 2 {
		app.engine.Send(app.world, requestStationState{sessionID: sessionID})
	}
	lastLifetime := account.LifetimeScore
	for range 2 {
		select {
		case state := <-probe.stationStates:
			if state.Account.LifetimeScore != lastLifetime {
				t.Fatalf("reopening station duplicated rewards: %+v", state.Account)
			}
		case <-time.After(time.Second):
			t.Fatal("station reopen timeout")
		}
	}
}

func TestInvalidSelectedShipCannotDepartAndReconnectKeepsActiveExpedition(t *testing.T) {
	repository := persistence.NewMemoryRepository()
	_ = repository.SaveAccountFacts(context.Background(), persistence.Account{AccountID: "dev:invalid-ship", SelectedShipID: "ghost", Ships: map[string]persistence.Ship{"ghost": {Usable: true}}, Discoveries: map[string]struct{}{}, PersonalMap: exploration.NewMap()})
	config := DefaultConfig()
	snapshot, err := gamecontent.Load(resolveDevelopmentPath(config.ContentDirectory), resolveDevelopmentPath(config.ContentAssetDirectory))
	if err != nil {
		t.Fatal(err)
	}
	app, err := NewWithRepository(config, snapshot, repository, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	startTestApplication(t, app)
	invalid := connectWorldProbe(t, app, "invalid", "invalid-ship")
	app.engine.Send(app.world, moveTo{sessionID: invalid.entered.state.Identity.SessionID, destination: movement.Point{X: 100}, at: time.Now().Add(-time.Second)})
	if state := inspectExpeditionState(t, app, invalid.entered.state.Identity.AccountID, true); state.ShipID != "ghost" {
		t.Fatalf("selected ship changed unexpectedly: %q", state.ShipID)
	}
	first := connectWorldProbe(t, app, "reconnect-1", "reconnect")
	app.engine.Send(app.world, moveTo{sessionID: first.entered.state.Identity.SessionID, destination: movement.Point{X: 10000}, at: time.Now()})
	inspectExpeditionState(t, app, first.entered.state.Identity.AccountID, false)
	_ = connectWorldProbe(t, app, "reconnect-2", "reconnect")
	inspectExpeditionState(t, app, first.entered.state.Identity.AccountID, false)
}

func TestReturnWithoutActiveExpeditionAndRepeatedDockingDoNotCreateFacts(t *testing.T) {
	app := startedTestApplication(t)
	probe := connectWorldProbe(t, app, "invalid-return", "invalid-return")
	accountID := probe.entered.state.Identity.AccountID
	for range 2 {
		app.engine.Send(app.world, moveTo{sessionID: probe.entered.state.Identity.SessionID, destination: movement.Point{}, at: time.Now().Add(-time.Second)})
	}
	state := inspectExpeditionState(t, app, accountID, true)
	if state.Account.Statistics.Expeditions != 0 {
		t.Fatalf("invalid/repeated return recorded %+v", state.Account.Statistics)
	}
}

func TestShipPurchaseSelectionAndSocialQueriesUseAuthoritativeWorldState(t *testing.T) {
	source := copyContentTree(t, resolveDevelopmentPath("content/src"))
	starter, err := os.ReadFile(filepath.Join(source, "public/ships/starter.toml"))
	if err != nil {
		t.Fatal(err)
	}
	scout := strings.ReplaceAll(string(starter), `id = "starter"`, `id = "scout"`)
	scout = strings.Replace(scout, `name = "Starter Ship"`, `name = "Scout"`, 1)
	scout = strings.Replace(scout, `credit_cost = 0`, `credit_cost = 50`, 1)
	scout = strings.Replace(scout, `cargo_capacity = 40`, `cargo_capacity = 12`, 1)
	if err = os.WriteFile(filepath.Join(source, "public/ships/scout.toml"), []byte(scout), 0o600); err != nil {
		t.Fatal(err)
	}
	locked := strings.ReplaceAll(scout, `id = "scout"`, `id = "locked"`)
	locked = strings.Replace(locked, "[[visual_variation]]", "required_achievement_id = \"first_haul\"\n\n[[visual_variation]]", 1)
	if err = os.WriteFile(filepath.Join(source, "public/ships/locked.toml"), []byte(locked), 0o600); err != nil {
		t.Fatal(err)
	}
	config := DefaultConfig()
	config.ContentDirectory = source
	config.ContentAssetDirectory = t.TempDir()
	config.ContentReload = false
	repo := persistence.NewMemoryRepository()
	funded := persistence.Account{AccountID: "dev:funded", DisplayName: "funded", Credits: 75, LifetimeScore: 75, PersonalMap: exploration.NewMap(), SelectedShipID: "starter", Ships: map[string]persistence.Ship{"starter": {Usable: true, Discoveries: map[string]struct{}{}}}, Discoveries: map[string]struct{}{}, Achievements: map[string]struct{}{}, Titles: map[string]struct{}{}, Statistics: persistence.Statistics{LargestCargoHaul: 8}}
	if err = repo.SaveAccountFacts(context.Background(), funded); err != nil {
		t.Fatal(err)
	}
	snapshot, err := gamecontent.Load(source, config.ContentAssetDirectory)
	if err != nil {
		t.Fatal(err)
	}
	app, err := NewWithRepository(config, snapshot, repo, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	startTestApplication(t, app)
	poor := connectWorldProbe(t, app, "poor", "poor")
	app.engine.Send(app.world, purchaseShip{sessionID: poor.entered.state.Identity.SessionID, shipID: "locked"})
	select {
	case got := <-poor.purchases:
		if got.Accepted || got.Reason != "ship is locked" {
			t.Fatalf("locked purchase=%+v", got)
		}
	case <-time.After(time.Second):
		t.Fatal("locked purchase timeout")
	}
	app.engine.Send(app.world, purchaseShip{sessionID: poor.entered.state.Identity.SessionID, shipID: "scout"})
	select {
	case got := <-poor.purchases:
		if got.Accepted || got.Reason != "insufficient credits" {
			t.Fatalf("poor purchase=%+v", got)
		}
	case <-time.After(time.Second):
		t.Fatal("poor purchase timeout")
	}
	buyer := connectWorldProbe(t, app, "funded", "funded")
	app.engine.Send(app.world, purchaseShip{sessionID: buyer.entered.state.Identity.SessionID, shipID: "scout"})
	select {
	case got := <-buyer.purchases:
		if !got.Accepted || got.Credits != 25 || got.OperationID == "" {
			t.Fatalf("purchase=%+v", got)
		}
	case <-time.After(time.Second):
		t.Fatal("purchase timeout")
	}
	app.engine.Send(app.world, selectHangarShip{sessionID: buyer.entered.state.Identity.SessionID, shipID: "scout"})
	select {
	case got := <-buyer.selections:
		if !got.Accepted {
			t.Fatalf("selection=%+v", got)
		}
	case <-time.After(time.Second):
		t.Fatal("selection timeout")
	}
	deadline := time.After(time.Second)
	for {
		select {
		case got := <-buyer.cargo:
			if got.Capacity == 12 && got.Used == 0 {
				goto cargoRefreshed
			}
		case <-deadline:
			t.Fatal("selection cargo refresh timeout")
		}
	}
cargoRefreshed:
	app.engine.Send(app.world, socialQuery{sessionID: poor.entered.state.Identity.SessionID, profileAccountID: buyer.entered.state.Identity.AccountID})
	select {
	case got := <-poor.profiles:
		if got.Profile.DisplayName != "funded" || got.Profile.CurrentShipID != "scout" || got.Profile.LifetimeScore != 75 {
			t.Fatalf("profile=%+v", got)
		}
	case <-time.After(time.Second):
		t.Fatal("profile timeout")
	}
	app.engine.Send(app.world, socialQuery{sessionID: poor.entered.state.Identity.SessionID, leaderboard: &protocol.LeaderboardQuery{Category: string(progression.LifetimeScore), Radius: 2}})
	select {
	case got := <-poor.leaderboards:
		if len(got.Ranks) != 2 || got.Ranks[0].DisplayName != "funded" {
			t.Fatalf("leaderboard=%+v", got)
		}
	case <-time.After(time.Second):
		t.Fatal("leaderboard timeout")
	}
	app.engine.Send(app.world, socialQuery{sessionID: poor.entered.state.Identity.SessionID, leaderboard: &protocol.LeaderboardQuery{Category: string(progression.LargestCargoHaul), Radius: 2}})
	select {
	case got := <-poor.leaderboards:
		if got.Category != string(progression.LargestCargoHaul) || len(got.Ranks) != 2 || got.Ranks[0].DisplayName != "funded" || got.Ranks[0].Value != 8 {
			t.Fatalf("largest haul leaderboard=%+v", got)
		}
	case <-time.After(time.Second):
		t.Fatal("largest haul leaderboard timeout")
	}
}

func inspectExpeditionState(t *testing.T, app *Application, accountID string, docked bool) expeditionSnapshot {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		reply := make(chan expeditionSnapshot, 1)
		app.engine.Send(app.world, inspectExpedition{accountID: accountID, reply: reply})
		state := <-reply
		if state.Docked == docked {
			return state
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("expedition docked state did not become %v", docked)
	return expeditionSnapshot{}
}

func TestDockedSaleClearsCargoAndImmediatelyGrantsProgression(t *testing.T) {
	app := startedTestApplication(t)
	probe := connectWorldProbe(t, app, "sale-success", "sale-success")
	mineCargoForSale(t, app, probe)
	returnProbeToStation(t, app, probe)
	app.engine.Send(app.world, sellCargo{sessionID: probe.entered.state.Identity.SessionID})

	select {
	case result := <-probe.sales:
		if !result.Accepted || result.OperationID == "" || result.CreditsEarned == 0 || result.Credits != result.CreditsEarned || result.LifetimeScore != result.CreditsEarned {
			t.Fatalf("sale result = %+v", result)
		}
	case <-time.After(time.Second):
		t.Fatal("sale result was not immediate")
	}
	cargoDeadline := time.After(time.Second)
	for {
		select {
		case cargo := <-probe.cargo:
			if cargo.Used == 0 && len(cargo.Items) == 0 {
				goto cargoCleared
			}
		case <-cargoDeadline:
			t.Fatal("cargo clear was not published")
		}
	}
cargoCleared:
	select {
	case progression := <-probe.progression:
		if progression.Credits == 0 || progression.Credits != progression.LifetimeScore {
			t.Fatalf("progression after sale = %+v", progression)
		}
	case <-time.After(time.Second):
		t.Fatal("progression update was not published")
	}
}

func TestSaleRejectsShipOutsideStation(t *testing.T) {
	app := startedTestApplication(t)
	probe := connectWorldProbe(t, app, "sale-invalid", "sale-invalid")
	mineCargoForSale(t, app, probe)
	now := time.Now()
	app.engine.Send(app.world, moveTo{sessionID: probe.entered.state.Identity.SessionID, destination: movement.Point{X: 500}, at: now})
	app.engine.Send(app.world, sellCargo{sessionID: probe.entered.state.Identity.SessionID})
	select {
	case result := <-probe.sales:
		if result.Accepted || !strings.Contains(result.Reason, "not docked") {
			t.Fatalf("invalid sale result = %+v", result)
		}
	case <-time.After(time.Second):
		t.Fatal("invalid sale was not answered")
	}
}

func TestAuthoredNonOriginStationOwnsSpawnAndDocking(t *testing.T) {
	source := copyContentTree(t, resolveDevelopmentPath("content/src"))
	worldPath := filepath.Join(source, "public/world/universe.toml")
	data, err := os.ReadFile(worldPath)
	if err != nil {
		t.Fatal(err)
	}
	data = []byte(strings.Replace(string(data), "station_x = 0", "station_x = 100", 1))
	if err := os.WriteFile(worldPath, data, 0o600); err != nil {
		t.Fatal(err)
	}
	config := DefaultConfig()
	config.ContentDirectory = source
	config.ContentAssetDirectory = t.TempDir()
	config.ContentReload = false
	config.DatabasePath = filepath.Join(t.TempDir(), "station.db")
	app := startedTestApplicationWithConfig(t, config)
	probe := connectWorldProbe(t, app, "non-origin-station", "non-origin-station")
	foundSpawn := false
	for _, update := range probe.entered.movement {
		if update.ShipID == probe.entered.state.World.PlayerShipID {
			foundSpawn = update.State.Position == (movement.Point{X: 100})
		}
	}
	if !foundSpawn {
		t.Fatalf("player did not spawn at authored station: %+v", probe.entered.movement)
	}
	mineCargoForSale(t, app, probe)
	returnProbeToStation(t, app, probe)
	app.engine.Send(app.world, sellCargo{sessionID: probe.entered.state.Identity.SessionID})
	select {
	case result := <-probe.sales:
		if !result.Accepted {
			t.Fatalf("sale at authored station rejected: %+v", result)
		}
	case <-time.After(time.Second):
		t.Fatal("sale at authored station was not answered")
	}
}

func TestEquippedTitleTravelsWithInterestSnapshots(t *testing.T) {
	snapshot, err := gamecontent.Load(resolveDevelopmentPath("content/src"), resolveDevelopmentPath("content/assets"))
	if err != nil {
		t.Fatal(err)
	}
	repository := persistence.NewMemoryRepository()
	account, err := repository.LoadAccount(context.Background(), "dev:title-pilot")
	if err != nil {
		t.Fatal(err)
	}
	account.DisplayName = "Title Pilot"
	account.Titles = map[string]struct{}{"PATHFINDER": {}, "PROSPECTOR": {}}
	account.SelectedTitle = "PROSPECTOR"
	if err := repository.SaveAccountFacts(context.Background(), account); err != nil {
		t.Fatal(err)
	}
	app, err := NewWithRepository(DefaultConfig(), snapshot, repository, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	startTestApplication(t, app)
	pilot := connectWorldProbe(t, app, "title-pilot", "title-pilot")
	var initial MovementUpdate
	for _, update := range pilot.entered.movement {
		if update.ShipID == pilot.entered.state.World.PlayerShipID {
			initial = update
			break
		}
	}
	if initial.Title != "PROSPECTOR" {
		t.Fatalf("initial title = %q, want PROSPECTOR", initial.Title)
	}
	observer := connectWorldProbe(t, app, "title-observer", "title-observer")
	var observerInitial MovementUpdate
	for _, update := range observer.entered.movement {
		if update.ShipID == pilot.entered.state.World.PlayerShipID {
			observerInitial = update
			break
		}
	}
	if observerInitial.Title != "PROSPECTOR" {
		t.Fatalf("observer title = %q, want PROSPECTOR", observerInitial.Title)
	}
	app.engine.Send(app.world, selectTitle{sessionID: pilot.entered.state.Identity.SessionID, title: "PATHFINDER"})
	select {
	case update := <-observer.updates:
		if update.Title != "PATHFINDER" {
			t.Fatalf("updated observer title = %q, want PATHFINDER", update.Title)
		}
	case <-time.After(time.Second):
		t.Fatal("observer did not receive equipped-title update")
	}
}

func TestLiveContentTemplateRemovalRematerializesStableGeneratedSlot(t *testing.T) {
	app := startedTestApplication(t)
	probe := connectWorldProbe(t, app, "template-removal", "template-removal")
	if len(probe.entered.asteroids) == 0 {
		t.Fatal("initial interest contained no asteroid")
	}
	asteroid := probe.entered.asteroids[0]
	asteroidID := asteroid.ID
	sessionID := probe.entered.state.Identity.SessionID
	app.engine.Send(app.world, moveTo{sessionID: sessionID, destination: asteroid.Position, at: time.Now().Add(-time.Minute)})
	app.engine.Send(app.world, selectTarget{sessionID: sessionID, asteroidID: asteroidID})
	app.engine.Send(app.world, startMining{sessionID: sessionID})
	wantPlayerMining(t, probe.mining, func(update PlayerMiningUpdate) bool {
		return update.TargetID == asteroidID && update.MiningActive
	}, "active before template removal")

	source := copyContentTree(t, resolveDevelopmentPath("content/src"))
	if err := os.Remove(filepath.Join(source, "public/asteroids", asteroid.TemplateID+".toml")); err != nil {
		t.Fatal(err)
	}
	biomeEntries, err := os.ReadDir(filepath.Join(source, "public/biomes"))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range biomeEntries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".toml" {
			continue
		}
		path := filepath.Join(source, "public/biomes", entry.Name())
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, removeAsteroidTemplateBlocks(data, asteroid.TemplateID), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	worldPath := filepath.Join(source, "public/world/universe.toml")
	worldData, err := os.ReadFile(worldPath)
	if err != nil {
		t.Fatal(err)
	}
	if asteroid.Orbit == nil {
		worldData = []byte(strings.Replace(string(worldData), "static_weight = 3", "static_weight = 0", 1))
	} else {
		worldData = []byte(strings.Replace(string(worldData), "orbital_weight = 1", "orbital_weight = 0", 1))
	}
	if err := os.WriteFile(worldPath, worldData, 0o600); err != nil {
		t.Fatal(err)
	}
	candidate, err := gamecontent.Load(source, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := app.ProposeContent(candidate); err != nil {
		t.Fatal(err)
	}

	deadline := time.After(2 * time.Second)
	updated, preserved := false, false
	for !updated || !preserved {
		select {
		case update := <-probe.leaves:
			if update.EntityID == asteroidID {
				t.Fatalf("stable generated slot %q left interest after compatible template removal", asteroidID)
			}
		case update := <-probe.asteroidUpdates:
			if update.Asteroid.ID == asteroidID && update.Asteroid.TemplateID != asteroid.TemplateID {
				updated = true
			}
		case update := <-probe.mining:
			if update.TargetID == asteroidID && update.MiningIntent {
				preserved = true
			}
		case <-deadline:
			t.Fatalf("rematerialized state: updated=%v preserved=%v", updated, preserved)
		}
	}
}

func TestPersistenceActorRetriesTransientSaleFailure(t *testing.T) {
	repository := &transientSaleRepository{MemoryRepository: persistence.NewMemoryRepository(), durable: make(chan struct{})}
	config := DefaultConfig()
	snapshot, err := gamecontent.Load(resolveDevelopmentPath(config.ContentDirectory), resolveDevelopmentPath(config.ContentAssetDirectory))
	if err != nil {
		t.Fatal(err)
	}
	app, err := NewWithRepository(config, snapshot, repository, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	startTestApplication(t, app)
	probe := connectWorldProbe(t, app, "sale-retry", "sale-retry")
	mineCargoForSale(t, app, probe)
	returnProbeToStation(t, app, probe)
	app.engine.Send(app.world, sellCargo{sessionID: probe.entered.state.Identity.SessionID})
	select {
	case result := <-probe.sales:
		if !result.Accepted {
			t.Fatalf("in-memory sale was not accepted: %+v", result)
		}
	case <-time.After(time.Second):
		t.Fatal("in-memory sale waited for persistence")
	}
	select {
	case <-repository.durable:
		if repository.attempts != 2 {
			t.Fatalf("persistence attempts = %d, want 2", repository.attempts)
		}
	case <-time.After(time.Second):
		t.Fatal("transient persistence failure was not retried")
	}
}

type transientSaleRepository struct {
	*persistence.MemoryRepository
	attempts int
	durable  chan struct{}
}

func (r *transientSaleRepository) ApplySale(ctx context.Context, sale persistence.Sale) (persistence.SaleResult, error) {
	r.attempts++
	if r.attempts == 1 {
		return persistence.SaleResult{}, errors.New("transient write failure")
	}
	result, err := r.MemoryRepository.ApplySale(ctx, sale)
	if err == nil {
		close(r.durable)
	}
	return result, err
}

func mineCargoForSale(t *testing.T, app *Application, probe probeConnection) {
	t.Helper()
	if len(probe.entered.asteroids) == 0 {
		t.Fatal("initial interest contained no asteroid")
	}
	asteroid := probe.entered.asteroids[0]
	for _, candidate := range probe.entered.asteroids {
		if candidate.Orbit == nil {
			asteroid = candidate
			break
		}
	}
	asteroidID := asteroid.ID
	sessionID := probe.entered.state.Identity.SessionID
	app.engine.Send(app.world, moveTo{sessionID: sessionID, destination: asteroid.Position, at: time.Now().Add(-time.Minute)})
	app.engine.Send(app.world, selectTarget{sessionID: sessionID, asteroidID: asteroidID})
	app.engine.Send(app.world, startMining{sessionID: sessionID})
	deadline := time.After(time.Second)
	for {
		select {
		case cargo := <-probe.cargo:
			if cargo.Used > 0 {
				app.engine.Send(app.world, stopMining{sessionID: sessionID})
				for {
					select {
					case mining := <-probe.mining:
						if !mining.MiningActive {
							return
						}
					case <-deadline:
						t.Fatal("mining did not stop before sale")
					}
				}
			}
		case <-deadline:
			t.Fatal("mining did not produce cargo for sale")
		}
	}
}

func returnProbeToStation(t *testing.T, app *Application, probe probeConnection) {
	t.Helper()
	world := app.activator.Active().Public().World
	app.engine.Send(app.world, moveTo{
		sessionID:   probe.entered.state.Identity.SessionID,
		destination: movement.Point{X: world.StationX, Y: world.StationY},
		at:          time.Now().Add(-time.Minute),
	})
	inspectExpeditionState(t, app, probe.entered.state.Identity.AccountID, true)
}

func TestAsteroidMiningCommandsRangeAndPrivacy(t *testing.T) {
	app := startedTestApplication(t)
	miner := connectWorldProbe(t, app, "mining-private", "mining-private")
	observer := connectWorldProbe(t, app, "mining-observer", "mining-observer")
	if len(miner.entered.asteroids) == 0 {
		t.Fatal("initial interest contained no generated asteroid")
	}
	selected := miner.entered.asteroids[0]
	asteroidID := selected.ID
	sessionID := miner.entered.state.Identity.SessionID
	app.engine.Send(app.world, moveTo{sessionID: sessionID, destination: selected.Position, at: time.Now().Add(-time.Minute)})
	app.engine.Send(app.world, selectTarget{sessionID: sessionID, asteroidID: asteroidID})
	app.engine.Send(app.world, startMining{sessionID: sessionID})

	wantPlayerMining(t, miner.mining, func(update PlayerMiningUpdate) bool {
		return update.TargetID == asteroidID && update.MiningIntent && update.MiningActive
	}, "start mining")
	wantSharedMining(t, observer.sharedMining, true)
	select {
	case cargo := <-miner.cargo:
		if cargo.Used == 0 || len(cargo.Items) == 0 {
			t.Fatalf("private cargo = %+v", cargo)
		}
	case <-time.After(time.Second):
		t.Fatal("miner did not receive private cargo")
	}
	select {
	case loot := <-miner.loot:
		if len(loot.Extracted) == 0 {
			t.Fatalf("private loot = %+v", loot)
		}
	case <-time.After(time.Second):
		t.Fatal("miner did not receive private loot")
	}
	select {
	case leak := <-observer.loot:
		t.Fatalf("observer received private loot: %+v", leak)
	case <-time.After(150 * time.Millisecond):
	}

	app.engine.Send(app.world, moveTo{sessionID: sessionID, destination: movement.Point{X: selected.Position.X + 500, Y: selected.Position.Y}, at: time.Now().Add(-time.Minute)})
	time.Sleep(100 * time.Millisecond)
	wantPlayerMining(t, miner.mining, func(update PlayerMiningUpdate) bool {
		return update.MiningIntent && !update.MiningActive
	}, "range pause")
	app.engine.Send(app.world, moveTo{sessionID: sessionID, destination: selected.Position, at: time.Now().Add(-time.Minute)})
	time.Sleep(100 * time.Millisecond)
	wantPlayerMining(t, miner.mining, func(update PlayerMiningUpdate) bool {
		return update.MiningIntent && update.MiningActive
	}, "range resume")

	app.engine.Send(app.world, stopMining{sessionID: sessionID})
	wantPlayerMining(t, miner.mining, func(update PlayerMiningUpdate) bool {
		return !update.MiningIntent && !update.MiningActive
	}, "stop mining")
	app.engine.Send(app.world, stopMining{sessionID: sessionID})
}

func TestDepletionAndConfiguredRespawnReachInterestedClient(t *testing.T) {
	source := copyContentTree(t, resolveDevelopmentPath("content/src"))
	rewriteAsteroidMiningWindow(t, source, "1", "0.2")
	snapshot, err := gamecontent.Load(source, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	config := DefaultConfig()
	app, err := NewWithSnapshot(config, snapshot)
	if err != nil {
		t.Fatal(err)
	}
	startTestApplication(t, app)
	probe := connectWorldProbe(t, app, "respawn", "respawn")
	if len(probe.entered.asteroids) == 0 {
		t.Fatal("initial interest contained no generated asteroid")
	}
	selected := probe.entered.asteroids[0]
	for _, asteroid := range probe.entered.asteroids {
		if asteroid.Orbit == nil {
			selected = asteroid
			break
		}
	}
	asteroidID := selected.ID
	sessionID := probe.entered.state.Identity.SessionID
	app.engine.Send(app.world, moveTo{sessionID: sessionID, destination: selected.Position, at: time.Now().Add(-time.Minute)})
	app.engine.Send(app.world, selectTarget{sessionID: sessionID, asteroidID: asteroidID})
	app.engine.Send(app.world, startMining{sessionID: sessionID})
	wantPlayerMining(t, probe.mining, func(update PlayerMiningUpdate) bool {
		return update.TargetID == asteroidID && update.MiningIntent && update.MiningActive
	}, "active mining before depletion")
	wantSharedMining(t, probe.sharedMining, true)
	wantAsteroid(t, probe.asteroidUpdates, func(update AsteroidUpdate) bool { return update.Asteroid.HP == 0 }, "depletion")
	wantPlayerMining(t, probe.mining, func(update PlayerMiningUpdate) bool {
		return update.TargetID == asteroidID && !update.MiningIntent && !update.MiningActive
	}, "mining ended by depletion")
	wantSharedMining(t, probe.sharedMining, false)
	wantAsteroid(t, probe.asteroidUpdates, func(update AsteroidUpdate) bool { return update.Asteroid.HP == update.Asteroid.MaxHP }, "respawn")

	select {
	case update := <-probe.mining:
		if update.MiningIntent || update.MiningActive {
			t.Fatalf("respawn resumed mining without player activation: %+v", update)
		}
	case <-time.After(250 * time.Millisecond):
	}
	app.engine.Send(app.world, startMining{sessionID: sessionID})
	wantPlayerMining(t, probe.mining, func(update PlayerMiningUpdate) bool {
		return update.TargetID == asteroidID && update.MiningIntent && update.MiningActive
	}, "deliberate mining restart after respawn")
	wantAsteroid(t, probe.asteroidUpdates, func(update AsteroidUpdate) bool { return update.Asteroid.HP == 0 }, "second deliberate depletion")
}

func TestCellUnloadNotifiesMinerThatActiveExtractionPaused(t *testing.T) {
	config := DefaultConfig()
	config.Interest.NearRadius = 200
	config.Interest.FarRadius = 200
	config.World.CellSize = 100
	config.World.PrefetchMargin = 0
	config.World.UnloadCooldown = 100 * time.Millisecond
	app := NewWithConfig(config)
	startTestApplication(t, app)
	probe := connectWorldProbe(t, app, "cell-unload-miner", "cell-unload-miner")
	sessionID := probe.entered.state.Identity.SessionID

	if len(probe.entered.asteroids) == 0 {
		t.Fatal("initial interest contained no generated asteroid")
	}
	selected := probe.entered.asteroids[0]
	app.engine.Send(app.world, moveTo{sessionID: sessionID, destination: selected.Position, at: time.Now().Add(-time.Minute)})
	asteroidID := selected.ID
	app.engine.Send(app.world, selectTarget{sessionID: sessionID, asteroidID: asteroidID})
	app.engine.Send(app.world, startMining{sessionID: sessionID})
	wantPlayerMining(t, probe.mining, func(update PlayerMiningUpdate) bool {
		return update.TargetID == asteroidID && update.MiningIntent && update.MiningActive
	}, "mining before cell unload")

	app.engine.Send(app.world, moveTo{sessionID: sessionID, destination: movement.Point{X: selected.Position.X + 10000, Y: selected.Position.Y}, at: time.Now().Add(-time.Minute)})
	wantPlayerMining(t, probe.mining, func(update PlayerMiningUpdate) bool {
		return update.TargetID == asteroidID && update.MiningIntent && !update.MiningActive
	}, "mining pause on cell unload")
}

func TestAsteroidInterestCrossesCellsAndRevisitsStableField(t *testing.T) {
	config := DefaultConfig()
	config.Interest.NearRadius = 150
	config.Interest.FarRadius = 150
	config.World.CellSize = 100
	config.World.PrefetchMargin = 0
	config.World.UnloadCooldown = time.Millisecond
	app, err := NewWithSnapshot(config, snapshotWithStaticGeneratedFields(t, 10000))
	if err != nil {
		t.Fatal(err)
	}
	startTestApplication(t, app)
	probe := connectWorldProbe(t, app, "cell-travel", "cell-travel")
	sessionID := probe.entered.state.Identity.SessionID
	var first AsteroidUpdate
	for _, asteroid := range probe.entered.asteroids {
		if asteroid.CellOrigin == (movement.Point{}) {
			first = AsteroidUpdate{Asteroid: asteroid}
			break
		}
	}
	if first.Asteroid.ID == "" {
		t.Fatalf("initial interest lacked a generated asteroid in cell x=0: %+v", probe.entered.asteroids)
	}

	move := func(x float64) {
		t.Helper()
		destination := movement.Point{X: x, Y: 50}
		app.engine.Send(app.world, moveTo{
			sessionID:   sessionID,
			destination: destination,
			at:          time.Now(),
		})
		deadline := time.Now().Add(5 * time.Second)
		var latest movement.State
		for time.Now().Before(deadline) {
			reply := make(chan movement.State, 1)
			app.engine.Send(app.world, inspectShipMovement{shipID: probe.entered.state.World.PlayerShipID, reply: reply})
			latest = (<-reply).At(time.Now())
			if latest.Position == destination && latest.Speed == 0 {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("ship did not reach generated-field destination %+v; latest=%+v", destination, latest)
	}
	waitForCellAsteroid := func(wantCellX float64, wantID string) AsteroidUpdate {
		t.Helper()
		deadline := time.After(5 * time.Second)
		for {
			select {
			case update := <-probe.asteroidUpdates:
				if update.Asteroid.CellOrigin.X == wantCellX && (wantID == "" || update.Asteroid.ID == wantID) {
					return update
				}
			case <-deadline:
				t.Fatalf("generated asteroid in cell x=%v did not enter interest", wantCellX)
			}
		}
	}
	waitForLeave := func(wantID string) {
		t.Helper()
		deadline := time.After(5 * time.Second)
		for {
			select {
			case update := <-probe.leaves:
				if update.EntityID == wantID {
					return
				}
			case <-deadline:
				t.Fatalf("asteroid %q did not leave interest", wantID)
			}
		}
	}

	move(550)
	second := waitForCellAsteroid(500, "")
	if second.Asteroid.FieldID == first.Asteroid.FieldID {
		t.Fatalf("successive cells shared field id %q", first.Asteroid.FieldID)
	}
	waitForLeave(first.Asteroid.ID)

	move(1050)
	waitForCellAsteroid(1000, "")
	waitForLeave(second.Asteroid.ID)
	move(50)
	revisited := waitForCellAsteroid(0, first.Asteroid.ID)
	if revisited.Asteroid.ID != first.Asteroid.ID || revisited.Asteroid.FieldID != first.Asteroid.FieldID {
		t.Fatalf("revisited asteroid = %q/%q, want %q/%q", revisited.Asteroid.ID, revisited.Asteroid.FieldID, first.Asteroid.ID, first.Asteroid.FieldID)
	}
}

func asteroidIDForTemplate(t *testing.T, asteroids []mining.Asteroid, templateID string) string {
	t.Helper()
	for _, asteroid := range asteroids {
		if asteroid.TemplateID == templateID {
			return asteroid.ID
		}
	}
	t.Fatalf("asteroid template %q not found in %+v", templateID, asteroids)
	return ""
}

func wantPlayerMining(t *testing.T, updates <-chan PlayerMiningUpdate, matches func(PlayerMiningUpdate) bool, label string) {
	t.Helper()
	deadline := time.After(time.Second)
	var last PlayerMiningUpdate
	for {
		select {
		case update := <-updates:
			last = update
			if matches(update) {
				return
			}
		case <-deadline:
			t.Fatalf("timed out waiting for %s; last update = %+v", label, last)
		}
	}
}

func wantSharedMining(t *testing.T, updates <-chan MiningStateUpdate, active bool) {
	t.Helper()
	select {
	case update := <-updates:
		if update.Active != active {
			t.Fatalf("shared mining = %+v", update)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for shared mining")
	}
}

func wantAsteroid(t *testing.T, updates <-chan AsteroidUpdate, matches func(AsteroidUpdate) bool, label string) {
	t.Helper()
	deadline := time.After(time.Second)
	for {
		select {
		case update := <-updates:
			if matches(update) {
				return
			}
		case <-deadline:
			t.Fatalf("timed out waiting for %s", label)
		}
	}
}

func TestExactDistanceAndLeaveHysteresis(t *testing.T) {
	config := DefaultConfig().Interest
	config.FarRadius = 100
	config.LeaveHysteresis = .10
	for _, test := range []struct {
		name       string
		distance   float64
		interested bool
		want       bool
	}{
		{"entry boundary", 100, false, true},
		{"candidate outside circle", 100.01, false, false},
		{"retained in hysteresis", 110, true, true},
		{"leave beyond hysteresis", 110.01, true, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := relevantAtDistance(test.distance, test.interested, config); got != test.want {
				t.Fatalf("relevantAtDistance() = %v, want %v", got, test.want)
			}
		})
	}
}

func TestNearAndFarTierCadencesAreIndependent(t *testing.T) {
	config := DefaultConfig().Interest
	config.NearUpdateEveryTicks = 2
	config.FarUpdateEveryTicks = 3
	if !updateDue(relevanceNear, 2, config) || updateDue(relevanceFar, 2, config) {
		t.Fatal("tick 2 did not select only the configured near tier")
	}
	if updateDue(relevanceNear, 3, config) || !updateDue(relevanceFar, 3, config) {
		t.Fatal("tick 3 did not select only the configured far tier")
	}
}

func TestInterestEnterUnchangedAndLeaveMembership(t *testing.T) {
	config := DefaultConfig()
	config.Interest.NearRadius = 1000
	config.Interest.FarRadius = 2000
	app := startedTestApplicationWithConfig(t, config)
	first := connectWorldProbe(t, app, "membership-first", "membership-first")
	second := connectWorldProbe(t, app, "membership-second", "membership-second")
	secondShip := second.entered.state.World.PlayerShipID

	select {
	case update := <-first.updates:
		if update.ShipID != secondShip {
			t.Fatalf("entered ship = %q", update.ShipID)
		}
	case <-time.After(time.Second):
		t.Fatal("interest entry did not send complete current state")
	}
	select {
	case update := <-first.updates:
		t.Fatalf("unchanged membership emitted update: %+v", update)
	case <-time.After(150 * time.Millisecond):
	}

	app.engine.Send(app.world, moveTo{sessionID: second.entered.state.Identity.SessionID, destination: movement.Point{X: 2100}, at: time.Now().Add(-time.Minute)})
	select {
	case left := <-first.leaves:
		t.Fatalf("ship left inside hysteresis: %+v", left)
	case <-time.After(150 * time.Millisecond):
	}
	app.engine.Send(app.world, moveTo{sessionID: second.entered.state.Identity.SessionID, destination: movement.Point{X: 2201}, at: time.Now().Add(-time.Minute)})
	select {
	case left := <-first.leaves:
		if left.EntityID != secondShip {
			t.Fatalf("left entity = %q", left.EntityID)
		}
	case <-time.After(time.Second):
		t.Fatal("interest leave was not emitted beyond hysteresis")
	}
}

func TestReconnectTransfersAuthorityAndSendsCurrentState(t *testing.T) {
	app := startedTestApplication(t)
	old := connectWorldProbe(t, app, "reconnect-old", "same-account")
	shipID := old.entered.state.World.PlayerShipID
	app.engine.Send(app.world, moveTo{sessionID: old.entered.state.Identity.SessionID, destination: movement.Point{X: 500}, at: time.Now()})
	reconnected := connectWorldProbe(t, app, "reconnect-new", "same-account")

	select {
	case <-old.replaced:
	case <-time.After(time.Second):
		t.Fatal("old session was not replaced")
	}
	var matches []MovementUpdate
	for _, update := range reconnected.entered.movement {
		if update.ShipID == shipID {
			matches = append(matches, update)
		}
	}
	if len(matches) != 1 {
		t.Fatalf("reconnect ship snapshots = %d, want 1", len(matches))
	}
	var starterSpeed float64
	for _, ship := range old.entered.state.Content.Ships {
		if ship.ID == "starter" {
			starterSpeed = ship.Speed
			break
		}
	}
	if matches[0].State.Destination.X != 500 || matches[0].State.Speed != starterSpeed {
		t.Fatalf("reconnect state = %+v", matches[0].State)
	}
}

func TestManyColocatedPlayersHaveNoVisibilityCap(t *testing.T) {
	app := startedTestApplication(t)
	sink := app.engine.Spawn(func() actor.Receiver { return &discardWorldMessages{} }, "probe", actor.WithID("many-sink"))
	t.Cleanup(func() { app.engine.Stop(sink) })
	const existing = 300
	for i := 0; i < existing; i++ {
		app.engine.Send(app.world, enterUniverse{localIdentity: fmt.Sprintf("colocated-%d", i), session: sink})
	}
	observer := connectWorldProbe(t, app, "many-observer", "many-observer")
	if got := len(observer.entered.movement); got != existing+1 {
		t.Fatalf("colocated relevant snapshots = %d, want %d", got, existing+1)
	}
}

func TestExpiredDisconnectedShipEvictsProgressionCache(t *testing.T) {
	const accountID = "dev:expired"
	const shipID = "ship:" + accountID
	world := worldActor{
		disconnected:    map[string]time.Time{shipID: time.Now().Add(-time.Second)},
		ships:           map[string]movement.State{shipID: {}},
		shipDefinitions: map[string]string{shipID: "starter"},
		miners:          map[string]*mining.Player{shipID: {}},
		versions:        map[string]uint64{shipID: 1},
		progression:     map[string]persistence.Account{accountID: {AccountID: accountID, Credits: 10}},
		expeditions:     map[string]*expedition{shipID: {StartedAt: time.Now().Add(-time.Hour)}},
		cargoOrigins:    map[string]map[string]map[string]uint32{shipID: {"starter": {"ferrite": 1}}},
		grid:            interest.NewGrid(100),
		sessions:        make(map[string]worldSession),
	}
	world.grid.Upsert(shipID, movement.Point{})
	world.expireDisconnected(nil, time.Now())
	if _, exists := world.progression[accountID]; exists {
		t.Fatal("expired account progression remained cached")
	}
	if world.expeditions[shipID] != nil || world.cargoOrigins[shipID] != nil {
		t.Fatal("expired transient expedition state remained cached")
	}
}

func TestReconnectAfterGraceExpiryStartsDockedWithoutStaleExpedition(t *testing.T) {
	config := DefaultConfig()
	config.Interest.DisconnectGrace = 20 * time.Millisecond
	app := startedTestApplicationWithConfig(t, config)
	first := connectWorldProbe(t, app, "grace-first", "grace")
	app.engine.Send(app.world, moveTo{sessionID: first.entered.state.Identity.SessionID, destination: movement.Point{X: 10000}, at: time.Now()})
	inspectExpeditionState(t, app, first.entered.state.Identity.AccountID, false)
	app.engine.Send(app.world, leaveUniverse{sessionID: first.entered.state.Identity.SessionID})
	time.Sleep(150 * time.Millisecond)
	reconnected := connectWorldProbe(t, app, "grace-second", "grace")
	state := inspectExpeditionState(t, app, reconnected.entered.state.Identity.AccountID, true)
	if state.Account.Statistics.Expeditions != 0 {
		t.Fatalf("stale expedition recorded after expiry: %+v", state.Account.Statistics)
	}
}

func TestPersonalMapAuthoritativeFlowReconnectAndRestart(t *testing.T) {
	config := DefaultConfig()
	config.DatabasePath = filepath.Join(t.TempDir(), "personal-map.db")
	config.ExplorationTileSize = 10
	config.ContentReload = false
	snapshot, err := gamecontent.Load(resolveDevelopmentPath(config.ContentDirectory), resolveDevelopmentPath(config.ContentAssetDirectory))
	if err != nil {
		t.Fatal(err)
	}
	repository, err := persistence.OpenSQLite(context.Background(), config.DatabasePath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = repository.Close() })
	app, err := NewWithRepository(config, snapshot, repository, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	startTestApplication(t, app)
	first := connectWorldProbe(t, app, "map-first", "map-account")
	accountID := first.entered.state.Identity.AccountID
	if len(first.entered.personalMap.Tiles) != 1 || len(first.entered.personalMap.Biomes) != 1 {
		t.Fatalf("initial reveal = %+v", first.entered.personalMap)
	}

	app.engine.Send(app.world, moveTo{sessionID: first.entered.state.Identity.SessionID, destination: movement.Point{X: -15}, at: time.Now()})
	revealed := waitForPersonalMap(t, first.personalMaps, func(value exploration.Map) bool {
		return value.Knows(movement.Point{X: -15}, config.ExplorationTileSize)
	})
	if len(revealed.Tiles) != 2 {
		t.Fatalf("first adjacent negative reveal = %+v", revealed.Tiles)
	}
	// Re-entering the same tile is idempotent and produces no additional map fact.
	app.engine.Send(app.world, moveTo{sessionID: first.entered.state.Identity.SessionID, destination: movement.Point{X: -14}, at: time.Now()})
	time.Sleep(150 * time.Millisecond)

	destination := exploration.SavedCoordinate{ID: "destination", Label: "Negative tile", Point: movement.Point{X: -15}}
	marker := exploration.SavedCoordinate{ID: "marker", Label: "Station", Point: movement.Point{}}
	app.engine.Send(app.world, saveCoordinate{sessionID: first.entered.state.Identity.SessionID, kind: persistence.Destination, value: destination})
	app.engine.Send(app.world, saveCoordinate{sessionID: first.entered.state.Identity.SessionID, kind: persistence.Marker, value: marker})
	saved := waitForPersonalMap(t, first.personalMaps, func(value exploration.Map) bool {
		return value.Destinations[destination.ID] == destination && value.Markers[marker.ID] == marker
	})

	other := connectWorldProbe(t, app, "map-other", "map-other")
	if other.entered.personalMap.Knows(destination.Point, config.ExplorationTileSize) || len(other.entered.personalMap.Destinations) != 0 || len(other.entered.personalMap.Markers) != 0 {
		t.Fatalf("manually shared coordinate leaked map knowledge: %+v", other.entered.personalMap)
	}

	reconnected := connectWorldProbe(t, app, "map-reconnected", "map-account")
	if len(reconnected.entered.personalMap.Tiles) != len(saved.Tiles) || reconnected.entered.personalMap.Destinations[destination.ID] != destination || reconnected.entered.personalMap.Markers[marker.ID] != marker {
		t.Fatalf("reconnected map = %+v, want %+v", reconnected.entered.personalMap, saved)
	}
	renamedMarker := marker
	renamedMarker.Label = "Home station"
	app.engine.Send(app.world, saveCoordinate{sessionID: reconnected.entered.state.Identity.SessionID, kind: persistence.Marker, value: renamedMarker})
	app.engine.Send(app.world, deleteCoordinate{sessionID: reconnected.entered.state.Identity.SessionID, kind: persistence.Destination, id: destination.ID})
	saved = waitForPersonalMap(t, reconnected.personalMaps, func(value exploration.Map) bool {
		_, destinationExists := value.Destinations[destination.ID]
		return !destinationExists && value.Markers[marker.ID] == renamedMarker
	})

	deadline := time.Now().Add(time.Second)
	for {
		account, err := app.repository.LoadAccount(context.Background(), accountID)
		_, destinationExists := account.PersonalMap.Destinations[destination.ID]
		if err == nil && !destinationExists && account.PersonalMap.Markers[marker.ID] == renamedMarker && len(account.PersonalMap.Tiles) == len(saved.Tiles) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("personal map did not reach durable storage")
		}
		time.Sleep(10 * time.Millisecond)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	if err := app.Close(ctx); err != nil {
		cancel()
		t.Fatal(err)
	}
	cancel()

	restartedRepository, err := persistence.OpenSQLite(context.Background(), config.DatabasePath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = restartedRepository.Close() })
	restarted, err := NewWithRepository(config, snapshot, restartedRepository, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	startTestApplication(t, restarted)
	restored := connectWorldProbe(t, restarted, "map-restored", "map-account")
	if _, destinationExists := restored.entered.personalMap.Destinations[destination.ID]; len(restored.entered.personalMap.Tiles) != len(saved.Tiles) || destinationExists || restored.entered.personalMap.Markers[marker.ID] != renamedMarker {
		t.Fatalf("process-restarted map = %+v, want %+v", restored.entered.personalMap, saved)
	}
}

func waitForPersonalMap(t *testing.T, updates <-chan PersonalMapUpdate, matches func(exploration.Map) bool) exploration.Map {
	t.Helper()
	deadline := time.After(time.Second)
	for {
		select {
		case update := <-updates:
			if matches(update.Map) {
				return update.Map
			}
		case <-deadline:
			t.Fatal("personal map update did not arrive")
			return exploration.Map{}
		}
	}
}

type discardWorldMessages struct{}

func (*discardWorldMessages) Receive(*actor.Context) {}

func startedTestApplicationWithConfig(t *testing.T, config Config) *Application {
	t.Helper()
	app := NewWithConfig(config)
	if err := app.Start(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-app.Ready():
	case <-time.After(time.Second):
		t.Fatal("world did not start")
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		if err := app.Close(ctx); err != nil {
			t.Errorf("Close() error = %v", err)
		}
	})
	return app
}

func startTestApplication(t *testing.T, app *Application) {
	t.Helper()
	if err := app.Start(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-app.Ready():
	case <-time.After(time.Second):
		t.Fatal("world did not start")
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		if err := app.Close(ctx); err != nil {
			t.Errorf("Close() error = %v", err)
		}
	})
}

type probeConnection struct {
	entered         universeEntered
	personalMaps    <-chan PersonalMapUpdate
	updates         <-chan MovementUpdate
	leaves          <-chan EntityLeft
	replaced        <-chan struct{}
	mining          <-chan PlayerMiningUpdate
	sharedMining    <-chan MiningStateUpdate
	cargo           <-chan CargoUpdate
	loot            <-chan LootUpdate
	asteroidUpdates <-chan AsteroidUpdate
	progression     <-chan ProgressionUpdate
	sales           <-chan SaleResult
	purchases       <-chan PurchaseResult
	selections      <-chan ShipSelectionResult
	profiles        <-chan ProfileResult
	leaderboards    <-chan LeaderboardResult
	safeLogouts     <-chan SafeLogoutResult
	stationStates   <-chan StationStateUpdate
	summaries       <-chan ExpeditionSummaryUpdate
	insurance       <-chan InsuranceResult
	deaths          <-chan DeathNotice
}

type worldProbe struct {
	entered         chan<- universeEntered
	personalMaps    chan<- PersonalMapUpdate
	updates         chan<- MovementUpdate
	leaves          chan<- EntityLeft
	replaced        chan<- struct{}
	mining          chan<- PlayerMiningUpdate
	sharedMining    chan<- MiningStateUpdate
	cargo           chan<- CargoUpdate
	loot            chan<- LootUpdate
	asteroidUpdates chan<- AsteroidUpdate
	progression     chan<- ProgressionUpdate
	sales           chan<- SaleResult
	purchases       chan<- PurchaseResult
	selections      chan<- ShipSelectionResult
	profiles        chan<- ProfileResult
	leaderboards    chan<- LeaderboardResult
	safeLogouts     chan<- SafeLogoutResult
	stationStates   chan<- StationStateUpdate
	summaries       chan<- ExpeditionSummaryUpdate
	insurance       chan<- InsuranceResult
	deaths          chan<- DeathNotice
}

func (p *worldProbe) Receive(ctx *actor.Context) {
	switch message := ctx.Message().(type) {
	case universeEntered:
		p.entered <- message
	case PersonalMapUpdate:
		p.personalMaps <- message
	case MovementUpdate:
		p.updates <- message
	case EntityLeft:
		p.leaves <- message
	case sessionReplaced:
		p.replaced <- struct{}{}
	case PlayerMiningUpdate:
		p.mining <- message
	case MiningStateUpdate:
		p.sharedMining <- message
	case CargoUpdate:
		p.cargo <- message
	case LootUpdate:
		p.loot <- message
	case AsteroidUpdate:
		p.asteroidUpdates <- message
	case ProgressionUpdate:
		p.progression <- message
	case SaleResult:
		p.sales <- message
	case PurchaseResult:
		p.purchases <- message
	case ShipSelectionResult:
		p.selections <- message
	case ProfileResult:
		p.profiles <- message
	case LeaderboardResult:
		p.leaderboards <- message
	case SafeLogoutResult:
		p.safeLogouts <- message
	case StationStateUpdate:
		p.stationStates <- message
	case ExpeditionSummaryUpdate:
		p.summaries <- message
	case InsuranceResult:
		p.insurance <- message
	case DeathNotice:
		p.deaths <- message
	}
}

func connectWorldProbe(t *testing.T, app *Application, id, identity string) probeConnection {
	t.Helper()
	entered := make(chan universeEntered, 1)
	personalMaps := make(chan PersonalMapUpdate, 16)
	updates := make(chan MovementUpdate, 8)
	leaves := make(chan EntityLeft, 4096)
	replaced := make(chan struct{}, 1)
	mining := make(chan PlayerMiningUpdate, 32)
	sharedMining := make(chan MiningStateUpdate, 32)
	cargo := make(chan CargoUpdate, 32)
	loot := make(chan LootUpdate, 32)
	asteroidUpdates := make(chan AsteroidUpdate, 4096)
	progression := make(chan ProgressionUpdate, 8)
	sales := make(chan SaleResult, 8)
	purchases := make(chan PurchaseResult, 8)
	selections := make(chan ShipSelectionResult, 8)
	profiles := make(chan ProfileResult, 8)
	leaderboards := make(chan LeaderboardResult, 8)
	safeLogouts := make(chan SafeLogoutResult, 2)
	stationStates := make(chan StationStateUpdate, 16)
	summaries := make(chan ExpeditionSummaryUpdate, 8)
	insurance := make(chan InsuranceResult, 8)
	deaths := make(chan DeathNotice, 8)
	pid := app.engine.Spawn(func() actor.Receiver {
		return &worldProbe{entered: entered, personalMaps: personalMaps, updates: updates, leaves: leaves, replaced: replaced, mining: mining, sharedMining: sharedMining, cargo: cargo, loot: loot, asteroidUpdates: asteroidUpdates, progression: progression, sales: sales, purchases: purchases, selections: selections, profiles: profiles, leaderboards: leaderboards, safeLogouts: safeLogouts, stationStates: stationStates, summaries: summaries, insurance: insurance, deaths: deaths}
	}, "probe", actor.WithID(id))
	engine := app.engine
	t.Cleanup(func() { engine.Stop(pid) })
	app.engine.Send(app.world, enterUniverse{localIdentity: identity, session: pid})
	select {
	case state := <-entered:
		return probeConnection{entered: state, personalMaps: personalMaps, updates: updates, leaves: leaves, replaced: replaced, mining: mining, sharedMining: sharedMining, cargo: cargo, loot: loot, asteroidUpdates: asteroidUpdates, progression: progression, sales: sales, purchases: purchases, selections: selections, profiles: profiles, leaderboards: leaderboards, safeLogouts: safeLogouts, stationStates: stationStates, summaries: summaries, insurance: insurance, deaths: deaths}
	case <-time.After(time.Second):
		t.Fatal("probe did not enter universe")
		return probeConnection{}
	}
}

func TestApplicationCannotStartTwice(t *testing.T) {
	app := New()
	if err := app.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		if err := app.Close(ctx); err != nil {
			t.Errorf("cleanup Close() error = %v", err)
		}
	})

	if err := app.Start(); !errors.Is(err, ErrAlreadyStarted) {
		t.Fatalf("second Start() error = %v, want %v", err, ErrAlreadyStarted)
	}
}

func TestApplicationCloseTimeoutRetainsSingleShutdownUntilActorStops(t *testing.T) {
	app := New()
	entered := make(chan struct{})
	release := make(chan struct{})
	app.producer = func() actor.Receiver {
		return &blockingActor{
			ready:   app.ready,
			stopped: app.stopped,
			entered: entered,
			release: release,
		}
	}
	if err := app.Start(); err != nil {
		t.Fatal(err)
	}

	app.mu.Lock()
	engine := app.engine
	world := app.world
	app.mu.Unlock()
	engine.Send(world, block{})
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("blocking actor did not start processing")
	}

	timeoutCtx, cancelTimeout := context.WithTimeout(context.Background(), time.Millisecond)
	defer cancelTimeout()
	if err := app.Close(timeoutCtx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("timed Close() error = %v, want %v", err, context.DeadlineExceeded)
	}
	app.mu.Lock()
	shutdown := app.shutdown
	if app.engine == nil || app.world == nil {
		app.mu.Unlock()
		t.Fatal("live actor references were cleared before shutdown completed")
	}
	app.mu.Unlock()

	close(release)
	select {
	case <-app.closed:
	case <-time.After(time.Second):
		t.Fatal("application did not release references after the actor stopped")
	}
	retryCtx, cancelRetry := context.WithTimeout(context.Background(), time.Second)
	defer cancelRetry()
	if err := app.Close(retryCtx); err != nil {
		t.Fatalf("retry Close() error = %v", err)
	}
	app.mu.Lock()
	defer app.mu.Unlock()
	if app.shutdown != shutdown {
		t.Fatal("Close started more than one shutdown operation")
	}
	if app.engine != nil || app.world != nil {
		t.Fatal("actor references remained after shutdown completed")
	}
	if pid := engine.Registry.GetPID("world", "root"); pid != nil {
		t.Fatalf("WorldActor remained registered after shutdown: %v", pid)
	}
}

func TestConfigValidation(t *testing.T) {
	if err := DefaultConfig().Validate(); err != nil {
		t.Fatalf("default config is invalid: %v", err)
	}
	if err := (Config{}).Validate(); err == nil {
		t.Fatal("zero shutdown timeout unexpectedly passed validation")
	}
	config := DefaultConfig()
	config.CompatibilityVersion = 0
	if err := config.Validate(); err == nil {
		t.Fatal("zero compatibility version unexpectedly passed validation")
	}
	config = DefaultConfig()
	config.World.CellSize = 0
	if err := config.Validate(); err == nil {
		t.Fatal("zero world cell size unexpectedly passed validation")
	}
	config = DefaultConfig()
	config.ExplorationTileSize = 0
	if err := config.Validate(); err == nil {
		t.Fatal("zero exploration tile size unexpectedly passed validation")
	}
	config = DefaultConfig()
	config.Interest.CellSize = 17
	config.ExplorationTileSize = 91
	if err := config.Validate(); err != nil {
		t.Fatalf("independently configured grids rejected: %v", err)
	}
	config = DefaultConfig()
	config.Production = true
	if err := config.Validate(); err == nil || !strings.Contains(err.Error(), "Steam") {
		t.Fatalf("production DevAuth error = %v", err)
	}
	config.IdentityProvider = &session.SteamProvider{AppID: 480, PublisherKey: "secret", Identity: "spaceminer-production"}
	config.ContentReload = false
	config.MetricsListenAddress = ""
	config.DatabasePath = filepath.Join(t.TempDir(), "spaceminer.db")
	if err := config.Validate(); err != nil {
		t.Fatalf("valid production config rejected: %v", err)
	}
	config.ContentReload = true
	if err := config.Validate(); err == nil || !strings.Contains(err.Error(), "watchers") {
		t.Fatalf("production watcher error = %v", err)
	}
}

type block struct{}

type blockingActor struct {
	ready   chan<- struct{}
	stopped chan<- struct{}
	entered chan<- struct{}
	release <-chan struct{}
}

func (a *blockingActor) Receive(ctx *actor.Context) {
	switch ctx.Message().(type) {
	case actor.Started:
		close(a.ready)
	case block:
		close(a.entered)
		<-a.release
	case actor.Stopped:
		close(a.stopped)
	}
}

func TestDockedHullRepairsOverTime(t *testing.T) {
	app := startedTestApplication(t)
	probe := connectWorldProbe(t, app, "repair", "repair")
	sessionID := probe.entered.state.Identity.SessionID
	accountID := probe.entered.state.Identity.AccountID
	shipID := probe.entered.state.World.PlayerShipID
	app.engine.Send(app.world, moveTo{sessionID: sessionID, destination: movement.Point{X: 120}, at: time.Now().Add(-time.Second)})
	inspectExpeditionState(t, app, accountID, false)
	app.engine.Send(app.world, setShipCondition{shipID: shipID, hull: 10, energy: 100})
	world := app.activator.Active().Public().World
	app.engine.Send(app.world, moveTo{sessionID: sessionID, destination: movement.Point{X: world.StationX, Y: world.StationY}, at: time.Now().Add(-time.Minute)})
	docked := inspectExpeditionState(t, app, accountID, true)
	// Hull must not be instantly restored; repair is over time.
	if docked.Hull >= docked.MaxHull {
		t.Fatalf("hull restored instantly on docking: %v/%v", docked.Hull, docked.MaxHull)
	}
	if docked.Hull < 10 {
		t.Fatalf("hull fell below seeded value: %v (seeded 10)", docked.Hull)
	}
	// Hull must strictly increase between samples while docked.
	previous := docked.Hull
	var increased bool
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		state := inspectExpeditionState(t, app, accountID, true)
		if state.Hull > previous {
			increased = true
		}
		if state.Hull == state.MaxHull {
			if !increased {
				t.Fatal("hull reached max without observable intermediate increase (possible instant repair regression)")
			}
			return
		}
		previous = state.Hull
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("hull did not reach maximum while docked")
}

func TestDockedHullRepairSurvivesWorldActorRecovery(t *testing.T) {
	app := startedTestApplication(t)
	probe := connectWorldProbe(t, app, "repair-recovery", "repair-recovery")
	sessionID := probe.entered.state.Identity.SessionID
	accountID := probe.entered.state.Identity.AccountID
	shipID := probe.entered.state.World.PlayerShipID
	world := app.activator.Active().Public().World
	// Return to station with damaged hull.
	app.engine.Send(app.world, moveTo{sessionID: sessionID, destination: movement.Point{X: world.StationX, Y: world.StationY}, at: time.Now().Add(-time.Minute)})
	app.engine.Send(app.world, setShipCondition{shipID: shipID, hull: 10, energy: 100})
	docked := inspectExpeditionState(t, app, accountID, true)
	if docked.Hull >= docked.MaxHull {
		t.Fatalf("hull unexpectedly at max before repair: %v/%v", docked.Hull, docked.MaxHull)
	}
	// Force a recovery snapshot capturing the partial repair state.
	done := make(chan struct{})
	app.engine.Send(app.world, forceRecoverySnapshot{done: done})
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("recovery snapshot was not taken")
	}
	// Panic the world actor to trigger recovery.
	app.engine.Send(app.world, panicWorldActor{})
	// After recovery, the ship should still be docked and repair should
	// continue from the snapshot state, eventually reaching max hull.
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		state := inspectExpeditionState(t, app, accountID, true)
		if state.Hull == state.MaxHull {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("hull did not reach maximum after world actor recovery")
}
