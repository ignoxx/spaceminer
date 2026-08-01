package server

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/anthdm/hollywood/actor"
	"github.com/coder/websocket"
	"github.com/ignoxx/spaceminer/internal/persistence"
	"github.com/ignoxx/spaceminer/internal/protocol"
	"github.com/ignoxx/spaceminer/internal/session"
)

const (
	// One healthy session must absorb a full 100-player discrete-event burst
	// (for example colocated mining transitions) while its writer drains. The
	// queue remains strictly bounded and the existing timeout still disconnects
	// a client that cannot drain this headroom.
	sessionEssentialCapacity = 512
	sessionMovementCapacity  = 256
	// The release gate measures the in-flight writer plus both bounded queues.
	// Keep that complete path strictly below the 512-message budget.
	sessionOutboundCapacity = 511
	serverPingInterval      = 10 * time.Second
	serverPongTimeout       = 30 * time.Second
	sessionWriteTimeout     = 5 * time.Second
)

type spawnSession struct {
	connection           *websocket.Conn
	compatibilityVersion uint64
	logger               *slog.Logger
	sequence             uint64
}

type sessionSupervisor struct {
	world               *actor.PID
	chat                *actor.PID
	identityProvider    session.IdentityProvider
	nextSession         uint64
	metrics             *serverMetrics
	explorationTileSize float64
}

func newSessionSupervisor(world, chat *actor.PID, identityProvider session.IdentityProvider, metrics *serverMetrics, explorationTileSize float64) actor.Producer {
	return func() actor.Receiver {
		return &sessionSupervisor{world: world, chat: chat, identityProvider: identityProvider, metrics: metrics, explorationTileSize: explorationTileSize}
	}
}

func (s *sessionSupervisor) Receive(ctx *actor.Context) {
	if request, ok := ctx.Message().(spawnSession); ok {
		s.nextSession++
		ctx.SpawnChild(newSessionActor(request.connection, s.world, s.chat, s.identityProvider, request.compatibilityVersion, s.nextSession, request.logger, s.metrics, s.explorationTileSize), "connection", actor.WithID(fmt.Sprintf("%d", s.nextSession)))
	}
}

type sessionPhase uint8

const (
	sessionAwaitingHello sessionPhase = iota
	sessionAwaitingAuth
	sessionAwaitingWorld
	sessionAwaitingChat
	sessionLive
)

type inboundFrame struct{ data []byte }
type sessionIOFailed struct{ err error }
type outboundFrame struct{ payload []byte }
type outboundWritten struct{}
type authenticationCompleted struct {
	identity session.Identity
	err      error
}

type sessionActor struct {
	connection           *websocket.Conn
	world                *actor.PID
	chat                 *actor.PID
	identityProvider     session.IdentityProvider
	sequence             uint64
	compatibilityVersion uint64
	logger               *slog.Logger
	phase                sessionPhase
	sessionID            string
	outbound             chan outboundFrame
	essential            [][]byte
	movement             map[string][]byte
	writerBusy           bool
	cancelIO             context.CancelFunc
	metrics              *serverMetrics
	explorationTileSize  float64
	inputEnabled         []byte
	safeLoggedOut        bool
	closeAfterDrain      bool
}

func newSessionActor(connection *websocket.Conn, world, chat *actor.PID, identityProvider session.IdentityProvider, compatibilityVersion, sequence uint64, logger *slog.Logger, metrics *serverMetrics, explorationTileSize float64) actor.Producer {
	return func() actor.Receiver {
		return &sessionActor{
			connection: connection, world: world, chat: chat, identityProvider: identityProvider, compatibilityVersion: compatibilityVersion, sequence: sequence, logger: logger,
			outbound: make(chan outboundFrame, 1), movement: make(map[string][]byte), metrics: metrics, explorationTileSize: explorationTileSize,
		}
	}
}

