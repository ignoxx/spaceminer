package server

import (
	"time"

	"github.com/anthdm/hollywood/actor"
	"github.com/ignoxx/spaceminer/internal/mining"
	"github.com/ignoxx/spaceminer/internal/movement"
	"github.com/ignoxx/spaceminer/internal/persistence"
)

// worldRecoverySnapshot is immutable after it crosses the actor boundary.
// It deliberately contains live in-process state only; SQLite remains the
// authority for permanent progression after a process failure.
type worldRecoverySnapshot struct {
	TakenAt            time.Time
	LastRadiationAt    time.Time
	LastRepairAt       time.Time
	DurableSequence    uint64
	NextSession        uint64
	Ships              map[string]movement.State
	ShipDefinitions    map[string]string
	Sessions           map[string]worldSession
	Accounts           map[string]string
	AuthoritySequences map[string]uint64
	Disconnected       map[string]time.Time
	Versions           map[string]uint64
	Progression        map[string]persistence.Account
	Miners             map[string]*mining.Player
	Expeditions        map[string]*expedition
	CargoOrigins       map[string]map[string]map[string]uint32
	Autopilot          map[string]string
	Asteroids          map[string]*mining.Asteroid
}

type storeWorldRecoverySnapshot struct {
	snapshot            worldRecoverySnapshot
	preserveProgression map[string]struct{}
	replyTo             *actor.PID
	done                chan<- struct{}
	worldMetrics        *serverMetrics
}
type loadWorldRecoverySnapshot struct {
	replyTo      *actor.PID
	worldMetrics *serverMetrics
}
type loadedWorldRecoverySnapshot struct {
	snapshot worldRecoverySnapshot
	found    bool
}
type durabilityPatch struct {
	sequence uint64
	account  persistence.Account
}

type recoveryActor struct {
	snapshot        worldRecoverySnapshot
	found           bool
	durableSequence uint64
	durableAccounts map[string]persistence.Account
}

func newRecoveryActor() actor.Producer {
	return func() actor.Receiver { return &recoveryActor{durableAccounts: make(map[string]persistence.Account)} }
}

func (a *recoveryActor) Receive(ctx *actor.Context) {
	switch message := ctx.Message().(type) {
	case storeWorldRecoverySnapshot:
		a.snapshot, a.found = message.snapshot, true
		mergeDurableProgression(&a.snapshot, a.durableAccounts, message.preserveProgression)
		a.snapshot.DurableSequence = a.durableSequence
		if message.replyTo != nil {
			sendWorld(ctx, message.replyTo, message.worldMetrics, recoverySnapshotStored{done: message.done})
		}
	case durabilityPatch:
		if message.sequence > a.durableSequence {
			a.durableSequence = message.sequence
			a.durableAccounts[message.account.AccountID] = message.account.Clone()
		}
	case loadWorldRecoverySnapshot:
		snapshot := cloneRecoverySnapshot(a.snapshot)
		for id, account := range a.durableAccounts {
			snapshot.Progression[id] = account.Clone()
		}
		snapshot.DurableSequence = a.durableSequence
		sendWorld(ctx, message.replyTo, message.worldMetrics, loadedWorldRecoverySnapshot{snapshot: snapshot, found: a.found})
	}
}

func mergeDurableProgression(snapshot *worldRecoverySnapshot, durable map[string]persistence.Account, preserve map[string]struct{}) {
	for id, account := range durable {
		if _, newerLiveTransition := preserve[id]; newerLiveTransition {
			continue
		}
		snapshot.Progression[id] = account.Clone()
	}
}

func cloneRecoverySnapshot(s worldRecoverySnapshot) worldRecoverySnapshot {
	r := s
	r.Ships = cloneMap(s.Ships)
	r.ShipDefinitions = cloneMap(s.ShipDefinitions)
	r.Accounts = cloneMap(s.Accounts)
	r.AuthoritySequences = cloneMap(s.AuthoritySequences)
	r.Disconnected = cloneMap(s.Disconnected)
	r.Versions = cloneMap(s.Versions)
	r.Autopilot = cloneMap(s.Autopilot)
	r.Asteroids = make(map[string]*mining.Asteroid, len(s.Asteroids))
	for id, asteroid := range s.Asteroids {
		value := *asteroid
		if asteroid.Orbit != nil {
			orbit := *asteroid.Orbit
			value.Orbit = &orbit
		}
		r.Asteroids[id] = &value
	}
	r.Sessions = make(map[string]worldSession, len(s.Sessions))
	for id, session := range s.Sessions {
		session.interest, session.lastPublished, session.asteroids = cloneMap(session.interest), cloneMap(session.lastPublished), cloneMap(session.asteroids)
		r.Sessions[id] = session
	}
	r.Progression = make(map[string]persistence.Account, len(s.Progression))
	for id, account := range s.Progression {
		r.Progression[id] = account.Clone()
	}
	r.Miners = make(map[string]*mining.Player, len(s.Miners))
	for id, player := range s.Miners {
		value := *player
		value.Cargo = cloneMap(player.Cargo)
		r.Miners[id] = &value
	}
	r.Expeditions = make(map[string]*expedition, len(s.Expeditions))
	for id, value := range s.Expeditions {
		copy := *value
		copy.Extracted = cloneMap(value.Extracted)
		r.Expeditions[id] = &copy
	}
	r.CargoOrigins = make(map[string]map[string]map[string]uint32, len(s.CargoOrigins))
	for ship, resources := range s.CargoOrigins {
		r.CargoOrigins[ship] = make(map[string]map[string]uint32, len(resources))
		for resource, origins := range resources {
			r.CargoOrigins[ship][resource] = cloneMap(origins)
		}
	}
	return r
}

func cloneMap[K comparable, V any](source map[K]V) map[K]V {
	result := make(map[K]V, len(source))
	for key, value := range source {
		result[key] = value
	}
	return result
}