func (s *sessionActor) Receive(ctx *actor.Context) {
	switch message := ctx.Message().(type) {
	case actor.Started:
		s.metrics.activeSessions.Add(1)
		ioCtx, cancel := context.WithCancel(context.Background())
		s.cancelIO = cancel
		go s.readPump(ioCtx, ctx.Engine(), ctx.PID())
		go s.writePump(ioCtx, ctx.Engine(), ctx.PID())
		go s.livenessPump(ioCtx, ctx.Engine(), ctx.PID())
	case inboundFrame:
		s.handleInbound(ctx, message.data)
	case authenticationCompleted:
		if message.err != nil {
			s.reject(ctx, "authentication rejected: "+message.err.Error())
			return
		}
		sendWorld(ctx, s.world, s.metrics, enterUniverse{identity: message.identity, authSequence: s.sequence, session: ctx.PID()})
	case universeEntered:
		s.sessionID = message.state.Identity.SessionID
		s.phase = sessionAwaitingChat
		initial, err := protocol.MarshalInitialState(message.state)
		entities := make([]protocol.EntityMovement, len(message.movement))
		for i, update := range message.movement {
			entities[i] = protocol.EntityMovement{EntityID: update.ShipID, ShipDefinitionID: update.ShipDefinitionID, Title: update.Title, State: update.State, Mode: update.Mode, SavedDestinationID: update.SavedDestinationID}
		}
		miningUpdates := make([]protocol.MiningUpdate, len(message.activeMining))
		for i, update := range message.activeMining {
			miningUpdates[i] = protocol.MiningUpdate{ShipID: update.ShipID, AsteroidID: update.AsteroidID, Active: update.Active}
		}
		snapshot, snapshotErr := protocol.MarshalWorldInterestSnapshot(entities, message.asteroids, miningUpdates)
		playerMining, miningErr := protocol.MarshalPlayerMining(protocol.PlayerMiningState{TargetID: message.mining.TargetID, MiningIntent: message.mining.MiningIntent, MiningActive: message.mining.MiningActive, Energy: message.mining.Energy, Hull: message.mining.Hull, MaxHull: message.mining.MaxHull, MaxEnergy: message.mining.MaxEnergy, Radiation: message.mining.Radiation})
		cargo, cargoErr := protocol.MarshalCargo(message.cargo.Used, message.cargo.Capacity, message.cargo.Items)
		progression, progressionErr := protocol.MarshalProgression(message.progression.Credits, message.progression.LifetimeScore)
		personalMap, mapErr := protocol.MarshalPersonalMap(message.personalMap, s.explorationTileSize)
		if err != nil || snapshotErr != nil || miningErr != nil || cargoErr != nil || progressionErr != nil || mapErr != nil {
			s.stop(ctx, websocket.StatusInternalError, "could not encode initial state")
			return
		}
		ordered := append(initial[:len(initial)-1:len(initial)-1], snapshot, playerMining, cargo, progression, personalMap)
		if !s.enqueueEssential(ordered...) {
			s.stop(ctx, websocket.StatusInternalError, "could not encode initial state")
			return
		}
		s.inputEnabled = initial[len(initial)-1]
		ctx.Send(s.chat, joinChat{identity: message.state.Identity, session: ctx.PID()})
		s.flushOutbound()
		s.logger.Info("development player entered universe", "account_id", message.state.Identity.AccountID, "session_id", s.sessionID)
	case worldRecoveryStarted:
		payload, err := protocol.MarshalRecoveryStarted()
		if err != nil || !s.enqueueEssential(payload) {
			s.stop(ctx, websocket.StatusInternalError, "could not queue recovery start")
		}
	case worldResynchronized:
		entities := make([]protocol.EntityMovement, len(message.movement))
		for i, update := range message.movement {
			entities[i] = protocol.EntityMovement{EntityID: update.ShipID, ShipDefinitionID: update.ShipDefinitionID, Title: update.Title, State: update.State, Mode: update.Mode, SavedDestinationID: update.SavedDestinationID}
		}
		miningUpdates := make([]protocol.MiningUpdate, len(message.activeMining))
		for i, update := range message.activeMining {
			miningUpdates[i] = protocol.MiningUpdate{ShipID: update.ShipID, AsteroidID: update.AsteroidID, Active: update.Active}
		}
		payload, err := protocol.MarshalRecoverySnapshot(entities, message.asteroids, miningUpdates, protocol.PlayerMiningState{TargetID: message.mining.TargetID, MiningIntent: message.mining.MiningIntent, MiningActive: message.mining.MiningActive, Energy: message.mining.Energy, Hull: message.mining.Hull, MaxHull: message.mining.MaxHull, MaxEnergy: message.mining.MaxEnergy, Radiation: message.mining.Radiation}, message.cargo.Used, message.cargo.Capacity, message.cargo.Items, message.progression.Credits, message.progression.LifetimeScore, message.personalMap, s.explorationTileSize)
		if err != nil || !s.enqueueEssential(payload) {
			s.stop(ctx, websocket.StatusInternalError, "could not queue recovery snapshot")
		}
	case chatJoined:
		payload, err := protocol.MarshalChatHistory(message.history)
		if err != nil || !s.enqueueEssential(payload, s.inputEnabled) {
			s.stop(ctx, websocket.StatusInternalError, "could not queue chat history")
			return
		}
		permissions, err := protocol.MarshalChatPermissions(message.administrator)
		if err != nil || !s.enqueueEssential(permissions) {
			s.stop(ctx, websocket.StatusInternalError, "could not queue chat permissions")
			return
		}
		s.inputEnabled = nil
		s.phase = sessionLive
	case ChatMessageUpdate:
		payload, err := protocol.MarshalChatMessage(message.Message)
		if err != nil || !s.enqueueEssential(payload) {
			s.stop(ctx, websocket.StatusInternalError, "could not queue chat message")
		}
	case ChatRejected:
		payload, err := protocol.MarshalChatRejected(message.Reason)
		if err != nil || !s.enqueueEssential(payload) {
			s.stop(ctx, websocket.StatusInternalError, "could not queue chat rejection")
		}
	case MiningCommandRejected:
		payload, err := protocol.MarshalMiningCommandRejected(message.Reason)
		if err != nil || !s.enqueueEssential(payload) {
			s.stop(ctx, websocket.StatusInternalError, "could not queue mining command rejection")
		}
	case ActiveMutesUpdate:
		payload, err := protocol.MarshalActiveMutes(message.Mutes)
		if err != nil || !s.enqueueEssential(payload) {
			s.stop(ctx, websocket.StatusInternalError, "could not queue active mutes")
		}
	case universeEntryRejected:
		s.reject(ctx, "DevAuth rejected: "+message.reason)
	case MovementUpdate:
		s.enqueueMovement(message)
		s.flushOutbound()
	case EntityLeft:
		payload, err := protocol.MarshalEntityLeft(message.EntityID)
		if err != nil || !s.enqueueEssential(payload) {
			s.stop(ctx, websocket.StatusInternalError, "could not queue interest leave")
		}
	case publicContentUpdated:
		payload, err := protocol.MarshalPublicContent(message.content)
		if err != nil || !s.enqueueEssential(payload) {
			s.stop(ctx, websocket.StatusInternalError, "could not queue public content update")
		}
	case AsteroidUpdate:
		payload, err := protocol.MarshalAsteroid(&message.Asteroid)
		if err != nil || !s.enqueueEssential(payload) {
			s.stop(ctx, websocket.StatusInternalError, "could not queue asteroid update")
		}
	case PlayerMiningUpdate:
		payload, err := protocol.MarshalPlayerMining(protocol.PlayerMiningState{TargetID: message.TargetID, MiningIntent: message.MiningIntent, MiningActive: message.MiningActive, Energy: message.Energy, Hull: message.Hull, MaxHull: message.MaxHull, MaxEnergy: message.MaxEnergy, Radiation: message.Radiation})
		if err != nil || !s.enqueueEssential(payload) {
			s.stop(ctx, websocket.StatusInternalError, "could not queue private mining update")
		}
	case MiningStateUpdate:
		payload, err := protocol.MarshalMining(protocol.MiningUpdate{ShipID: message.ShipID, AsteroidID: message.AsteroidID, Active: message.Active})
		if err != nil || !s.enqueueEssential(payload) {
			s.stop(ctx, websocket.StatusInternalError, "could not queue shared mining update")
		}
	case CargoUpdate:
		payload, err := protocol.MarshalCargo(message.Used, message.Capacity, message.Items)
		if err != nil || !s.enqueueEssential(payload) {
			s.stop(ctx, websocket.StatusInternalError, "could not queue cargo update")
		}
	case LootUpdate:
		payload, err := protocol.MarshalLoot(message.Extracted)
		if err != nil || !s.enqueueEssential(payload) {
			s.stop(ctx, websocket.StatusInternalError, "could not queue loot update")
		}
	case ProgressionUpdate:
		payload, err := protocol.MarshalProgression(message.Credits, message.LifetimeScore)
		if err != nil || !s.enqueueEssential(payload) {
			s.stop(ctx, websocket.StatusInternalError, "could not queue progression update")
		}
	case ProgressNotificationUpdate:
		payload, err := protocol.MarshalProgressNotification(message.ID, message.Kind, message.Label)
		if err != nil || !s.enqueueEssential(payload) {
			s.stop(ctx, websocket.StatusInternalError, "could not queue progress notification")
		}
	case StationStateUpdate:
		payload, err := protocol.MarshalStationState(message.Docked, message.Account, message.Achievements)
		if err != nil || !s.enqueueEssential(payload) {
			s.stop(ctx, websocket.StatusInternalError, "could not queue station state")
		}
	case ExpeditionSummaryUpdate:
		payload, err := protocol.MarshalExpeditionSummary(message.Summary)
		if err != nil || !s.enqueueEssential(payload) {
			s.stop(ctx, websocket.StatusInternalError, "could not queue expedition summary")
		}
	case SaleResult:
		payload, err := protocol.MarshalSaleResult(message.Accepted, message.Reason, message.OperationID, message.CreditsEarned, message.Credits, message.LifetimeScore)
		if err != nil || !s.enqueueEssential(payload) {
			s.stop(ctx, websocket.StatusInternalError, "could not queue sale result")
		}
	case PurchaseResult:
		payload, err := protocol.MarshalPurchaseResult(message.Accepted, message.Reason, message.OperationID, message.ShipID, message.Cost, message.Credits)
		if err != nil || !s.enqueueEssential(payload) {
			s.stop(ctx, websocket.StatusInternalError, "could not queue purchase result")
		}
	case InsuranceResult:
		payload, err := protocol.MarshalInsuranceResult(message.Accepted, message.Reason, message.OperationID, message.ShipID, message.Cost, message.Credits, message.Insured)
		if err != nil || !s.enqueueEssential(payload) {
			s.stop(ctx, websocket.StatusInternalError, "could not queue insurance result")
		}
	case DeathNotice:
		payload, err := protocol.MarshalDeathNoticeWithStatistics(message.ShipID, message.Recovered, message.CargoLost, message.ReplacementShipID, message.RecoveryHull, message.RecoveryEnergy, message.Reason, message.ShipStatistics)
		if err != nil || !s.enqueueEssential(payload) {
			s.stop(ctx, websocket.StatusInternalError, "could not queue death notice")
		}
	case ShipSelectionResult:
		payload, err := protocol.MarshalShipSelectionResult(message.Accepted, message.Reason, message.ShipID)
		if err != nil || !s.enqueueEssential(payload) {
			s.stop(ctx, websocket.StatusInternalError, "could not queue ship selection result")
		}
	case TitleSelectionResult:
		payload, err := protocol.MarshalTitleSelectionResult(message.Accepted, message.Reason, message.Title)
		if err != nil || !s.enqueueEssential(payload) {
			s.stop(ctx, websocket.StatusInternalError, "could not queue title selection result")
		}
	case SafeLogoutResult:
		payload, err := protocol.MarshalSafeLogoutResult(message.Accepted, message.Reason)
		if err != nil || !s.enqueueEssential(payload) {
			s.stop(ctx, websocket.StatusInternalError, "could not queue safe logout result")
			return
		}
		if message.Accepted {
			s.safeLoggedOut = true
			s.closeAfterDrain = true
		}
	case ProfileResult:
		payload, err := protocol.MarshalProfile(message.Profile, message.RequestID)
		if err != nil || !s.enqueueEssential(payload) {
			s.stop(ctx, websocket.StatusInternalError, "could not queue profile")
		}
	case LeaderboardResult:
		payload, err := protocol.MarshalLeaderboard(message.Category, message.Ranks, message.RequesterAccountID)
		if err != nil || !s.enqueueEssential(payload) {
			s.stop(ctx, websocket.StatusInternalError, "could not queue leaderboard")
		}
	case PersonalMapUpdate:
		payload, err := protocol.MarshalPersonalMap(message.Map, s.explorationTileSize)
		if err != nil || !s.enqueueEssential(payload) {
			s.stop(ctx, websocket.StatusInternalError, "could not queue personal map update")
		}
	case sessionReplaced:
		s.stop(ctx, websocket.StatusPolicyViolation, "session replaced by a newer connection")
	case outboundWritten:
		s.outboundWriteCompleted()
		if s.closeAfterDrain && !s.writerBusy && len(s.essential) == 0 && len(s.movement) == 0 {
			s.stop(ctx, websocket.StatusNormalClosure, "safe logout complete")
		}
	case sessionIOFailed:
		if message.err != nil {
			s.logger.Debug("session connection ended", "err", message.err)
		}
		ctx.Engine().Stop(ctx.PID())
	case actor.Stopped:
		s.metrics.activeSessions.Add(-1)
		s.metrics.observeSessionQueue(-int64(len(s.essential) + len(s.movement) + boolInt(s.writerBusy)))
		if s.cancelIO != nil {
			s.cancelIO()
		}
		_ = s.connection.Close(websocket.StatusNormalClosure, "session stopped")
		if s.sessionID != "" && !s.safeLoggedOut {
			sendWorld(ctx, s.world, s.metrics, leaveUniverse{sessionID: s.sessionID})
			ctx.Send(s.chat, leaveChat{session: ctx.PID()})
		}
	}
}

func (s *sessionActor) handleInbound(ctx *actor.Context, data []byte) {
	message, err := protocol.UnmarshalClient(data)
	if err != nil {
		s.reject(ctx, "unsupported client message")
		return
	}
	switch s.phase {
	case sessionAwaitingHello:
		if message.CompatibilityVersion != s.compatibilityVersion {
			reason := fmt.Sprintf("update required: server requires compatibility version %d", s.compatibilityVersion)
			payload, marshalErr := protocol.MarshalRejection(s.compatibilityVersion, reason)
			if marshalErr == nil {
				writeCtx, cancel := context.WithTimeout(context.Background(), time.Second)
				_ = s.connection.Write(writeCtx, websocket.MessageBinary, payload)
				cancel()
			}
			s.stop(ctx, websocket.StatusPolicyViolation, reason)
			return
		}
		s.phase = sessionAwaitingAuth
	case sessionAwaitingAuth:
		credentials := session.Credentials{DevelopmentIdentity: message.DevelopmentIdentity, SteamWebAPITicket: message.SteamTicket}
		if strings.TrimSpace(credentials.DevelopmentIdentity) == "" && len(credentials.SteamWebAPITicket) == 0 {
			if _, development := s.identityProvider.(session.DevAuthProvider); development {
				s.reject(ctx, "DevAuth required")
			} else {
				s.reject(ctx, "authentication credentials required")
			}
			return
		}
		s.phase = sessionAwaitingWorld
		// Connection-level deadlines, including recovery when WorldActor does
		// not answer after a restart, belong to the session resilience work in
		// issue #18. The client handshake timeout closes this MVP connection.
		provider, sequence, engine, pid := s.identityProvider, s.sequence, ctx.Engine(), ctx.PID()
		go func() {
			authCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			identity, authErr := provider.Authenticate(authCtx, credentials, sequence)
			engine.Send(pid, authenticationCompleted{identity: identity, err: authErr})
		}()
	case sessionLive:
		now := time.Now()
		switch {
		case message.MoveTo != nil:
			sendWorld(ctx, s.world, s.metrics, moveTo{sessionID: s.sessionID, destination: *message.MoveTo, at: now})
		case message.AutopilotDestinationID != nil:
			sendWorld(ctx, s.world, s.metrics, startAutopilot{sessionID: s.sessionID, savedDestinationID: *message.AutopilotDestinationID, at: now})
		case message.StopAutopilot:
			sendWorld(ctx, s.world, s.metrics, stopAutopilot{sessionID: s.sessionID})
		case message.SelectTarget != nil:
			sendWorld(ctx, s.world, s.metrics, selectTarget{sessionID: s.sessionID, asteroidID: *message.SelectTarget})
		case message.StartMining:
			sendWorld(ctx, s.world, s.metrics, startMining{sessionID: s.sessionID})
		case message.StopMining:
			sendWorld(ctx, s.world, s.metrics, stopMining{sessionID: s.sessionID})
		case message.SafeLogout:
			sendWorld(ctx, s.world, s.metrics, requestSafeLogout{sessionID: s.sessionID})
		case message.GetStationState:
			sendWorld(ctx, s.world, s.metrics, requestStationState{sessionID: s.sessionID})
		case message.SellCargo:
			sendWorld(ctx, s.world, s.metrics, sellCargo{sessionID: s.sessionID})
		case message.SaveCoordinate != nil:
			sendWorld(ctx, s.world, s.metrics, saveCoordinate{sessionID: s.sessionID, kind: persistence.CoordinateKind(message.SaveCoordinate.Kind), value: message.SaveCoordinate.Value})
		case message.DeleteCoordinate != nil:
			sendWorld(ctx, s.world, s.metrics, deleteCoordinate{sessionID: s.sessionID, kind: persistence.CoordinateKind(message.DeleteCoordinate.Kind), id: message.DeleteCoordinate.ID})
		case message.PurchaseShip != nil:
			sendWorld(ctx, s.world, s.metrics, purchaseShip{sessionID: s.sessionID, shipID: *message.PurchaseShip})
		case message.BuyInsurance != nil:
			sendWorld(ctx, s.world, s.metrics, buyInsurance{sessionID: s.sessionID, shipID: *message.BuyInsurance})
		case message.SelectShip != nil:
			sendWorld(ctx, s.world, s.metrics, selectHangarShip{sessionID: s.sessionID, shipID: *message.SelectShip})
		case message.EquipTitle != nil:
			sendWorld(ctx, s.world, s.metrics, selectTitle{sessionID: s.sessionID, title: *message.EquipTitle})
		case message.ProfileAccountID != nil:
			sendWorld(ctx, s.world, s.metrics, socialQuery{sessionID: s.sessionID, profileAccountID: *message.ProfileAccountID, profileRequestID: message.ProfileRequestID})
		case message.Leaderboard != nil:
			sendWorld(ctx, s.world, s.metrics, socialQuery{sessionID: s.sessionID, leaderboard: message.Leaderboard})
		case message.PublishChat != nil:
			ctx.Send(s.chat, publishChat{session: ctx.PID(), text: *message.PublishChat, at: now})
		case message.MuteAccount != nil:
			ctx.Send(s.chat, muteChatAccount{session: ctx.PID(), accountID: message.MuteAccount.AccountID, duration: time.Duration(message.MuteAccount.DurationSeconds) * time.Second, at: now})
		case message.ListActiveMutes:
			ctx.Send(s.chat, listChatMutes{session: ctx.PID(), at: now})
		case message.UnmuteAccount != nil:
			ctx.Send(s.chat, unmuteChatAccount{session: ctx.PID(), accountID: *message.UnmuteAccount, at: now})
		default:
			s.reject(ctx, "gameplay command required")
		}
	default:
		s.reject(ctx, "session is not ready for input")
	}
}

func (s *sessionActor) enqueueMovement(update MovementUpdate) {
	payload, err := protocol.MarshalMovementWithTitle(update.ShipID, update.ShipDefinitionID, update.State, update.State.Speed > 0, update.Mode, update.SavedDestinationID, update.Title)
	if err != nil {
		return
	}
	if _, exists := s.movement[update.ShipID]; !exists && (len(s.movement) >= sessionMovementCapacity || s.outboundDepth()+1 > sessionOutboundCapacity) {
		s.metrics.droppedStateUpdates.Add(1)
		return
	}
	if _, exists := s.movement[update.ShipID]; exists {
		s.metrics.coalescedStateUpdates.Add(1)
	} else {
		s.metrics.observeSessionQueue(1)
	}
	// Each ship retains only its newest authoritative movement state.
	s.movement[update.ShipID] = payload
	s.metrics.observeSessionLocalDepth(len(s.essential) + len(s.movement) + boolInt(s.writerBusy))
}

func (s *sessionActor) enqueueEssential(payloads ...[]byte) bool {
	if len(s.essential)+len(payloads) > sessionEssentialCapacity || len(payloads) > s.outboundSlots() {
		s.metrics.droppedEssentialMessages.Add(uint64(len(payloads)))
		return false
	}
	s.essential = append(s.essential, payloads...)
	s.metrics.observeSessionQueue(int64(len(payloads)))
	s.metrics.observeSessionLocalDepth(len(s.essential) + len(s.movement) + boolInt(s.writerBusy))
	s.flushOutbound()
	return true
}

func (s *sessionActor) outboundDepth() int {
	return len(s.essential) + len(s.movement) + boolInt(s.writerBusy)
}

func (s *sessionActor) outboundSlots() int {
	return max(0, sessionOutboundCapacity-s.outboundDepth())
}

func (s *sessionActor) flushOutbound() {
	if s.writerBusy {
		return
	}
	var payload []byte
	if len(s.essential) > 0 {
		payload = s.essential[0]
		s.essential = s.essential[1:]
		s.metrics.observeSessionQueue(-1)
	} else {
		for shipID, movement := range s.movement {
			payload = movement
			delete(s.movement, shipID)
			s.metrics.observeSessionQueue(-1)
			break
		}
	}
	if payload == nil {
		return
	}
	s.writerBusy = true
	s.metrics.observeSessionQueue(1)
	s.outbound <- outboundFrame{payload: payload}
}

func (s *sessionActor) outboundWriteCompleted() {
	s.writerBusy = false
	s.metrics.observeSessionQueue(-1)
	s.flushOutbound()
}

func (s *sessionActor) reject(ctx *actor.Context, reason string) {
	s.stop(ctx, websocket.StatusPolicyViolation, reason)
}

func (s *sessionActor) stop(ctx *actor.Context, status websocket.StatusCode, reason string) {
	_ = s.connection.Close(status, reason)
	ctx.Engine().Stop(ctx.PID())
}

func (s *sessionActor) readPump(ctx context.Context, engine *actor.Engine, self *actor.PID) {
	for {
		messageType, data, err := s.connection.Read(ctx)
		if err != nil {
			engine.Send(self, sessionIOFailed{err: err})
			return
		}
		if messageType != websocket.MessageBinary {
			engine.Send(self, sessionIOFailed{err: fmt.Errorf("expected binary WebSocket message")})
			return
		}
		frame := append([]byte(nil), data...)
		engine.Send(self, inboundFrame{data: frame})
	}
}

func (s *sessionActor) writePump(ctx context.Context, engine *actor.Engine, self *actor.PID) {
	for {
		select {
		case <-ctx.Done():
			return
		case frame := <-s.outbound:
			writeCtx, cancel := context.WithTimeout(ctx, sessionWriteTimeout)
			err := s.connection.Write(writeCtx, websocket.MessageBinary, frame.payload)
			cancel()
			if err != nil {
				engine.Send(self, sessionIOFailed{err: err})
				return
			}
			s.metrics.outboundMessages.Add(1)
			s.metrics.outboundBytes.Add(uint64(len(frame.payload)))
			engine.Send(self, outboundWritten{})
		}
	}
}

func (s *sessionActor) livenessPump(ctx context.Context, engine *actor.Engine, self *actor.PID) {
	ticker := time.NewTicker(serverPingInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			pingCtx, cancel := context.WithTimeout(ctx, serverPongTimeout)
			err := s.connection.Ping(pingCtx)
			cancel()
			if err != nil {
				engine.Send(self, sessionIOFailed{err: fmt.Errorf("server liveness ping: %w", err)})
				return
			}
		}
	}
}

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}
