// Package ebitenapp renders presentation scenes with Ebitengine.
package ebitenapp

import (
	"context"
	"fmt"
	"image/color"
	"log/slog"
	"math"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ebitengine/debugui"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/ignoxx/spaceminer/internal/assets"
	gameclient "github.com/ignoxx/spaceminer/internal/client"
	"github.com/ignoxx/spaceminer/internal/exploration"
	"github.com/ignoxx/spaceminer/internal/foundation"
	"github.com/ignoxx/spaceminer/internal/movement"
	"github.com/ignoxx/spaceminer/internal/presentation"
	"github.com/ignoxx/spaceminer/internal/session"
	spaceminerpb "github.com/ignoxx/spaceminer/proto/spaceminer/v1"
)

// mapCoordinateSaver is the personal-map persistence seam used by the UI.
type mapCoordinateSaver interface {
	SaveMarker(ctx context.Context, value exploration.SavedCoordinate) error
	SaveDestination(ctx context.Context, value exploration.SavedCoordinate) error
}

type mapCoordinateDeleter interface {
	DeleteDestination(context.Context, string) error
	DeleteMarker(context.Context, string) error
}

type mapCoordinateKind uint8

const (
	mapCoordinateMarker mapCoordinateKind = iota
	mapCoordinateDestination
)

type rectangle struct{ x, y, width, height float32 }

var (
	identityPanel = rectangle{x: 72, y: 64, width: 700, height: 182}
)

const (
	stationPresentationSize = float32(1080)
	// Interaction is intentionally independent from the monumental art scale.
	// Otherwise most movement clicks near the origin become station clicks.
	stationHitRadius = float32(190)
)

type game struct {
	scene                      presentation.Scene
	session                    *gameclient.GameSession
	sendMoveTo                func(context.Context, movement.Point) error
	sendUnlockTarget          func(context.Context, string) error
	playerShipID               string
	input                      gameclient.DestinationInput
	flights                    map[string]*gameclient.Flight
	asteroids                  map[string]asteroidView
	activeMining               map[string]string
	content                    sessionContent
	credits                    uint64
	personalMap                exploration.Map
	travel                     gameclient.TravelPresentation
	headingLocked              bool
	headingDestination         movement.Point
	chat                       []*spaceminerpb.ChatMessage
	chatScroll                 int
	chatInput                  string
	chatTyping                 bool
	chatRejection              string
	moderationAccountID        string
	profileAccountID           string
	profileRequestID           uint64
	nextProfileRequestID       uint64
	activeMutes                []*spaceminerpb.ActiveMute
	chatAdministrator          bool
	mining                     *spaceminerpb.PlayerMiningState
	miningRejection            string
	cargo                      *spaceminerpb.CargoUpdate
	lootFeedback               string
	lootFeedbackUntil          time.Time
	station                    *spaceminerpb.StationState
	expeditionSummary          *spaceminerpb.ExpeditionSummary
	deathNotice                *spaceminerpb.DeathNotice
	saleResult                 *spaceminerpb.SaleResult
	purchaseResult             *spaceminerpb.PurchaseResult
	selectionResult            *spaceminerpb.ShipSelectionResult
	insuranceResult            *spaceminerpb.InsuranceResult
	titleSelectionResult       *spaceminerpb.TitleSelectionResult
	profile                    *spaceminerpb.PublicProfile
	profileOpen                bool
	leaderboard                *spaceminerpb.Leaderboard
	stationOpen                bool
	returnSummaryOpen          bool
	deathNoticeOpen            bool
	recovering                 bool
	lastSummaryID              string
	salePending                bool
	stationTab                 int
	stationShipIndex           int
	stationShipCursorID        string
	cargoScroll                scrollState
	summaryScroll              scrollState
	achievementScroll          scrollState
	collectionScroll           scrollState
	journalScroll              scrollState
	controlsScroll             scrollState
	leaderboardCategory        string
	mutePage                   int
	stationSurface             *ebiten.Image
	stationSpriteSurface       *ebiten.Image
	stationGlowSurface         *ebiten.Image
	profileSurface             *ebiten.Image
	worldMapSurface            *ebiten.Image
	worldSurface               *ebiten.Image
	starsSurface               *ebiten.Image
	showcaseCanvas             *ebiten.Image
	consoleSurface             *ebiten.Image
	consoleSupersample         float64
	cameraLookahead            float64
	cameraLookaheadOffset      movement.Point
	lastLookaheadUpdate        time.Time
	rangeCueEnvelope           float64
	lastRangeCueUpdate         time.Time
	rangeCueDirX, rangeCueDirY float32
	rangeCueDistance           float64
	lastUnlockRequest          time.Time
	miningFeedback             bool
	assets                     *assetRuntime
	showcase                   *presentation.ShowcaseFixture
	currentShipID              string
	cueSink                    func(assets.Cue)
	effectTime                 float64
	lastEffectUpdate           time.Time
	showcaseBiomeIndex         int
	showcaseFamilyIndex        int
	showcaseVariation          int
	showcaseStation            bool
	showcaseShipAngle          float64
	showcaseMiningSpeed        float64
	showcaseDrillPower         float64
	showcaseWearRate           float64
	showcaseTransition         bool
	shipAngles                 map[string]float64
	shipFrames                 map[string]int
	shipDefinitions            map[string]string
	shipTitles                 map[string]string
	lastAngleUpdate            time.Time
	shipFXs                    map[string]*shipFX
	lastFXUpdate               time.Time
	miningFXs                  map[string]*miningFX
	miningStages               map[string]int
	miningByAsteroid           map[string]string
	lastMiningFXUpdate         time.Time
	currentBiomeID             string
	biomeIntro                 biomeIntroState
	lastBiomeIntros            map[string]time.Time
	hullCrisis                 hullCrisisState
	backgroundMotion           backgroundMotionState
	backgroundContinuity       backgroundContinuityState
	worldTransition            backgroundTransition
	debugUI                    debugui.DebugUI
	settings                   Settings
	cameraCenterOverride       *movement.Point
	settingsPath               string
	worldMapOpen               bool
	settingsOpen               bool
	settingsSlider             string
	controlsOpen               bool
	mapMarkerTyping            bool
	mapMarkerInput             string
	mapMarkerKind              mapCoordinateKind
	mapEditingID               string
	mapSelectedID              string
	mapViewCenter              movement.Point
	mapViewRadius              float64
	saver                      mapCoordinateSaver
	notifications              []notification
	recentNotifications        []notification
	seenNotifications          map[string]struct{}
	mapRevision                uint64
	mapTileGroups              []exploration.Tile
	mapTileGroupSize           int64
	mapTileGroupRequestedSize  int64
	mapTileGroupRevision       uint64
	width, height              int
	frame                      frameStats
	render                     renderFrameStats
	flightMetricPulses         [4]flightMetricPulse
	cargoAlertAt               time.Time
	energyAlertAt              time.Time
	worldPopups                []worldPopup
	updateStarted              time.Time
	rebindingAction            string
	bindingFeedback            string
}

type uiPalette struct {
	space, star, cyan, cyanSoft, amber, cargo, magenta, panel, text, muted, danger, grid, trace color.RGBA
}

type sessionContent struct {
	asteroidFamilies map[string]string
	asteroidVisuals  map[string]string
	biomes           []session.BiomeDefinition
	ships            []session.ShipDefinition
	resources        []session.ResourceDefinition
	achievements     []session.AchievementDefinition
	world            session.WorldDefinition
}

type asteroidView struct {
	state      *spaceminerpb.AsteroidState
	receivedAt time.Time
}

type asteroidRenderEntry struct {
	id             string
	view           asteroidView
	worldPosition  movement.Point
	screenPosition presentation.Point
	size           float32
	depth          float32
}

// sortedAsteroidRenderEntries gives every world pass the same painter order.
// Authoritative world position supplies the presentation depth, so a local
// idle bob cannot make two overlapping silhouettes swap layers. The stable ID
// tie-breaker prevents equal-depth overlaps from changing with map iteration.
func (g *game) sortedAsteroidRenderEntries(camera presentation.Camera, now time.Time) []asteroidRenderEntry {
	entries := make([]asteroidRenderEntry, 0, len(g.asteroids))
	for id, asteroid := range g.asteroids {
		if asteroid.state == nil {
			continue
		}
		worldPosition := gameclient.PredictedAsteroidPosition(asteroid.state, asteroid.receivedAt, now)
		baseScreenPosition := camera.WorldToScreen(worldPosition)
		screenPosition := baseScreenPosition
		floatX, floatY := asteroidFloatOffset(asteroid.state, g.effectTime, g.settings.ReducedEffects)
		screenPosition.X += floatX
		screenPosition.Y += floatY
		entries = append(entries, asteroidRenderEntry{
			id: id, view: asteroid, worldPosition: worldPosition, screenPosition: screenPosition,
			size: asteroidDisplaySize(asteroid.state), depth: baseScreenPosition.Y,
		})
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].depth != entries[j].depth {
			return entries[i].depth < entries[j].depth
		}
		if entries[i].worldPosition.X != entries[j].worldPosition.X {
			return entries[i].worldPosition.X < entries[j].worldPosition.X
		}
		return entries[i].id < entries[j].id
	})
	return entries
}

type asteroidWorldPresentation uint8

const depletedAsteroidPlaceholderLabel = "DEPLETED CORE"

const (
	asteroidWorldSprite asteroidWorldPresentation = iota
	asteroidWorldDepletedCore
)

func worldPresentationForAsteroid(state *spaceminerpb.AsteroidState) asteroidWorldPresentation {
	if asteroidIsDepleted(state) {
		return asteroidWorldDepletedCore
	}
	return asteroidWorldSprite
}

func asteroidIsDepleted(state *spaceminerpb.AsteroidState) bool {
	return state != nil && state.GetDepleted()
}

type controlReferenceInput struct {
	openBinding bool
	escape      bool
	closeButton bool
}

type profileDismissInput struct {
	escape, closeButton, modalTransition, stationTransition bool
}

func routeControlReference(open bool, input controlReferenceInput) (nextOpen, consumed bool) {
	if open {
		return !(input.openBinding || input.escape || input.closeButton), true
	}
	if input.openBinding {
		return true, true
	}
	return false, false
}

// Run opens a desktop window and draws the supplied renderer-neutral scene.
func Run(scene presentation.Scene, content session.PublicContent, window foundation.Window, assetRoot string) error {
	if err := window.Validate(); err != nil {
		return err
	}
	ebiten.SetWindowSize(window.Width, window.Height)
	ebiten.SetWindowTitle(window.Title)
	if window.Positioned {
		ebiten.SetWindowPosition(window.X, window.Y)
	}
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
	runtime := newAssetRuntime(assetRoot)
	activeFontRuntime = runtime.fonts
	families := make(map[string]string, len(content.AsteroidFamilies))
	visuals := make(map[string]string, len(content.AsteroidFamilies))
	for _, family := range content.AsteroidFamilies {
		families[family.ID], visuals[family.ID] = family.Name, family.Visual
	}
	err := ebiten.RunGame(&game{
		scene: scene, showcase: scene.Showcase.Clone(), settings: DefaultSettings(),
		width: foundation.ReferenceWidth, height: foundation.ReferenceHeight, assets: runtime,
		content: sessionContent{
			asteroidFamilies: families, asteroidVisuals: visuals, biomes: content.Biomes,
			ships: content.Ships, resources: content.Resources, achievements: content.Achievements, world: content.World,
		},
		showcaseMiningSpeed: 5, showcaseDrillPower: 15, showcaseWearRate: .9, showcaseStation: true,
	})
	runtime.close()
	return err
}

func RunConnected(scene presentation.Scene, window foundation.Window, session *gameclient.GameSession, assetRoot string) error {
	if err := window.Validate(); err != nil {
		return err
	}
	ebiten.SetWindowSize(window.Width, window.Height)
	ebiten.SetWindowTitle(window.Title)
	if window.Positioned {
		ebiten.SetWindowPosition(window.X, window.Y)
	}
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
	initialPosition := movement.Point{X: float64(session.Initial.World.X), Y: float64(session.Initial.World.Y)}
	flights := map[string]*gameclient.Flight{
		session.Initial.World.PlayerShipID: {State: movement.State{Position: initialPosition, Destination: initialPosition, UpdatedAt: time.Now()}},
	}
	families := make(map[string]string, len(session.Initial.Content.AsteroidFamilies))
	visuals := make(map[string]string, len(session.Initial.Content.AsteroidFamilies))
	for _, family := range session.Initial.Content.AsteroidFamilies {
		families[family.ID] = family.Name
		visuals[family.ID] = family.Visual
	}
	chat := make([]*spaceminerpb.ChatMessage, len(session.Initial.RecentChat))
	for i, m := range session.Initial.RecentChat {
		chat[i] = &spaceminerpb.ChatMessage{Id: m.ID, TimestampMillis: m.Timestamp.UnixMilli(), DisplayName: m.DisplayName, AccountId: m.AccountID, Text: m.Text}
	}
	settingsPath := DefaultSettingsPath()
	settings, err := LoadSettings(settingsPath)
	if err != nil {
		settings = DefaultSettings()
	}
	if settings.WindowWidth > 0 && settings.WindowHeight > 0 {
		ebiten.SetWindowSize(settings.WindowWidth, settings.WindowHeight)
	}
	if settings.WindowPositioned {
		ebiten.SetWindowPosition(settings.WindowX, settings.WindowY)
	}
	ebiten.SetVsyncEnabled(settings.VSync)
	g := &game{
		scene: scene, session: session, saver: session, sendMoveTo: session.SendMoveTo, sendUnlockTarget: session.SelectTarget, playerShipID: session.Initial.World.PlayerShipID, input: gameclient.NewDestinationInput(), flights: flights,
		asteroids: make(map[string]asteroidView), activeMining: make(map[string]string), content: sessionContent{asteroidFamilies: families, asteroidVisuals: visuals, biomes: session.Initial.Content.Biomes, ships: session.Initial.Content.Ships, resources: session.Initial.Content.Resources, achievements: session.Initial.Content.Achievements, world: session.Initial.Content.World}, credits: session.Initial.Progression.Credits, personalMap: session.Initial.PersonalMap.Clone(), chat: chat, leaderboardCategory: "lifetime_score",
		settings: settings, settingsPath: settingsPath, width: foundation.ReferenceWidth, height: foundation.ReferenceHeight, assets: newConnectedAssetRuntime(assetRoot),
		consoleSupersample: defaultConsoleSupersample, cameraLookahead: defaultCameraLookahead, miningFeedback: true,
		shipAngles: map[string]float64{session.Initial.World.PlayerShipID: 0}, shipFrames: map[string]int{}, shipDefinitions: map[string]string{}, lastAngleUpdate: time.Now(), shipFXs: map[string]*shipFX{},
		shipTitles: map[string]string{},
	}
	activeFontRuntime = g.assets.fonts
	runErr := ebiten.RunGame(g)
	g.assets.close()
	w, h := ebiten.WindowSize()
	g.settings.WindowWidth, g.settings.WindowHeight = w, h
	x, y := ebiten.WindowPosition()
	g.settings.WindowX, g.settings.WindowY, g.settings.WindowPositioned = x, y, true
	if saveErr := SaveSettings(settingsPath, g.settings); runErr == nil && saveErr != nil {
		return saveErr
	}
	return runErr
}

func (g *game) Update() error {
	g.updateStarted = time.Now()
	defer func() { g.frame.Update = time.Since(g.updateStarted) }()
	now := time.Now()
	if g.lastEffectUpdate.IsZero() {
		g.lastEffectUpdate = now
	}
	g.effectTime = advanceEffectTime(g.effectTime, now.Sub(g.lastEffectUpdate).Seconds())
	g.lastEffectUpdate = now
	g.updateAmbient()
	g.updateShipFX(now)
	g.updateMiningFX(now)
	g.pruneWorldPopups(now)
	g.updateRangeCue(now)
	if g.session == nil {
		return g.updateShowcase()
	}
	for {
		select {
		case event, ok := <-g.session.Events:
			if !ok {
				return fmt.Errorf("game server connection closed")
			}
			if event.RecoveryStarted != nil {
				g.recovering = true
				continue
			}
			if event.Recovery != nil {
				g.recovering = false
				g.flights = make(map[string]*gameclient.Flight)
				g.shipDefinitions = make(map[string]string)
				g.shipTitles = make(map[string]string)
				g.asteroids = make(map[string]asteroidView)
				g.activeMining = make(map[string]string)
				for _, miningUpdate := range event.Recovery.Interest.Mining {
					if miningUpdate.Active {
						g.activeMining[miningUpdate.ShipId] = miningUpdate.AsteroidId
					}
				}
				g.travel = recoveredTravel(event.Recovery.Interest.Entities, g.session.Initial.World.PlayerShipID)
				for _, update := range event.Recovery.Interest.Entities {
					g.seedMovementUpdate(update, now)
				}
				for _, asteroid := range event.Recovery.Interest.Asteroids {
					g.asteroids[asteroid.AsteroidId] = asteroidView{state: asteroid, receivedAt: now}
				}
				if event.Recovery.Progression != nil {
					g.credits = event.Recovery.Progression.Credits
				}
				if event.Recovery.PersonalMap != nil {
					g.setPersonalMap(personalMapFromWire(event.Recovery.PersonalMap))
				}
				g.mining = nil
				g.applyMiningState(event.Recovery.PlayerMining, now)
				g.cargo = event.Recovery.Cargo
				g.session.AcknowledgeRecovery()
				continue
			}
			if g.applyInterestEvent(event, now) {
				continue
			}
			if event.Mining != nil {
				if event.Mining.Active {
					g.activeMining[event.Mining.ShipId] = event.Mining.AsteroidId
				} else {
					delete(g.activeMining, event.Mining.ShipId)
				}
				continue
			}
			if event.PublicContent != nil {
				g.content.asteroidFamilies = make(map[string]string, len(event.PublicContent.AsteroidFamilies))
				g.content.asteroidVisuals = make(map[string]string, len(event.PublicContent.AsteroidFamilies))
				for _, family := range event.PublicContent.AsteroidFamilies {
					g.content.asteroidFamilies[family.ID] = family.Name
					g.content.asteroidVisuals[family.ID] = family.Visual
				}
				g.content.biomes = event.PublicContent.Biomes
				g.content.ships = event.PublicContent.Ships
				g.content.resources = event.PublicContent.Resources
				g.content.achievements = event.PublicContent.Achievements
				g.content.world = event.PublicContent.World
				continue
			}
			if event.Progression != nil {
				g.credits = event.Progression.Credits
				continue
			}
			if event.PlayerMining != nil {
				g.applyMiningState(event.PlayerMining, now)
				continue
			}
			if event.MiningCommandRejected != nil {
				g.miningRejection = event.MiningCommandRejected.Reason
				if g.mining != nil && g.mining.TargetAsteroidId != "" {
					text, clr := miningStatusPopupFor(event.MiningCommandRejected.Reason)
					g.pushStatusPopup(g.mining.TargetAsteroidId, text, clr, now)
				}
				continue
			}
			if event.Cargo != nil {
				g.applyCargoUpdate(event.Cargo, now)
				continue
			}
			if event.Loot != nil {
				g.lootFeedback = lootFeedbackText(event.Loot)
				g.lootFeedbackUntil = now.Add(3 * time.Second)
				g.pushLootPopup(event.Loot, now)
				continue
			}
			if event.PersonalMap != nil {
				g.setPersonalMap(personalMapFromWire(event.PersonalMap))
				continue
			}
			if event.ProgressNotification != nil {
				g.applyProgressNotification(event.ProgressNotification, now)
				continue
			}
			if event.ChatMessage != nil {
				g.chatRejection = ""
				if g.chatScroll > 0 {
					g.chatScroll++
				}
				g.chat = append(g.chat, event.ChatMessage)
				if len(g.chat) > 100 {
					g.chat = g.chat[len(g.chat)-100:]
					g.chatScroll = min(g.chatScroll, len(g.chat)-1)
				}
				continue
			}
			if event.ChatRejected != nil {
				g.chatRejection = event.ChatRejected.Reason
				continue
			}
			if event.ActiveMutes != nil {
				g.activeMutes = event.ActiveMutes.Mutes
				g.mutePage = clampMutePage(g.mutePage, len(g.activeMutes), 2)
				continue
			}
			if event.StationState != nil {
				g.applyStationState(event.StationState)
				continue
			}
			if event.ExpeditionSummary != nil {
				g.applyExpeditionSummary(event.ExpeditionSummary)
				continue
			}
			if event.DeathNotice != nil {
				g.applyDeathNotice(event.DeathNotice)
				continue
			}
			if event.SaleResult != nil {
				g.applySaleResult(event.SaleResult)
				continue
			}
			if event.PurchaseResult != nil {
				g.purchaseResult = event.PurchaseResult
				g.selectionResult = nil
				continue
			}
			if event.InsuranceResult != nil {
				g.insuranceResult = event.InsuranceResult
				continue
			}
			if event.TitleSelectionResult != nil {
				g.applyTitleSelectionResult(event.TitleSelectionResult)
				continue
			}
			if event.ShipSelectionResult != nil {
				g.applyShipSelectionResult(event.ShipSelectionResult)
				continue
			}
			if event.Profile != nil {
				g.applyProfile(event.Profile)
				continue
			}
			if event.Leaderboard != nil {
				g.leaderboard = event.Leaderboard
				continue
			}
			if event.ChatPermissions != nil {
				g.chatAdministrator = event.ChatPermissions.Administrator
				continue
			}
			update := event.Movement
			if update == nil {
				continue
			}
			if g.applyMovementUpdate(update, now) && update.ShipId == g.session.Initial.World.PlayerShipID {
				g.travel.ApplyAuthoritative(update)
			}
		default:
			goto input
		}
	}
input:
	if g.deathNoticeOpen {
		if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
			g.dismissDeathNotice()
			return nil
		}
		if inpututil.IsKeyJustPressed(ebiten.KeyEnter) || inpututil.IsKeyJustPressed(ebiten.KeySpace) {
			g.dismissDeathNotice()
			return nil
		}
		// The death modal owns pointer input before the general UI router. The
		// old early return below made the button's click handler unreachable, so
		// the screen looked actionable but could only be escaped with a key.
		if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) || inpututil.IsMouseButtonJustReleased(ebiten.MouseButtonLeft) {
			// There is one safe recovery action on this screen. Accepting any
			// pointer edge makes the recovery surface forgiving even when a
			// window reports a slightly different logical coordinate space.
			x, y := g.cursorPosition()
			return g.handleDeathNoticeClick(float32(x), float32(y), layoutFor(g.width, g.height, g.settings.UIScale))
		}
		return nil
	}
	if !g.session.InputEnabled() {
		return g.updateChatInput()
	}
	g.updateShipAngles(now)
	g.updateWorldPresentation(now)
	g.notifications = visibleNotifications(g.notifications, now, g.settings.ReducedEffects)
	if g.rebindingAction != "" {
		for _, key := range inpututil.AppendJustPressedKeys(nil) {
			if err := assignBinding(&g.settings, g.rebindingAction, key.String()); err != nil {
				g.bindingFeedback = err.Error()
			} else {
				g.bindingFeedback = "Saved " + g.rebindingAction + " = " + key.String()
				g.rebindingAction = ""
				_ = SaveSettings(g.settingsPath, g.settings)
			}
			return nil
		}
		return nil
	}
	if g.controlsOpen {
		x, y := g.cursorPosition()
		layout := layoutFor(g.width, g.height, g.settings.UIScale)
		if _, wheelY := ebiten.Wheel(); wheelY != 0 {
			if controlsViewport(layout.Controls).contains(float32(x), float32(y)) {
				g.controlsScroll.Scroll(-float32(wheelY) * 42)
			}
		}
		if inpututil.IsKeyJustPressed(ebiten.KeyPageUp) {
			g.controlsScroll.Page(-1)
		}
		if inpututil.IsKeyJustPressed(ebiten.KeyPageDown) {
			g.controlsScroll.Page(1)
		}
		g.controlsOpen, _ = routeControlReference(true, controlReferenceInput{
			openBinding: g.justPressed("controls"),
			escape:      inpututil.IsKeyJustPressed(ebiten.KeyEscape),
			closeButton: inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) && controlsCloseRect(layout.Controls).contains(float32(x), float32(y)),
		})
		return nil
	}
	if g.worldMapOpen {
		if g.mapMarkerTyping {
			return g.updateMapMarkerInput()
		}
		nextOpen, _ := routeWorldMap(true, g.justPressed("world_map"), inpututil.IsKeyJustPressed(ebiten.KeyEscape), true)
		g.worldMapOpen = nextOpen
		if !nextOpen {
			return nil
		}
		_, wheelY := ebiten.Wheel()
		if wheelY != 0 {
			g.zoomWorldMap(math.Pow(.84, wheelY))
		}
		if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
			x, y := g.cursorPosition()
			return g.handleWorldMapClick(x, y)
		}
		return nil
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEnter) || g.chatTyping {
		return g.updateChatInput()
	}
	if nextOpen, consumed := routeControlReference(false, controlReferenceInput{openBinding: g.justPressed("controls")}); consumed {
		if nextOpen {
			g.openControlsModal()
		} else {
			g.controlsOpen = false
		}
		return nil
	}
	if g.justPressed("station") {
		return g.activateStation(now)
	}
	if g.stationOpen && g.stationTab == 2 {
		// Station lists consume scroll input only inside their shared viewport.
		// This keeps the same pointer semantics for cargo, collection, and the
		// journal while leaving title rows clickable below.
		x, y := g.cursorPosition()
		layout := layoutFor(g.width, g.height, g.settings.UIScale)
		g.refreshStationScrollState(layout.Station)
		if _, wheelY := ebiten.Wheel(); wheelY != 0 {
			if state := g.stationScrollAt(layout.Station, float32(x), float32(y)); state != nil {
				state.Scroll(-float32(wheelY) * 42)
				return nil
			}
		}
		if inpututil.IsKeyJustPressed(ebiten.KeyPageUp) || inpututil.IsKeyJustPressed(ebiten.KeyUp) {
			state := g.stationScrollAt(layout.Station, float32(x), float32(y))
			if state == nil {
				state = &g.journalScroll
			}
			state.Page(-1)
			return nil
		}
		if inpututil.IsKeyJustPressed(ebiten.KeyPageDown) || inpututil.IsKeyJustPressed(ebiten.KeyDown) {
			state := g.stationScrollAt(layout.Station, float32(x), float32(y))
			if state == nil {
				state = &g.journalScroll
			}
			state.Page(1)
			return nil
		}
	}
	if g.stationOpen && g.stationTab == 0 {
		x, y := g.cursorPosition()
		layout := layoutFor(g.width, g.height, g.settings.UIScale)
		g.refreshStationScrollState(layout.Station)
		if _, wheelY := ebiten.Wheel(); wheelY != 0 {
			if state := g.stationScrollAt(layout.Station, float32(x), float32(y)); state != nil {
				state.Scroll(-float32(wheelY) * 42)
				return nil
			}
		}
		if inpututil.IsKeyJustPressed(ebiten.KeyPageUp) || inpututil.IsKeyJustPressed(ebiten.KeyUp) {
			g.cargoScroll.Page(-1)
			return nil
		}
		if inpututil.IsKeyJustPressed(ebiten.KeyPageDown) || inpututil.IsKeyJustPressed(ebiten.KeyDown) {
			g.cargoScroll.Page(1)
			return nil
		}
	}
	if g.returnSummaryOpen {
		_, wheelY := ebiten.Wheel()
		if wheelY != 0 {
			panel := layoutFor(g.width, g.height, g.settings.UIScale).Station
			g.refreshSummaryScrollState(panel)
			x, y := g.cursorPosition()
			if state := g.summaryScrollAt(panel, float32(x), float32(y)); state != nil {
				state.Scroll(-float32(wheelY) * 42)
			}
			return nil
		}
		if inpututil.IsKeyJustPressed(ebiten.KeyPageUp) || inpututil.IsKeyJustPressed(ebiten.KeyUp) {
			panel := layoutFor(g.width, g.height, g.settings.UIScale).Station
			x, y := g.cursorPosition()
			state := g.summaryScrollAt(panel, float32(x), float32(y))
			if state == nil {
				state = &g.achievementScroll
				if !state.NeedsScroll() {
					state = &g.summaryScroll
				}
			}
			state.Page(-1)
			return nil
		}
		if inpututil.IsKeyJustPressed(ebiten.KeyPageDown) || inpututil.IsKeyJustPressed(ebiten.KeyDown) {
			panel := layoutFor(g.width, g.height, g.settings.UIScale).Station
			x, y := g.cursorPosition()
			state := g.summaryScrollAt(panel, float32(x), float32(y))
			if state == nil {
				state = &g.achievementScroll
				if !state.NeedsScroll() {
					state = &g.summaryScroll
				}
			}
			state.Page(1)
			return nil
		}
	}
	if g.stationOpen && inpututil.IsKeyJustPressed(ebiten.KeyTab) {
		g.stationTab = (g.stationTab + 1) % len(stationTabs)
		if g.stationTab == 2 {
			_ = g.session.GetLeaderboard(context.Background(), g.leaderboardCategory, "", 2)
		}
		return nil
	}
	if g.profileOpen && inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		g.dismissProfile(profileDismissInput{escape: true})
		return nil
	}
	if g.returnSummaryOpen && inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		g.dismissReturnSummary()
		return nil
	}
	if g.stationOpen && inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		g.stationOpen = false
		return nil
	}
	if nextOpen, consumed := routeWorldMap(false, g.justPressed("world_map"), false, !g.stationOpen); consumed {
		if nextOpen {
			g.openWorldMapModal()
		} else {
			g.worldMapOpen = false
		}
		return nil
	}
	if g.justPressed("diagnostics") {
		g.settings.Diagnostics = !g.settings.Diagnostics
		_ = SaveSettings(g.settingsPath, g.settings)
		return nil
	}
	if g.settings.Diagnostics {
		capturing, err := g.updateDebugUI()
		if err != nil {
			return err
		}
		if capturing != 0 {
			return nil
		}
	}
	if g.justPressed("settings") {
		if g.settingsOpen {
			g.settingsOpen = false
			g.settingsSlider = ""
			g.persistSettings()
		} else {
			g.openSettingsModal()
		}
		return nil
	}
	if g.justPressed("mine") && g.mining != nil {
		var err error
		if g.mining.MiningIntent {
			err = g.session.StopMining(context.Background())
		} else {
			err = g.session.StartMining(context.Background())
		}
		return err
	}
	if g.chatAdministrator && inpututil.IsKeyJustPressed(ebiten.KeyL) {
		_ = g.session.ListActiveMutes(context.Background())
	}
	if g.chatAdministrator && inpututil.IsKeyJustPressed(ebiten.KeyPageUp) {
		g.mutePage = clampMutePage(g.mutePage-1, len(g.activeMutes), 2)
		return nil
	}
	if g.chatAdministrator && inpututil.IsKeyJustPressed(ebiten.KeyPageDown) {
		g.mutePage = clampMutePage(g.mutePage+1, len(g.activeMutes), 2)
		return nil
	}
	if g.chatAdministrator && g.moderationAccountID != "" && inpututil.IsKeyJustPressed(ebiten.KeyM) {
		_ = g.session.MuteChatAccount(context.Background(), g.moderationAccountID, 10*time.Minute)
	}
	if g.chatAdministrator && g.moderationAccountID != "" && inpututil.IsKeyJustPressed(ebiten.KeyU) {
		_ = g.session.UnmuteChatAccount(context.Background(), g.moderationAccountID)
	}
	if g.justPressed("cancel_autopilot") && g.travel.ActiveAutopilot != nil {
		if err := g.session.StopAutopilot(context.Background()); err != nil {
			return err
		}
	}
	x, y := g.cursorPosition()
	return g.updatePointer(
		now,
		x,
		y,
		inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft),
		ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft),
	)
}

// cursorPosition keeps input in the same coordinate space as Layout and Draw.
// On macOS Retina windows Ebiten can report the pointer in window pixels while
// the game canvas is laid out in logical pixels; routing the raw value directly
// makes a button look clickable while its hit box is displaced. When both
// spaces already match this is an inexpensive identity mapping.
func (g *game) cursorPosition() (int, int) {
	x, y := ebiten.CursorPosition()
	windowWidth, windowHeight := ebiten.WindowSize()
	if windowWidth <= 0 || windowHeight <= 0 || g.width <= 0 || g.height <= 0 {
		return x, y
	}
	if windowWidth == g.width && windowHeight == g.height {
		return x, y
	}
	return int(math.Round(float64(x) * float64(g.width) / float64(windowWidth))),
		int(math.Round(float64(y) * float64(g.height) / float64(windowHeight)))
}

func (g *game) updateChatInput() error {
	if inpututil.IsKeyJustPressed(ebiten.KeyEnter) {
		if g.chatTyping && strings.TrimSpace(g.chatInput) != "" {
			if err := g.session.PublishChat(context.Background(), g.chatInput); err != nil {
				return err
			}
			g.chatInput = ""
			g.chatRejection = ""
		}
		g.chatTyping = !g.chatTyping
		return nil
	}
	if !g.chatTyping {
		return nil
	}
	g.chatInput += string(ebiten.AppendInputChars(nil))
	if inpututil.IsKeyJustPressed(ebiten.KeyBackspace) && len(g.chatInput) > 0 {
		_, n := utf8.DecodeLastRuneInString(g.chatInput)
		g.chatInput = g.chatInput[:len(g.chatInput)-n]
	}
	return nil
}

func (g *game) updatePointer(now time.Time, x, y int, pressed, down bool) error {
	layout := layoutFor(g.width, g.height, g.settings.UIScale)
	px, py := float32(x), float32(y)
	if panelExpanded(g.settings, "chat") && layout.Chat.contains(px, py) {
		_, wheelY := ebiten.Wheel()
		if wheelY != 0 {
			step := 3
			if wheelY < 0 {
				step = -step
			}
			g.chatScroll = min(max(0, g.chatScroll+step), max(0, len(g.chat)-1))
		}
	}
	if pressed && g.returnSummaryOpen {
		return g.handleReturnSummaryClick(px, py, layout)
	}
	if pressed && g.deathNoticeOpen {
		return g.handleDeathNoticeClick(px, py, layout)
	}
	if pressed && g.profileOpen && profileCloseRect(layout.Profile).contains(px, py) {
		g.dismissProfile(profileDismissInput{closeButton: true})
		return nil
	}
	if pressed && g.profileOpen && layout.Profile.contains(px, py) {
		return nil
	}
	if pressed && g.stationOpen {
		return g.handleStationClick(px, py, layout)
	}
	if g.settingsOpen {
		settingsLayout := settingsPanelLayout(layout.Map)
		if g.settingsSlider != "" {
			if down {
				g.updateSettingsSlider(g.settingsSlider, px, settingsLayout)
			} else {
				g.persistSettings()
				g.settingsSlider = ""
			}
			return nil
		}
		if pressed {
			if action, ok := settingsSliderAt(settingsLayout, px, py); ok {
				g.settingsSlider = action
				g.updateSettingsSlider(action, px, settingsLayout)
				return nil
			}
			g.handleSettingsClick(px, py, layout)
		}
		return nil
	}
	camera := g.camera(now)
	world := camera.ScreenToWorld(presentation.Point{X: float32(x), Y: float32(y)})
	station := g.stationPoint()
	if pressed && screenPointAt(presentation.Point{X: float32(x), Y: float32(y)}, camera.WorldToScreen(station), stationHitRadius) {
		return g.activateStation(now)
	}
	if pressed {
		switch {
		case layout.ChatToggle.contains(px, py):
			togglePanelExpanded(&g.settings, "chat")
			if g.settingsPath != "" {
				_ = SaveSettings(g.settingsPath, g.settings)
			}
			return nil
		case layout.MapButton.contains(px, py):
			if g.worldMapOpen {
				g.worldMapOpen = false
			} else {
				g.openWorldMapModal()
			}
			return nil
		case layout.SettingsButton.contains(px, py):
			if g.settingsOpen {
				g.settingsOpen = false
			} else {
				g.openSettingsModal()
			}
			return nil
		case layout.DiagnosticsButton.contains(px, py):
			g.settings.Diagnostics = !g.settings.Diagnostics
			if g.settingsPath != "" {
				_ = SaveSettings(g.settingsPath, g.settings)
			}
			return nil
		}
	}
	if pressed && panelExpanded(g.settings, "chat") && layout.Chat.contains(px, py) && y >= int(layout.Chat.y+40) && y < int(layout.Chat.y+layout.Chat.height-42) {
		muteRows := 0
		if g.chatAdministrator {
			muteRows = min(2, len(g.activeMutes))
		}
		muteHeight := muteRows * 22
		if muteRows > 0 {
			muteHeight += 22
		}
		muteStart := layout.Chat.y + layout.Chat.height - 52 - float32(muteRows*22)
		if muteRows > 0 && float32(y) >= muteStart+16 {
			index := int((float32(y) - (muteStart + 16)) / 22)
			if index >= 0 && index < muteRows {
				start, _, _, _ := mutePageWindow(len(g.activeMutes), g.mutePage, 2)
				g.moderationAccountID = g.activeMutes[start+index].AccountId
				return nil
			}
		}
		count := int((layout.Chat.height - 70 - float32(muteHeight)) / 24)
		start, end, clamped := chatWindow(len(g.chat), count, g.chatScroll)
		g.chatScroll = clamped
		index := start + int((float32(y)-(layout.Chat.y+48))/24)
		if index >= start && index < end {
			accountID := g.chat[index].AccountId
			g.selectChatIdentity(accountID)
			return g.requestProfile(accountID)
		}
	}
	overInteractive := g.uiAt(float32(x), float32(y), layout) || interactiveAt(float32(x), float32(y), g.scene)
	if otherShipID, hit := shipIDAt(world, g.flights, g.session.Initial.World.PlayerShipID, now, 28); hit {
		overInteractive = true
		if pressed {
			return g.requestProfile(strings.TrimPrefix(otherShipID, "ship:"))
		}
	}
	if !pressed {
		if _, hit := savedDestinationAt(world, g.personalMap.SavedCoordinates(), 28); hit {
			overInteractive = true
		}
		if _, hit := asteroidAt(world, g.asteroids, now, 28); hit {
			overInteractive = true
		}
	}
	if pressed && !overInteractive {
		g.headingLocked = false
		if savedID, hit := savedDestinationAt(world, g.personalMap.SavedCoordinates(), 28); hit {
			if g.travel.SelectSaved(g.personalMap, savedID) {
				if err := g.session.StartAutopilot(context.Background(), savedID); err != nil {
					return err
				}
			}
			overInteractive = true
		}
	}
	if pressed && !overInteractive {
		if asteroidID, hit := asteroidAt(world, g.asteroids, now, 28); hit {
			if err := g.session.SelectTarget(context.Background(), asteroidID); err != nil {
				return err
			}
			overInteractive = true
		}
	}
	if g.justPressed("lock_heading") && down && !overInteractive {
		playerID := g.session.Initial.World.PlayerShipID
		if flight := g.flights[playerID]; flight != nil {
			destination, ok := headingLockDestination(flight.PresentedAt(now).Position, world, 250000)
			if ok {
				g.headingLocked = true
				g.headingDestination = destination
				g.input = gameclient.NewDestinationInput()
				ship, authored := g.ship(g.currentShipID)
				if authored {
					g.predictOrdinaryDestination(playerID, destination, ship.Speed, now)
				}
				return g.session.SendMoveTo(context.Background(), destination)
			}
		}
	}
	if g.headingLocked {
		return nil
	}
	point, send := g.updateDestinationInput(
		g.session.Initial.World.PlayerShipID,
		pressed,
		down,
		world,
		overInteractive,
		now,
	)
	if send {
		if err := g.session.SendMoveTo(context.Background(), point); err != nil {
			return err
		}
	}
	return nil
}

func headingLockDestination(ship, cursor movement.Point, distance float64) (movement.Point, bool) {
	dx, dy := cursor.X-ship.X, cursor.Y-ship.Y
	length := math.Hypot(dx, dy)
	if length < 1e-6 || distance <= 0 {
		return movement.Point{}, false
	}
	return movement.Point{X: ship.X + dx/length*distance, Y: ship.Y + dy/length*distance}, true
}

func movementState(update *spaceminerpb.MovementUpdate) (movement.State, bool) {
	if update == nil || update.Start == nil || update.Destination == nil {
		return movement.State{}, false
	}
	return movement.State{
		Position:    movement.Dequantize(update.Start.X, update.Start.Y),
		Destination: movement.Dequantize(update.Destination.X, update.Destination.Y),
		Speed:       float64(update.Speed) / movement.UnitsPerWireUnit,
		UpdatedAt:   time.UnixMilli(update.ServerTimeMillis),
	}, true
}

func (g *game) ensureShipAngle(shipID string) {
	if g.shipAngles == nil {
		g.shipAngles = map[string]float64{}
	}
	if _, exists := g.shipAngles[shipID]; !exists {
		g.shipAngles[shipID] = 0
	}
}

func (g *game) seedMovementUpdate(update *spaceminerpb.MovementUpdate, now time.Time) bool {
	state, ok := movementState(update)
	if !ok {
		return false
	}
	g.flights[update.ShipId] = gameclient.NewAuthoritativeFlight(state, now)
	g.rememberShipDefinition(update)
	g.ensureShipAngle(update.ShipId)
	return true
}

func (g *game) applyMovementUpdate(update *spaceminerpb.MovementUpdate, now time.Time) bool {
	state, ok := movementState(update)
	if !ok {
		return false
	}
	flight := g.flights[update.ShipId]
	g.rememberShipDefinition(update)
	if flight == nil {
		g.flights[update.ShipId] = gameclient.NewAuthoritativeFlight(state, now)
		g.ensureShipAngle(update.ShipId)
		return true
	}
	if g.session == nil || update.ShipId != g.session.Initial.World.PlayerShipID {
		return flight.ApplyRemoteAuthoritative(state, now)
	}
	return flight.ApplyAuthoritative(state, now)
}

func (g *game) rememberShipDefinition(update *spaceminerpb.MovementUpdate) {
	if update == nil || update.GetShipId() == "" {
		return
	}
	if update.GetShipDefinitionId() != "" {
		if g.shipDefinitions == nil {
			g.shipDefinitions = make(map[string]string)
		}
		g.shipDefinitions[update.GetShipId()] = update.GetShipDefinitionId()
	}
	if g.shipTitles == nil {
		g.shipTitles = make(map[string]string)
	}
	g.shipTitles[update.GetShipId()] = strings.TrimSpace(update.GetTitle())
}

func (g *game) handleWorldMapClick(x, y int) error {
	layout := layoutFor(g.width, g.height, g.settings.UIScale)
	mapLayout := worldMapPanelLayout(layout.Map)
	if mapLayout.Close.contains(float32(x), float32(y)) {
		g.worldMapOpen = false
		return nil
	}
	if mapLayout.SaveLocation.contains(float32(x), float32(y)) {
		g.mapMarkerTyping = true
		g.mapMarkerInput = ""
		g.mapEditingID = ""
		g.mapMarkerKind = mapCoordinateDestination
		return nil
	}
	if mapLayout.ZoomIn.contains(float32(x), float32(y)) {
		g.zoomWorldMap(.72)
		return nil
	}
	if mapLayout.ZoomOut.contains(float32(x), float32(y)) {
		g.zoomWorldMap(1.38)
		return nil
	}
	if mapLayout.ResetView.contains(float32(x), float32(y)) {
		g.resetWorldMapView()
		return nil
	}
	if mapLayout.Rename.contains(float32(x), float32(y)) {
		if coordinate, kind, ok := g.selectedMapCoordinate(); ok {
			g.mapMarkerTyping = true
			g.mapMarkerInput = coordinate.Label
			g.mapMarkerKind = kind
			g.mapEditingID = coordinate.ID
		}
		return nil
	}
	if mapLayout.Delete.contains(float32(x), float32(y)) {
		return g.deleteSelectedMapCoordinate()
	}
	if savedID, ok := g.worldMapDestinationAt(float32(x), float32(y), layout); ok {
		return g.startMapAutopilot(savedID)
	}
	if savedID, ok := g.worldMapCoordinateIconAt(float32(x), float32(y), mapLayout); ok {
		return g.startMapAutopilot(savedID)
	}
	return nil
}

func (g *game) startMapAutopilot(savedID string) error {
	g.mapSelectedID = savedID
	if !g.travel.SelectSaved(g.personalMap, savedID) || g.session == nil {
		return nil
	}
	return g.session.StartAutopilot(context.Background(), savedID)
}

func (g *game) worldMapCoordinateIconAt(x, y float32, layout worldMapLayout) (string, bool) {
	g.ensureWorldMapView()
	for id, coordinate := range g.personalMap.SavedCoordinates() {
		px, py, visible := projectMapPoint(coordinate.Point, g.mapViewCenter, g.mapViewRadius, layout.MapArea)
		if visible && math.Hypot(float64(px-x), float64(py-y)) <= 13 {
			return id, true
		}
	}
	return "", false
}

func (g *game) zoomWorldMap(factor float64) {
	if factor <= 0 {
		return
	}
	g.ensureWorldMapView()
	g.mapViewRadius = min(2_000_000, max(250, g.mapViewRadius*factor))
}

func (g *game) ensureWorldMapView() {
	if g.mapViewRadius > 0 {
		return
	}
	g.mapViewCenter, g.mapViewRadius = mapBounds(g.personalMap, g.stationPoint())
}

func (g *game) resetWorldMapView() {
	g.mapViewCenter, g.mapViewRadius = mapBounds(g.personalMap, g.stationPoint())
}

func (g *game) selectedMapCoordinate() (exploration.SavedCoordinate, mapCoordinateKind, bool) {
	if value, ok := g.personalMap.Destinations[g.mapSelectedID]; ok {
		return value, mapCoordinateDestination, true
	}
	if value, ok := g.personalMap.Markers[g.mapSelectedID]; ok {
		return value, mapCoordinateMarker, true
	}
	return exploration.SavedCoordinate{}, 0, false
}

func (g *game) deleteSelectedMapCoordinate() error {
	value, kind, ok := g.selectedMapCoordinate()
	if !ok {
		return nil
	}
	deleter, ok := g.saver.(mapCoordinateDeleter)
	if !ok {
		return nil
	}
	g.mapSelectedID = ""
	if kind == mapCoordinateDestination {
		return deleter.DeleteDestination(context.Background(), value.ID)
	}
	return deleter.DeleteMarker(context.Background(), value.ID)
}

func (g *game) updateMapMarkerInput() error {
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		g.cancelMapMarkerInput()
		return nil
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEnter) {
		return g.submitMapMarkerInputAt(time.Now())
	}
	// Tab is intentionally not consumed here: the world-map toggle binding
	// (default Tab) is a no-op while typing so the player does not lose their
	// label to an accidental map-close. This is deliberate and asymmetric with
	// the chat-input flow, which toggles chatTyping on Enter rather than
	// absorbing it.
	g.mapMarkerInput += string(ebiten.AppendInputChars(nil))
	if inpututil.IsKeyJustPressed(ebiten.KeyBackspace) && len(g.mapMarkerInput) > 0 {
		_, n := utf8.DecodeLastRuneInString(g.mapMarkerInput)
		g.mapMarkerInput = g.mapMarkerInput[:len(g.mapMarkerInput)-n]
	}
	return nil
}

func (g *game) cancelMapMarkerInput() {
	g.mapMarkerTyping = false
	g.mapMarkerInput = ""
	g.mapEditingID = ""
}

// submitMapMarkerInputAt persists exactly the kind selected by its explicit
// map action. Both legacy markers and named destinations are navigable saved
// locations; the kind only controls how the location is organized in storage.
func (g *game) submitMapMarkerInputAt(now time.Time) error {
	label := strings.TrimSpace(g.mapMarkerInput)
	id := g.mapEditingID
	g.cancelMapMarkerInput()
	if label == "" || g.saver == nil {
		return nil
	}
	var position movement.Point
	if existing, _, editing := g.selectedMapCoordinate(); editing && existing.ID == id {
		position = existing.Point
	} else {
		flight := g.flights[g.playerShipID]
		if flight == nil {
			return nil
		}
		position = flight.State.At(now).Position
	}
	prefix := "marker"
	if g.mapMarkerKind == mapCoordinateDestination {
		prefix = "destination"
	}
	if id == "" {
		id = fmt.Sprintf("%s-%d", prefix, now.UnixNano())
	}
	coord := exploration.SavedCoordinate{ID: id, Label: label, Point: position}
	if g.mapMarkerKind == mapCoordinateDestination {
		return g.saver.SaveDestination(context.Background(), coord)
	}
	return g.saver.SaveMarker(context.Background(), coord)
}

const showcaseHeroFXID = "showcase-hero"

// updateShipFX advances visual-only ship effects — engine throttle envelopes,
// idle hover bob, and trail emitter history — for whichever mode is active.
// Recorded trail positions are presentation copies; authoritative state is
// never touched here.
func (g *game) updateShipFX(now time.Time) {
	if g.shipFXs == nil {
		g.shipFXs = map[string]*shipFX{}
	}
	dt := now.Sub(g.lastFXUpdate).Seconds()
	if g.lastFXUpdate.IsZero() || dt <= 0 {
		g.lastFXUpdate = now
		return
	}
	g.lastFXUpdate = now

	active := map[string]struct{}{}
	advance := func(id string, emitterX, emitterY float32, frame int, size float32, flying bool) {
		fx := g.shipFXs[id]
		if fx == nil {
			fx = newShipFX(id)
			g.shipFXs[id] = fx
		}
		fx.advance(flying, dt, g.settings.ReducedEffects)
		dirX, dirY := engineDirection(frame)
		fx.emitPuff(emitterX, emitterY, dirX, dirY, size*0.45, g.settings.ReducedEffects)
		active[id] = struct{}{}
	}

	if g.showcase != nil {
		fixture := g.showcase
		ship := selectedShowcaseShip(fixture)
		frame := angleToFrame(g.showcaseShipAngle)
		ex, ey := engineEmitter(ship.ID, frame, ship.Size)
		advance(showcaseHeroFXID, ship.At.X+ex, ship.At.Y+ey, frame, ship.Size, fixture.HeroFlying)
	} else if g.session != nil && g.flights != nil {
		// History lives in world units so it survives camera pans; the emitter
		// anchor is defined in screen pixels, so scale it into world units.
		scale := float32(g.camera(now).Scale)
		if scale <= 0 {
			scale = 1
		}
		for id, flight := range g.flights {
			state := flight.PresentedAt(now)
			frame := g.shipFrame(id, g.shipAngles[id])
			shipDefinitionID := g.shipDefinitions[id]
			if id == g.session.Initial.World.PlayerShipID && g.currentShipID != "" {
				shipDefinitionID = g.currentShipID
			}
			size := shipWorldSize(shipDefinitionID)
			ex, ey := engineEmitter(shipDefinitionID, frame, size)
			advance(id, float32(state.Position.X)+ex/scale, float32(state.Position.Y)+ey/scale, frame, size, state.Speed > 0)
		}
	}
	for id := range g.shipFXs {
		if _, ok := active[id]; !ok {
			delete(g.shipFXs, id)
			delete(g.shipFrames, id)
		}
	}
}

func miningPairKey(shipID, asteroidID string) string { return shipID + "→" + asteroidID }

// updateMiningFX advances the client-side mining effects for whichever mode
// is active: scanning impact, debris simulation, and damage-stage bursts.
// Debris is intentionally per-client; nothing here feeds back into state.
func (g *game) updateMiningFX(now time.Time) {
	if g.miningFXs == nil {
		g.miningFXs = map[string]*miningFX{}
	}
	if g.miningStages == nil {
		g.miningStages = map[string]int{}
	}
	dt := now.Sub(g.lastMiningFXUpdate).Seconds()
	if g.lastMiningFXUpdate.IsZero() || dt <= 0 {
		g.lastMiningFXUpdate = now
		return
	}
	g.lastMiningFXUpdate = now

	active := map[string]struct{}{}
	g.miningByAsteroid = map[string]string{}
	advance := func(shipID, asteroidID, biomeID, familyID string, shipX, shipY, shipSpeed, shipVX, shipVY, astX, astY, radius, hpFraction float32, miningSpeed, drillStrength float64) {
		key := miningPairKey(shipID, asteroidID)
		fx := g.miningFXs[key]
		if fx == nil {
			fx = newMiningFX(key)
			g.miningFXs[key] = fx
		}
		stage := miningStageFor(hpFraction)
		if previous, seen := g.miningStages[asteroidID]; seen && stage > previous {
			fx.triggerStageBurst(astX, astY, g.effectTime, stage == miningStageCrumbling)
		}
		g.miningStages[asteroidID] = stage
		g.miningByAsteroid[asteroidID] = key
		fx.shipID, fx.asteroidID, fx.shipX, fx.shipY, fx.shipSpeed = shipID, asteroidID, shipX, shipY, shipSpeed
		fx.shipVX, fx.shipVY = shipVX, shipVY
		fx.astX, fx.astY, fx.radius, fx.stage = astX, astY, radius, stage
		fx.style = miningVisualStyleFor(biomeID, familyID)
		fx.beamCount = miningBeamCount(miningSpeed, drillStrength)
		var impacts [maxMiningBeams][2]float32
		for head := 0; head < fx.beamCount; head++ {
			ix, iy := fx.impactAtHead(g.effectTime, radius, head)
			impacts[head] = [2]float32{astX + ix, astY + iy}
		}
		ix, iy := impacts[0][0]-astX, impacts[0][1]-astY
		fx.advance(dt, shipX, shipY, astX+ix, astY+iy, stage, g.effectTime, true)
		fx.recordAdditionalBeamImpacts(dt, impacts, fx.beamCount)
		active[key] = struct{}{}
	}

	if g.showcase != nil {
		fixture := g.showcase
		if fixture.Mining && len(fixture.Ships) > 0 && len(fixture.Asteroids) > 0 {
			ship := selectedShowcaseShip(fixture)
			asteroid := &fixture.Asteroids[fixture.SelectedAsteroid]
			at := fixturePosition(*asteroid, g.effectTime)
			biomes := showcaseBackgroundBiomes()
			biome := biomes[g.showcaseBiomeIndex%len(biomes)]
			familyID := g.showcaseFamilyID()
			// The lab has no server, so the fixture rock slowly wears down to
			// demo every damage stage, then pops and respawns whole.
			depleted := false
			asteroid.HP -= float32(dt * g.showcaseWearRate)
			if asteroid.HP <= 0 {
				asteroid.HP, depleted = asteroid.MaxHP, true
			}
			fraction := float32(1)
			if asteroid.MaxHP > 0 {
				fraction = asteroid.HP / asteroid.MaxHP
			}
			advance(showcaseHeroFXID, asteroid.ID, biome.ID, familyID, ship.At.X, ship.At.Y, 0, 0, 0, at.X, at.Y, asteroid.Size/2, fraction, g.showcaseMiningSpeed, g.showcaseDrillPower)
			if depleted {
				if fx := g.miningFXs[miningPairKey(showcaseHeroFXID, asteroid.ID)]; fx != nil {
					fx.triggerDepletionBurstSized(at.X, at.Y, asteroid.Size/2)
				}
			}
		}
	} else if g.session != nil {
		for shipID, asteroidID := range g.activeMining {
			flight := g.flights[shipID]
			asteroid, ok := g.asteroids[asteroidID]
			if flight == nil || !ok {
				continue
			}
			shipState := flight.PresentedAt(now)
			position := gameclient.PredictedAsteroidPosition(asteroid.state, asteroid.receivedAt, now)
			shipVX, shipVY := float32(0), float32(0)
			if shipState.Speed > 0 {
				vx := shipState.Destination.X - shipState.Position.X
				vy := shipState.Destination.Y - shipState.Position.Y
				if dist := math.Hypot(vx, vy); dist > 0 {
					shipVX, shipVY = float32(vx/dist*shipState.Speed), float32(vy/dist*shipState.Speed)
				}
			}
			fraction := float32(1)
			if asteroid.state.GetMaxHp() > 0 {
				fraction = float32(asteroid.state.GetRemainingHp()) / float32(asteroid.state.GetMaxHp())
			}
			shipDefinition, _ := g.ship(g.shipDefinitions[shipID])
			advance(
				shipID, asteroidID, asteroid.state.GetBiomeId(), asteroid.state.GetFamilyId(),
				float32(shipState.Position.X), float32(shipState.Position.Y),
				float32(shipState.Speed), shipVX, shipVY,
				float32(position.X), float32(position.Y),
				asteroidDisplaySize(asteroid.state)*.5, fraction,
				shipDefinition.MiningSpeed, shipDefinition.DrillStrength,
			)
		}
	}
	for key, fx := range g.miningFXs {
		if _, ok := active[key]; ok {
			continue
		}
		if asteroid, ok := g.asteroids[fx.asteroidID]; ok && asteroid.state.GetRemainingHp() == 0 {
			fx.triggerDepletionBurstSized(fx.astX, fx.astY, fx.radius)
		}
		// Mining stopped or the pair vanished: stop spawning, let everything
		// already in flight finish, then retire the effect when drained. Keep
		// homing toward the ship's live position so in-flight rocks still land.
		shipX, shipY := fx.shipX, fx.shipY
		if flight := g.flights[fx.shipID]; flight != nil {
			state := flight.PresentedAt(now)
			shipX, shipY = float32(state.Position.X), float32(state.Position.Y)
			fx.shipSpeed = float32(state.Speed)
			fx.shipVX, fx.shipVY = 0, 0
			if state.Speed > 0 {
				vx := state.Destination.X - state.Position.X
				vy := state.Destination.Y - state.Position.Y
				if dist := math.Hypot(vx, vy); dist > 0 {
					fx.shipVX, fx.shipVY = float32(vx/dist*state.Speed), float32(vy/dist*state.Speed)
				}
			}
		}
		fx.advance(dt, shipX, shipY, fx.astX, fx.astY, fx.stage, g.effectTime, false)
		if fx.depleted() {
			delete(g.miningFXs, key)
		}
	}
	for id := range g.miningStages {
		if _, ok := g.miningByAsteroid[id]; !ok {
			delete(g.miningStages, id)
		}
	}
}

// miningLockGraceFraction is how far beyond the ship's mining range the hull
// keeps facing the targeted asteroid after the laser drops out of range. The
// server only reports MiningActive while in range, so without this margin the
// ship would snap back to its flight heading the instant it drifts past the
// range edge.
const miningLockGraceFraction = 0.5

// miningLockTargetID returns the asteroid a ship faces while mining it, or ""
// when the hull should follow normal flight facing. Remote ships lock only
// while the server broadcasts their laser as live. The local player also keeps
// facing for a small grace distance beyond its mining range, as long as mining
// is still intended and would resume the moment the ship is back in range.
func (g *game) miningLockTargetID(shipID string, shipPos movement.Point, now time.Time) string {
	if shipID != g.playerShipID {
		if g.activeMining != nil {
			return g.activeMining[shipID]
		}
		return ""
	}
	if g.mining == nil || g.mining.TargetAsteroidId == "" {
		return ""
	}
	if g.mining.MiningActive {
		return g.mining.TargetAsteroidId
	}
	if !g.mining.MiningIntent || !g.localMiningStillMineable() {
		return ""
	}
	asteroid, ok := g.asteroids[g.mining.TargetAsteroidId]
	if !ok || asteroid.state == nil {
		return ""
	}
	rangeLimit := g.localMiningRange()
	if rangeLimit <= 0 {
		return ""
	}
	position := gameclient.PredictedAsteroidPosition(asteroid.state, asteroid.receivedAt, now)
	if math.Hypot(position.X-shipPos.X, position.Y-shipPos.Y) > rangeLimit*(1+miningLockGraceFraction) {
		return ""
	}
	return g.mining.TargetAsteroidId
}

// localMiningStillMineable reports whether the targeted asteroid would still
// accept the laser right now, ignoring range. Cargo full, empty energy, and a
// depleted rock all end mining, so they must end the lock-on face too.
func (g *game) localMiningStillMineable() bool {
	if g.mining.Energy <= 0 {
		return false
	}
	if g.cargo != nil && g.cargo.Capacity > 0 && g.cargo.Used >= g.cargo.Capacity {
		return false
	}
	asteroid, ok := g.asteroids[g.mining.TargetAsteroidId]
	if !ok || asteroid.state == nil || asteroidIsDepleted(asteroid.state) {
		return false
	}
	return true
}

// localMiningRange returns the local ship's mining range from its authored
// definition, falling back to the entity-to-definition map when the owned-ship
// selection has not been received yet.
func (g *game) localMiningRange() float64 {
	defID := g.currentShipID
	if defID == "" {
		defID = g.shipDefinitions[g.playerShipID]
	}
	if ship, ok := g.ship(defID); ok {
		return ship.MiningRange
	}
	return 0
}

// shipTargetAngle decides the angle a ship should face: the asteroid it is
// mining (with the local grace zone beyond range), otherwise the flight
// destination while moving, otherwise the current angle. Mining lock-on is
// pure presentation; it never feeds back into movement or mining state.
func (g *game) shipTargetAngle(shipID string, state movement.State, now time.Time) float64 {
	if asteroidID := g.miningLockTargetID(shipID, state.Position, now); asteroidID != "" {
		if asteroid, ok := g.asteroids[asteroidID]; ok && asteroid.state != nil {
			position := gameclient.PredictedAsteroidPosition(asteroid.state, asteroid.receivedAt, now)
			dx, dy := position.X-state.Position.X, position.Y-state.Position.Y
			if dx != 0 || dy != 0 {
				return math.Atan2(-dy, dx)
			}
		}
	}
	dx := state.Destination.X - state.Position.X
	dy := state.Destination.Y - state.Position.Y
	if dx == 0 && dy == 0 || state.Speed <= 0 {
		return g.shipAngles[shipID]
	}
	return math.Atan2(-dy, dx)
}

func (g *game) updateShipAngles(now time.Time) {
	if g.flights == nil || g.shipAngles == nil {
		return
	}
	dt := now.Sub(g.lastAngleUpdate).Seconds()
	if dt <= 0 {
		return
	}
	g.lastAngleUpdate = now
	const rotationSpeed = 5.0
	for id, flight := range g.flights {
		target := g.shipTargetAngle(id, flight.State.At(now), now)
		diff := shortestAngleDiff(target, g.shipAngles[id])
		maxStep := rotationSpeed * dt
		if math.Abs(diff) <= maxStep {
			g.shipAngles[id] = target
		} else {
			g.shipAngles[id] += math.Copysign(maxStep, diff)
		}
		g.shipAngles[id] = math.Mod(g.shipAngles[id], 2*math.Pi)
		if g.shipAngles[id] < 0 {
			g.shipAngles[id] += 2 * math.Pi
		}
		g.advanceShipFrame(id, g.shipAngles[id])
	}
}

// shipFrameHysteresis is the extra angular travel (as a fraction of one
// sprite frame) beyond a frame boundary required before the displayed frame
// switches. angleToFrame rounds to the nearest frame, so a target angle
// resting near a boundary would flap the sprite back and forth every rendered
// frame. The dead band of 2*hysteresis frame widths makes switching
// impossible for noise alone, while the catch-up loop keeps fast rotations
// animating at full speed.
const shipFrameHysteresis = 0.3

// advanceShipFrame moves the displayed sprite frame toward the ship's angle
// with hysteresis. It is the only frame source for the sprite and the engine
// anchor, so both stay consistent.
func (g *game) advanceShipFrame(id string, angle float64) {
	if g.shipFrames == nil {
		g.shipFrames = map[string]int{}
	}
	current, ok := g.shipFrames[id]
	if !ok {
		g.shipFrames[id] = angleToFrame(angle)
		return
	}
	w := 2 * math.Pi / spriteSheetFrames
	threshold := w * (0.5 + shipFrameHysteresis)
	d := shortestAngleDiff(angle, float64(current)*w)
	for d > threshold {
		current = (current + 1) % spriteSheetFrames
		d -= w
	}
	for d < -threshold {
		current = (current + spriteSheetFrames - 1) % spriteSheetFrames
		d += w
	}
	g.shipFrames[id] = current
}

// shipFrame returns the hysteresis-selected sprite frame for a ship, falling
// back to direct rounding when no frame has been selected yet.
func (g *game) shipFrame(id string, angle float64) int {
	if frame, ok := g.shipFrames[id]; ok {
		return frame
	}
	return angleToFrame(angle)
}

func (g *game) updateDestinationInput(playerShipID string, pressed, down bool, world movement.Point, overInteractive bool, now time.Time) (movement.Point, bool) {
	ship, authored := g.ship(g.currentShipID)
	if !authored {
		return movement.Point{}, false
	}
	point, send := g.input.Update(pressed, down, world, overInteractive, now)
	if g.input.Predicting() {
		g.predictOrdinaryDestination(playerShipID, world, ship.Speed, now)
	} else if send {
		// A release-time publication carries the final cursor destination. Keep
		// local prediction on that exact wire-canonical point through arrival.
		g.predictOrdinaryDestination(playerShipID, point, ship.Speed, now)
	}
	return point, send
}

func (g *game) predictOrdinaryDestination(playerShipID string, point movement.Point, speed float64, now time.Time) {
	g.travel.ActiveAutopilot = nil
	ordinary := point
	g.travel.OrdinaryDestination = &ordinary
	flight := g.flights[playerShipID]
	if flight == nil {
		flight = &gameclient.Flight{}
		g.flights[playerShipID] = flight
	}
	g.ensureShipAngle(playerShipID)
	flight.Predict(point, speed, now)
}

func screenPointAt(cursor, point presentation.Point, radius float32) bool {
	return math.Hypot(float64(cursor.X-point.X), float64(cursor.Y-point.Y)) <= float64(radius)
}

func shipAt(world movement.Point, flights map[string]*gameclient.Flight, ownID string, now time.Time, radius float64) bool {
	_, ok := shipIDAt(world, flights, ownID, now, radius)
	return ok
}

func shipIDAt(world movement.Point, flights map[string]*gameclient.Flight, ownID string, now time.Time, radius float64) (string, bool) {
	for id, flight := range flights {
		if id == ownID {
			continue
		}
		position := flight.RemoteAt(now).Position
		if math.Hypot(world.X-position.X, world.Y-position.Y) <= radius {
			return id, true
		}
	}
	return "", false
}

func clampMutePage(page, total, pageSize int) int {
	if pageSize <= 0 || total <= 0 {
		return 0
	}
	return max(0, min(page, (total-1)/pageSize))
}

func mutePageWindow(total, page, pageSize int) (start, end, current, pages int) {
	if pageSize <= 0 {
		pageSize = 1
	}
	current = clampMutePage(page, total, pageSize)
	pages = max(1, (total+pageSize-1)/pageSize)
	start = min(total, current*pageSize)
	end = min(total, start+pageSize)
	return
}

func (g *game) applyStationState(state *spaceminerpb.StationState) {
	if state == nil {
		return
	}
	changed := g.station == nil || g.station.Docked != state.Docked
	g.station = state
	g.currentShipID = state.SelectedShipId
	g.credits = state.Credits
	g.syncStationShipIndex()
	if changed {
		g.dismissProfile(profileDismissInput{stationTransition: true})
		if state.Docked {
			// The workspace is never opened automatically: docking, reconnects,
			// and fresh logins land on the calm world view with the ship parked
			// at the station and the "OPEN STATION" affordance above the console.
			// The player enters the station on purpose (station key, the enter
			// button on the return summary, or recovery), so first-time players
			// are never confronted with a wall of station panels.
			if g.returnSummaryOpen || g.settingsOpen || g.controlsOpen || g.worldMapOpen || g.deathNoticeOpen {
				g.stationOpen = false
			}
		} else {
			g.stationOpen = false
			g.returnSummaryOpen = false
			g.salePending = false
		}
		slog.Info("station workspace state", "docked", state.Docked, "open", g.stationOpen)
	}
}

func (g *game) syncStationShipIndex() {
	if g.station == nil {
		return
	}
	ships := append([]session.ShipDefinition(nil), g.content.ships...)
	sort.Slice(ships, func(i, j int) bool { return ships[i].Name < ships[j].Name })
	for i, ship := range ships {
		if ship.ID == g.station.SelectedShipId {
			g.stationShipIndex = i
			g.stationShipCursorID = ship.ID
			return
		}
	}
	if g.stationShipIndex >= len(ships) {
		g.stationShipIndex = 0
	}
	if len(ships) > 0 {
		g.stationShipCursorID = ships[g.stationShipIndex].ID
	}
}

func (g *game) applyExpeditionSummary(summary *spaceminerpb.ExpeditionSummary) {
	if summary == nil || (summary.Id != "" && summary.Id == g.lastSummaryID) {
		return
	}
	g.expeditionSummary = summary
	g.saleResult = nil
	g.salePending = false
	g.openReturnSummaryModal()
	g.lastSummaryID = summary.Id
}

func (g *game) applyDeathNotice(notice *spaceminerpb.DeathNotice) {
	if notice == nil {
		return
	}
	g.deathNotice = notice
	g.closeWorkspaceOverlays()
	g.deathNoticeOpen = true
}

func (g *game) enterStationFromSummary() {
	if g.station == nil || !g.station.Docked {
		return
	}
	g.openStationWorkspace()
	g.stationTab = 0
}

func (g *game) dismissReturnSummary() {
	g.returnSummaryOpen = false
	g.stationOpen = false
}

func (g *game) handleReturnSummaryClick(x, y float32, layout interfaceLayout) error {
	r := layout.Station
	if returnSummaryContinueRect(r).contains(x, y) {
		g.dismissReturnSummary()
		return nil
	}
	if returnSummaryEnterRect(r).contains(x, y) {
		g.enterStationFromSummary()
		return nil
	}
	if returnSummarySellRect(r).contains(x, y) && g.station != nil && g.station.Docked &&
		g.cargo != nil && len(g.cargo.Items) > 0 && !g.salePending && g.session != nil {
		g.saleResult = nil
		g.salePending = true
		if err := g.session.SellCargo(context.Background()); err != nil {
			g.salePending = false
			return err
		}
	}
	return nil
}

func (g *game) stationAccess() (string, bool) {
	if g.station == nil {
		return "STATION  ·  STATUS UNAVAILABLE", false
	}
	if !g.station.Docked {
		action := "RETURN TO STATION"
		if g.returningToStation() {
			action = "RETURNING TO STATION"
		}
		return g.settings.Bindings["station"] + "  ·  " + action, true
	}
	action := "OPEN STATION"
	if g.stationOpen {
		action = "CLOSE STATION"
	}
	return g.settings.Bindings["station"] + "  ·  " + action, true
}

func (g *game) toggleStation() bool {
	if g.station == nil || !g.station.Docked {
		return false
	}
	if g.stationOpen {
		g.stationOpen = false
		return true
	}
	g.openStationWorkspace()
	return true
}

func (g *game) activateStation(now time.Time) error {
	if g.station == nil {
		return nil
	}
	if g.station.Docked {
		g.toggleStation()
		return nil
	}
	return g.returnToStation(now)
}

func (g *game) returnToStation(now time.Time) error {
	if g.sendMoveTo == nil {
		return nil
	}
	ship, authored := g.ship(g.currentShipID)
	if !authored {
		return nil
	}
	station := g.stationPoint()
	g.predictOrdinaryDestination(g.playerShipID, station, ship.Speed, now)
	return g.sendMoveTo(context.Background(), station)
}

func (g *game) returningToStation() bool {
	if g.travel.OrdinaryDestination == nil {
		return false
	}
	return *g.travel.OrdinaryDestination == g.stationPoint()
}

func (g *game) stationPoint() movement.Point {
	return movement.Point{X: g.content.world.StationX, Y: g.content.world.StationY}
}

func (g *game) triggerCue(cue assets.Cue) {
	if g.cueSink != nil {
		g.cueSink(cue)
	}
	if g.assets != nil {
		g.assets.play(cue, g.settings.MasterVolume)
	}
}

func (g *game) applyInterestEvent(event gameclient.EntityEvent, receivedAt time.Time) bool {
	if event.LeftEntityID != "" {
		delete(g.flights, event.LeftEntityID)
		delete(g.shipDefinitions, event.LeftEntityID)
		delete(g.shipTitles, event.LeftEntityID)
		delete(g.asteroids, event.LeftEntityID)
		return true
	}
	if event.Asteroid != nil {
		g.asteroids[event.Asteroid.AsteroidId] = asteroidView{state: event.Asteroid, receivedAt: receivedAt}
		return true
	}
	return false
}

func (g *game) applyMiningState(next *spaceminerpb.PlayerMiningState, now time.Time) {
	if next == nil {
		return
	}
	if next.MiningActive && (g.mining == nil || !g.mining.MiningActive) {
		g.triggerCue(assets.CueMining)
	}
	// The battery just ran dry: flash the ENERGY arc so the reason the laser
	// stopped is readable without studying the numbers.
	if g.mining != nil && next.Energy <= 0 && g.mining.Energy > 0 {
		g.energyAlertAt = now
	}
	previousStage := g.hullCrisis.Stage
	g.hullCrisis.Stage = hullWarningStage(next.Hull, next.MaxHull)
	if g.hullCrisis.Stage == 4 && previousStage < 4 {
		g.hullCrisis.FailedAt = now
		g.hullCrisis.FailureSeen = true
	}
	if g.mining == nil || next.TargetAsteroidId != g.mining.TargetAsteroidId || !next.MiningIntent || next.MiningActive {
		g.miningRejection = ""
	}
	g.mining = next
}

func (g *game) applyCargoUpdate(next *spaceminerpb.CargoUpdate, now time.Time) {
	if next == nil {
		return
	}
	wasFull := g.cargo != nil && g.cargo.Capacity > 0 && g.cargo.Used >= g.cargo.Capacity
	isFull := next.Capacity > 0 && next.Used >= next.Capacity
	if isFull && !wasFull {
		g.triggerCue(assets.CueCargoFull)
		g.cargoAlertAt = now
		if g.mining != nil && g.mining.TargetAsteroidId != "" {
			g.pushStatusPopup(g.mining.TargetAsteroidId, "CARGO FULL  ·  SELL AT STATION", color.RGBA{R: 255, G: 76, B: 67, A: 255}, now)
		}
	}
	g.cargo = next
}

func (g *game) applyProgressNotification(value *spaceminerpb.ProgressNotification, now time.Time) {
	if value == nil {
		return
	}
	if g.seenNotifications == nil {
		g.seenNotifications = map[string]struct{}{}
	}
	if _, seen := g.seenNotifications[value.Id]; seen {
		return
	}
	notification, ok := notificationFromWire(value, now)
	if !ok {
		return
	}
	g.notifications = append(g.notifications, notification)
	g.recentNotifications = append(g.recentNotifications, notification)
	if len(g.recentNotifications) > 24 {
		g.recentNotifications = g.recentNotifications[len(g.recentNotifications)-24:]
	}
	g.seenNotifications[value.Id] = struct{}{}
	switch value.Kind {
	case spaceminerpb.ProgressNotificationKind_PROGRESS_NOTIFICATION_DISCOVERY:
		g.triggerCue(assets.CueDiscovery)
	case spaceminerpb.ProgressNotificationKind_PROGRESS_NOTIFICATION_ACHIEVEMENT:
		g.triggerCue(assets.CueAchievement)
	}
}

func (g *game) applySaleResult(result *spaceminerpb.SaleResult) {
	if result == nil {
		return
	}
	g.saleResult = result
	g.salePending = false
	if result.Accepted {
		g.triggerCue(assets.CueSelling)
	}
}

func (g *game) applyShipSelectionResult(result *spaceminerpb.ShipSelectionResult) {
	if result == nil {
		return
	}
	g.selectionResult = result
	g.purchaseResult = nil
	if !result.Accepted {
		return
	}
	g.currentShipID = result.ShipId
	if g.station != nil {
		g.station.SelectedShipId = result.ShipId
		g.syncStationShipIndex()
	}
	g.triggerCue(assets.CueShipSelection)
}

func (g *game) applyTitleSelectionResult(result *spaceminerpb.TitleSelectionResult) {
	if result == nil {
		return
	}
	g.titleSelectionResult = result
	if result.Accepted && g.station != nil {
		g.station.SelectedTitle = result.Title
	}
}

func (g *game) beginProfileRequest(accountID string) uint64 {
	g.nextProfileRequestID++
	if g.nextProfileRequestID == 0 {
		g.nextProfileRequestID++
	}
	g.profileAccountID = accountID
	g.profileRequestID = g.nextProfileRequestID
	g.profile = nil
	g.profileOpen = true
	return g.profileRequestID
}

func (g *game) selectChatIdentity(accountID string) uint64 {
	if g.chatAdministrator {
		g.moderationAccountID = accountID
	}
	return g.beginProfileRequest(accountID)
}

func (g *game) requestProfile(accountID string) error {
	requestID := g.profileRequestID
	if !g.profileOpen || g.profileAccountID != accountID || requestID == 0 {
		requestID = g.beginProfileRequest(accountID)
	}
	if err := g.session.GetProfile(context.Background(), accountID, requestID); err != nil {
		g.closeProfile()
		return err
	}
	return nil
}

func (g *game) closeProfile() {
	g.profile = nil
	g.profileOpen = false
	g.profileAccountID = ""
	g.profileRequestID = 0
}

func (g *game) dismissProfile(input profileDismissInput) bool {
	if !g.profileOpen || !(input.escape || input.closeButton || input.modalTransition || input.stationTransition) {
		return false
	}
	g.closeProfile()
	return true
}

func (g *game) applyProfile(profile *spaceminerpb.PublicProfile) bool {
	if profile == nil || !g.profileOpen || g.profileRequestID == 0 || profile.RequestId != g.profileRequestID {
		return false
	}
	g.profile = profile
	return true
}

func (g *game) chatIdentityMarker(accountID string) string {
	marker := ""
	if g.profileOpen && accountID == g.profileAccountID {
		marker = "PROFILE · "
	}
	if g.chatAdministrator && accountID == g.moderationAccountID {
		marker += "ADMIN TARGET · "
	}
	return marker
}

func recoveredTravel(updates []*spaceminerpb.MovementUpdate, playerShipID string) gameclient.TravelPresentation {
	var result gameclient.TravelPresentation
	for _, update := range updates {
		if update.ShipId == playerShipID {
			result.ApplyAuthoritative(update)
			break
		}
	}
	return result
}

func (g *game) worldMapDestinationAt(x, y float32, layout interfaceLayout) (string, bool) {
	rows := worldMapPanelLayout(layout.Map).Destinations
	if !rows.contains(x, y) {
		return "", false
	}
	index := int((y - rows.y) / 34)
	values := sortedCoordinates(g.personalMap.SavedCoordinates())
	if index < 0 || index >= len(values) {
		return "", false
	}
	return values[index].ID, true
}

func (g *game) handleSettingsClick(x, y float32, layout interfaceLayout) {
	l := settingsPanelLayout(layout.Map)
	if l.Close.contains(x, y) {
		g.settingsOpen = false
		g.settingsSlider = ""
		return
	}
	if !l.Panel.contains(x, y) {
		g.settingsOpen = false
		g.settingsSlider = ""
		return
	}
	action := ""
	for name, row := range l.Rows {
		if row.contains(x, y) {
			action = name
			break
		}
	}
	switch action {
	case "vsync":
		g.settings.VSync = !g.settings.VSync
		ebiten.SetVsyncEnabled(g.settings.VSync)
	case "volume":
		g.settingsSlider = action
		g.updateSettingsSlider(action, x, l)
	case "ui_scale", "text_scale":
		g.settingsSlider = action
		g.updateSettingsSlider(action, x, l)
	case "reduced":
		g.settings.ReducedEffects = !g.settings.ReducedEffects
	case "background":
		g.settings.SpaceBackground = !g.settings.SpaceBackground
	case "quality":
		g.settings.BackgroundQuality = nextBackgroundQuality(g.settings.BackgroundQuality)
	case "indicators":
		g.settings.ColorblindIndicators = !g.settings.ColorblindIndicators
	case "own_label":
		g.settings.ShowOwnShipLabel = !g.settings.ShowOwnShipLabel
	case "chat":
		g.settings.Panels["chat"] = !g.settings.Panels["chat"]
	case "lock_heading", "mine", "world_map", "cancel_autopilot", "station", "diagnostics", "settings", "controls":
		g.beginRebind(action)
	}
	g.persistSettings()
}

func settingsSliderAt(layout settingsLayout, x, y float32) (string, bool) {
	for _, action := range settingsSliderActions() {
		if layout.Rows[action].contains(x, y) {
			return action, true
		}
	}
	return "", false
}

func settingsSliderTrack(r rectangle) rectangle {
	const (
		padding = float32(10)
		height  = float32(4)
	)
	return rectangle{
		x:      r.x + padding,
		y:      r.y + r.height - height - 4,
		width:  max(1, r.width-2*padding),
		height: height,
	}
}

func (g *game) updateSettingsSlider(action string, x float32, layout settingsLayout) {
	row, ok := layout.Rows[action]
	if !ok {
		return
	}
	track := settingsSliderTrack(row)
	fraction := float64((x - track.x) / max(1, track.width))
	value, ok := settingsSliderValue(action, fraction)
	if !ok {
		return
	}
	switch action {
	case "volume":
		g.settings.MasterVolume = value
	case "ui_scale":
		g.settings.UIScale = value
	case "text_scale":
		g.settings.TextScale = value
	default:
		return
	}
	g.bindingFeedback = fmt.Sprintf("%s  %s", settingsSliderLabel(action), settingsPercent(value))
}

func settingsSliderLabel(action string) string {
	switch action {
	case "volume":
		return "MASTER AUDIO"
	case "ui_scale":
		return "HUD SCALE"
	case "text_scale":
		return "TEXT SCALE"
	default:
		return "SETTING"
	}
}

func (g *game) persistSettings() {
	if g.settingsPath != "" {
		_ = SaveSettings(g.settingsPath, g.settings)
	}
}

func (g *game) beginRebind(action string) {
	g.rebindingAction = action
	g.bindingFeedback = "Press a unique key for " + action
}

func (g *game) justPressed(action string) bool {
	key, ok := bindingKey(g.settings.Bindings[action])
	return ok && inpututil.IsKeyJustPressed(key)
}

func (g *game) uiAt(x, y float32, layout interfaceLayout) bool {
	if g.worldMapOpen || g.settingsOpen {
		return true
	}
	if g.controlsOpen {
		return true
	}
	if g.returnSummaryOpen {
		return true
	}
	if g.stationOpen && layout.Station.contains(x, y) {
		return true
	}
	if g.profileOpen && layout.Profile.contains(x, y) {
		return true
	}
	// Only the visible console element owns input. The console bounds are a
	// wide invisible box around the minimap and metric arcs; letting the whole
	// box swallow clicks would block world movement in a large dead zone left,
	// right, and above the minimap.
	if layout.FlightConsole.Minimap.contains(x, y) {
		return true
	}
	if panelExpanded(g.settings, "chat") && layout.Chat.contains(x, y) {
		return true
	}
	if layout.ChatToggle.contains(x, y) ||
		layout.MapButton.contains(x, y) || layout.SettingsButton.contains(x, y) ||
		layout.DiagnosticsButton.contains(x, y) {
		return true
	}
	if g.settings.Diagnostics && layout.Diagnostics.contains(x, y) {
		return true
	}
	return false
}

func (g *game) camera(now time.Time) presentation.Camera {
	center := movement.Point{}
	if flight := g.flights[g.session.Initial.World.PlayerShipID]; flight != nil {
		center = flight.PresentedAt(now).Position
	}
	if g.cameraCenterOverride != nil {
		center = *g.cameraCenterOverride
		return presentation.NewCamera(center, float64(g.width), float64(g.height))
	}
	// Camera lookahead shifts the view toward where the ship is flying so the
	// world streams past with a sense of speed, and settles back to dead centre
	// when the ship stops. Presentation only: the ship itself never moves off
	// its authoritative position.
	if g.cameraLookahead > 0 {
		if flight := g.flights[g.session.Initial.World.PlayerShipID]; flight != nil {
			velocity := movementVelocity(flight.PresentedAt(now))
			desired := movement.Point{X: velocity.X * g.cameraLookahead, Y: velocity.Y * g.cameraLookahead}
			g.cameraLookaheadOffset = approachPoint(g.cameraLookaheadOffset, desired, now, &g.lastLookaheadUpdate, 5)
			center.X += g.cameraLookaheadOffset.X
			center.Y += g.cameraLookaheadOffset.Y
		}
	} else {
		g.cameraLookaheadOffset = movement.Point{}
	}
	return presentation.NewCamera(center, float64(g.width), float64(g.height))
}

func asteroidAt(world movement.Point, asteroids map[string]asteroidView, now time.Time, radius float64) (string, bool) {
	closest, closestDistance := "", math.MaxFloat64
	for id, asteroid := range asteroids {
		if asteroidIsDepleted(asteroid.state) {
			continue
		}
		position := gameclient.PredictedAsteroidPosition(asteroid.state, asteroid.receivedAt, now)
		distance := math.Hypot(world.X-position.X, world.Y-position.Y)
		hitRadius := max(radius, asteroidHitRadius(asteroid.state))
		if distance <= hitRadius && distance <= closestDistance {
			closest, closestDistance = id, distance
		}
	}
	return closest, closest != ""
}

func savedDestinationAt(world movement.Point, destinations map[string]exploration.SavedCoordinate, radius float64) (string, bool) {
	closest, closestDistance := "", radius
	for id, saved := range destinations {
		distance := math.Hypot(world.X-saved.Point.X, world.Y-saved.Point.Y)
		if distance <= closestDistance {
			closest, closestDistance = id, distance
		}
	}
	return closest, closest != ""
}

func personalMapFromWire(value *spaceminerpb.PersonalMap) exploration.Map {
	result := exploration.NewMap()
	for _, tile := range value.RevealedTiles {
		result.Tiles[exploration.Tile{X: tile.X, Y: tile.Y}] = struct{}{}
	}
	for _, id := range value.DiscoveredBiomeIds {
		result.Biomes[id] = struct{}{}
	}
	for _, saved := range value.Destinations {
		if saved.Coordinate != nil {
			result.Destinations[saved.Id] = exploration.SavedCoordinate{ID: saved.Id, Label: saved.Label, Point: movement.Dequantize(saved.Coordinate.X, saved.Coordinate.Y)}
		}
	}
	for _, saved := range value.Markers {
		if saved.Coordinate != nil {
			result.Markers[saved.Id] = exploration.SavedCoordinate{ID: saved.Id, Label: saved.Label, Point: movement.Dequantize(saved.Coordinate.X, saved.Coordinate.Y)}
		}
	}
	return result
}

func (g *game) setPersonalMap(value exploration.Map) {
	g.personalMap = value
	g.mapRevision++
	g.mapTileGroups = nil
}

func (g *game) explorationTileSize() float64 {
	if g.session != nil && g.session.Initial.ExplorationTileSize > 0 {
		return g.session.Initial.ExplorationTileSize
	}
	return 250
}

func interactiveAt(x, y float32, scene presentation.Scene) bool {
	for _, object := range scene.Placeholders {
		half := object.Size / 2
		if x >= object.At.X-half && x <= object.At.X+half && y >= object.At.Y-half && y <= object.At.Y+half {
			return true
		}
	}
	return false
}

func (r rectangle) contains(x, y float32) bool {
	return x >= r.x && x <= r.x+r.width && y >= r.y && y <= r.y+r.height
}

func fillPanel(screen *ebiten.Image, panel rectangle, fill, stroke color.RGBA) {
	drawQuietPanel(screen, panel, fill, stroke)
}

func (g *game) Layout(outsideWidth, outsideHeight int) (int, int) {
	if outsideWidth > 0 && outsideHeight > 0 {
		g.width, g.height = outsideWidth, outsideHeight
	}
	return g.width, g.height
}

func (g *game) Draw(screen *ebiten.Image) {
	drawStarted := time.Now()
	if g.assets != nil && g.assets.fonts != nil {
		activeFontRuntime = g.assets.fonts
	}
	palette := uiPalette{
		space:    color.RGBA{R: 4, G: 9, B: 20, A: 255},
		star:     color.RGBA{R: 148, G: 190, B: 214, A: 180},
		cyan:     color.RGBA{R: 72, G: 224, B: 226, A: 255},
		cyanSoft: color.RGBA{R: 31, G: 101, B: 119, A: 190},
		amber:    color.RGBA{R: 255, G: 183, B: 77, A: 255},
		cargo:    color.RGBA{R: 255, G: 151, B: 49, A: 255},
		magenta:  color.RGBA{R: 222, G: 117, B: 244, A: 255},
		panel:    color.RGBA{R: 7, G: 18, B: 32, A: 244},
		text:     color.RGBA{R: 224, G: 242, B: 246, A: 255},
		muted:    color.RGBA{R: 125, G: 158, B: 173, A: 255},
		danger:   color.RGBA{R: 255, G: 76, B: 67, A: 255},
		grid:     color.RGBA{R: 18, G: 38, B: 54, A: 72},
		trace:    color.RGBA{R: 42, G: 68, B: 86, A: 150},
	}

	screen.Fill(palette.space)
	if g.session == nil && g.showcase != nil {
		g.drawShowcase(screen, palette)
		g.frame.Draw = time.Since(drawStarted)
		g.frame.finish(time.Now())
		return
	}
	for i, star := range g.scene.Stars {
		radius := float32(1 + i%3)
		vector.FillCircle(screen, star.X, star.Y, radius, palette.star, true)
	}

	for _, object := range g.scene.Placeholders {
		drawPlaceholder(screen, object, palette.amber, palette.panel, palette.text)
	}
	if g.session == nil {
		g.drawShowcaseHUD(screen, palette)
		return
	}

	now := time.Now()
	if !g.session.InputEnabled() {
		layout := layoutFor(g.width, g.height, g.settings.UIScale)
		if panelExpanded(g.settings, "chat") {
			g.drawChatPanel(screen, layout.Chat, palette)
		}
		g.drawRecoveryOverlay(screen, palette)
		g.frame.Draw = time.Since(drawStarted)
		g.frame.finish(now)
		return
	}
	camera := g.camera(now)
	position := camera.Center
	biome := biomeAt(position, g.content.world, g.content.biomes)
	transition := g.worldTransition
	if g.currentBiomeID == "" {
		transition = backgroundTransitionAt(position, movement.Point{}, g.content.world, g.content.biomes)
	}
	g.drawSpaceBackground(screen, position, transition)
	worldStarted := time.Now()
	g.render = renderFrameStats{TotalObjects: 1 + len(g.flights) + len(g.asteroids), TotalPlayerShips: len(g.flights)}
	station := movement.Point{X: g.content.world.StationX, Y: g.content.world.StationY}
	stationAt := camera.WorldToScreen(station)
	if visibleInViewport(stationAt, float32(g.content.world.SafeZoneRadius*camera.Scale*2), g.width, g.height) {
		vector.StrokeCircle(screen, stationAt.X, stationAt.Y, float32(g.content.world.SafeZoneRadius*camera.Scale), 4, palette.cyanSoft, true)
	}
	if visibleInViewport(stationAt, stationPresentationSize, g.width, g.height) {
		if !g.drawStationSprite(screen, stationAt, stationPresentationSize, g.content.world.StationName, g.content.world.StationVisual, palette) {
			g.drawPresentationObject(screen, stationAt, stationPresentationSize, g.content.world.StationName, g.content.world.StationVisual, palette.cyan, palette)
		}
		g.render.DrawnObjects++
	}
	asteroidEntries := g.sortedAsteroidRenderEntries(camera, now)
	// Decorative rubble belongs to the field, not to gameplay entities. Its
	// broad shared-axis offsets make a continuous belt instead of two obvious
	// children attached to every mineable asteroid.
	drawBeltStones := func(foreground bool) {
		for _, entry := range asteroidEntries {
			asteroid := entry.view
			if asteroid.state.GetPosition() == nil && asteroid.state.GetOrbit() == nil {
				continue
			}
			// The cluster travels with its authoritative parent, while each stud
			// adds a separate deterministic local drift below.
			anchorPosition := entry.worldPosition
			parentFloatX, parentFloatY := asteroidFloatOffset(asteroid.state, g.effectTime, g.settings.ReducedEffects)
			stones, count := decorativeBeltStones(asteroid.state)
			for i := 0; i < count; i++ {
				stone := stones[i]
				if (stone.depth > 1) != foreground {
					continue
				}
				worldX := anchorPosition.X + float64(stone.offsetX)
				worldY := anchorPosition.Y + float64(stone.offsetY)
				stoneAt := presentation.Point{
					X: float32(g.width)*.5 + float32((worldX-camera.Center.X)*camera.Scale)*stone.depth,
					Y: float32(g.height)*.5 + float32((worldY-camera.Center.Y)*camera.Scale)*stone.depth,
				}
				freeX, freeY := asteroidStudFreeOffset(stone, g.effectTime, g.settings.ReducedEffects)
				stoneAt.X += (parentFloatX + freeX) * stone.depth
				stoneAt.Y += (parentFloatY + freeY) * stone.depth
				size := stone.size * stone.depth
				if !visibleInViewport(stoneAt, size, g.width, g.height) {
					continue
				}
				g.drawAsteroidStudSpriteHashed(
					screen, stoneAt, size,
					asteroid.state.FamilyId, asteroid.state.BiomeId, stone.visualHash, 1,
				)
			}
		}
	}
	drawBeltStones(false)
	// Auras sit behind mineable silhouettes so material color can glow through
	// the field without bleaching the authored asteroid surface.
	g.drawAsteroidWorldGlowPass(screen, asteroidEntries)
	// The out-of-range cue is deliberately minimal: a pulsing chevron stack
	// near the ship pointing at the target, nothing when in range.
	g.drawTargetRangeIndicator(screen, camera, now)
	// Navigation belongs to the world plane. Draw it before ships so a nearby
	// destination never stamps a bright glyph over the controlled hull.
	if g.travel.ActiveAutopilot != nil {
		at := camera.WorldToScreen(*g.travel.ActiveAutopilot)
		if visibleInViewport(at, 34, g.width, g.height) {
			drawWaypointIcon(screen, at, 14, palette.cyan, true)
		}
	} else if g.travel.OrdinaryDestination != nil {
		at := camera.WorldToScreen(*g.travel.OrdinaryDestination)
		if visibleInViewport(at, 30, g.width, g.height) {
			drawWaypointIcon(screen, at, 13, palette.amber, false)
		}
	}
	drawShip := func(id string, flight *gameclient.Flight) {
		state := flight.PresentedAt(now)
		at := camera.WorldToScreen(state.Position)
		clr := palette.cyan
		shipID := g.shipDefinitions[id]
		if id == g.session.Initial.World.PlayerShipID && g.currentShipID != "" {
			shipID = g.currentShipID
		}
		size := shipWorldSize(shipID)
		if id != g.session.Initial.World.PlayerShipID {
			clr = palette.amber
		}
		if visibleInViewport(at, size, g.width, g.height) {
			angle := g.shipAngles[id]
			visual := shipVisualForDefinition(shipID, g.content.ships)
			throttle := float32(1.0)
			// Draw the hysteresis-selected frame: feeding its exact center
			// angle keeps the sprite and the engine anchor on the same frame
			// and makes boundary flapping impossible.
			frame := g.shipFrame(id, angle)
			angle = float64(frame) * 2 * math.Pi / spriteSheetFrames
			if fx := g.shipFXs[id]; fx != nil {
				throttle = float32(fx.throttle)
				fxTime := g.effectTime
				if g.settings.ReducedEffects {
					fxTime = 0
				}
				ex, ey := engineEmitter(shipID, frame, size)
				scale := float32(camera.Scale)
				if scale <= 0 {
					scale = 1
				}
				fx.drawTrail(screen, func(x, y float32) (float32, float32) {
					p := camera.WorldToScreen(movement.Point{X: float64(x), Y: float64(y)})
					return p.X, p.Y
				}, float32(state.Position.X)+ex/scale, float32(state.Position.Y)+ey/scale, frame, size, throttle, fxTime)
				at.Y += fx.bobOffset(size)
			}
			label := shipWorldLabel(id, g.session.Initial.World.PlayerShipID, g.session.Initial.Identity.DisplayName)
			if id == g.session.Initial.World.PlayerShipID && !g.settings.ShowOwnShipLabel {
				// The local player's own name stays off the world by default;
				// remote players always keep their labels.
				label = ""
			}
			g.drawRotatingObjectWithTitle(
				screen, at, size,
				label,
				g.shipTitleForWorldLabel(id), shipID, visual, angle, clr, palette, throttle,
			)
			g.render.DrawnObjects++
			g.render.DrawnPlayerShips++
		}
	}
	for _, entry := range asteroidEntries {
		asteroid := entry.view
		at := entry.screenPosition
		size := entry.size
		shakeX, shakeY := float32(0), float32(0)
		if !visibleInViewport(at, size, g.width, g.height) {
			continue
		}
		// Mined rocks vibrate; harder as they come apart. Visual only.
		if key, mined := g.miningByAsteroid[asteroid.state.AsteroidId]; mined && !g.settings.ReducedEffects {
			if fx := g.miningFXs[key]; fx != nil {
				shakeX, shakeY = fx.shakeOffset(g.effectTime, g.miningStages[asteroid.state.AsteroidId])
			}
		}
		pose := asteroidPose(at, 0, 0, shakeX, shakeY)
		at, studAnchor := pose.Core, pose.Cluster
		if worldPresentationForAsteroid(asteroid.state) == asteroidWorldDepletedCore {
			if !g.drawAsteroidSprite(
				screen, at, size, g.content.asteroidVisuals[asteroid.state.FamilyId],
				asteroid.state.FamilyId, asteroid.state.BiomeId, asteroid.state.AsteroidId, 2,
			) {
				drawMissingEntity(screen, at, size, depletedAsteroidPlaceholderLabel, palette.muted, palette.panel, palette.text)
			}
			fragments, count := depletedAsteroidStuds(asteroid.state)
			for i := 0; i < count; i++ {
				fragment := fragments[i]
				freeX, freeY := asteroidStudFreeOffset(fragment, g.effectTime, g.settings.ReducedEffects)
				fragmentAt := presentation.Point{
					X: studAnchor.X + fragment.offsetX + freeX,
					Y: studAnchor.Y + fragment.offsetY + freeY,
				}
				g.drawAsteroidStudSpriteHashed(
					screen, fragmentAt, fragment.size,
					asteroid.state.FamilyId, asteroid.state.BiomeId, fragment.visualHash, 1,
				)
			}
			g.render.DrawnObjects++
			continue
		}
		label := g.content.asteroidFamilies[asteroid.state.FamilyId]
		if label == "" {
			label = "ASTEROID"
		}
		if g.mining != nil && g.mining.TargetAsteroidId == asteroid.state.AsteroidId {
			lockColor := palette.cyan
			if g.miningFeedback {
				lockColor = targetLockColor(asteroid.state, palette)
			}
			drawTargetIndicator(screen, at, size, g.effectTime, g.settings.ReducedEffects, lockColor)
			if g.miningFeedback && asteroid.state.RemainingHp > 0 && asteroid.state.MaxHp > 0 {
				// The HP readout sits below the rock so the loot popups that
				// arc up and right from the lock never cover it.
				hpLabel := fmt.Sprintf("%d / %d", asteroid.state.RemainingHp, asteroid.state.MaxHp)
				hpScale := fitUITextScale(hpLabel, .78*float64(camera.Scale), float64(size)*2.2)
				drawTextCentered(screen, hpLabel, float64(at.X), float64(at.Y+size/2+24*float32(camera.Scale)), hpScale, lockColor)
			}
		}
		if !g.drawAsteroidSprite(
			screen, at, size, g.content.asteroidVisuals[asteroid.state.FamilyId],
			asteroid.state.FamilyId, asteroid.state.BiomeId, asteroid.state.AsteroidId, 0,
		) {
			drawMissingEntity(screen, at, size, label, palette.amber, palette.panel, palette.text)
		}
		chips, chipCount := asteroidDamageChips(asteroid.state)
		for i := 0; i < chipCount; i++ {
			chip := chips[i]
			freeX, freeY := asteroidStudFreeOffset(chip, g.effectTime, g.settings.ReducedEffects)
			chipAt := presentation.Point{X: studAnchor.X + chip.offsetX + freeX, Y: studAnchor.Y + chip.offsetY + freeY}
			g.drawAsteroidStudSpriteHashed(
				screen, chipAt, chip.size,
				asteroid.state.FamilyId, asteroid.state.BiomeId, chip.visualHash, 1,
			)
		}
		g.render.DrawnObjects++
	}
	// Real mineable nodes are deliberately below all ships. A minority of
	// decorative rocks then crosses the foreground to sell belt depth.
	visitShipsBackToFront(g.flights, g.session.Initial.World.PlayerShipID, drawShip)
	drawBeltStones(true)
	effectsStarted := time.Now()
	for _, fx := range g.miningFXs {
		shipCenter := camera.WorldToScreen(movement.Point{X: float64(fx.shipX), Y: float64(fx.shipY)})
		shipDefinitionID := g.shipDefinitions[fx.shipID]
		if fx.shipID == g.session.Initial.World.PlayerShipID && g.currentShipID != "" {
			shipDefinitionID = g.currentShipID
		}
		shipSize := shipWorldSize(shipDefinitionID)
		if shipFX := g.shipFXs[fx.shipID]; shipFX != nil {
			shipCenter.Y += shipFX.bobOffset(shipSize)
		}
		frame := g.shipFrame(fx.shipID, g.shipAngles[fx.shipID])
		hardpoints, hardpointCount := miningLaserHardpoints(shipDefinitionID, frame, shipSize, fx.beamCount)
		to := camera.WorldToScreen(movement.Point{X: float64(fx.astX), Y: float64(fx.astY)})
		if asteroid, ok := g.asteroids[fx.asteroidID]; ok {
			ox, oy := asteroidFloatOffset(asteroid.state, g.effectTime, g.settings.ReducedEffects)
			to.X += ox
			to.Y += oy
		}
		if !g.settings.ReducedEffects && fx.mining {
			sx, sy := fx.shakeOffset(g.effectTime, fx.stage)
			to.X += sx
			to.Y += sy
		}
		fxTime := g.effectTime
		if g.settings.ReducedEffects {
			fxTime = 0
		}
		if !g.settings.ReducedEffects {
			fx.drawSurfaceHeat(screen, to.X, to.Y, fx.radius, fx.stage, fxTime)
		}
		if fx.beamAlpha > 0.02 {
			for head := 0; head < hardpointCount; head++ {
				ix, iy := fx.impactAtHead(fxTime, fx.radius, head)
				from := presentation.Point{
					X: shipCenter.X + hardpoints[head][0],
					Y: shipCenter.Y + hardpoints[head][1],
				}
				fx.drawBeam(screen, from.X, from.Y, to.X+ix, to.Y+iy, fx.radius, fxTime+float64(head)*.17, float32(fx.beamAlpha))
			}
		}
		fx.drawDebris(screen, func(x, y float32) (float32, float32) {
			p := camera.WorldToScreen(movement.Point{X: float64(x), Y: float64(y)})
			return p.X, p.Y
		}, shipCenter.X, shipCenter.Y)
		g.render.ActiveEffects++
	}
	g.render.Effects = time.Since(effectsStarted)
	g.drawWorldPopups(screen, camera, now)
	g.drawForegroundSpaceVeil(screen, position, transition)
	for id, saved := range g.personalMap.SavedCoordinates() {
		selected := g.travel.SelectedSaved != nil && g.travel.SelectedSaved.ID == id
		accent := palette.muted
		if selected {
			accent = palette.amber
		}
		at := camera.WorldToScreen(saved.Point)
		if !visibleInViewport(at, 30, g.width, g.height) {
			continue
		}
		// Keep the world view visually consistent with the navigation scope:
		// destinations use the diamond waypoint and personal markers use the
		// saved-location pin. Names remain available in the map archive rather
		// than competing with nearby asteroid and ship labels in flight.
		if _, isDestination := g.personalMap.Destinations[id]; isDestination {
			drawWaypointIcon(screen, at, 10, accent, selected)
		} else {
			drawSavedLocationIcon(screen, at.X, at.Y, 7, accent, selected)
		}
	}

	g.drawWorldVignette(screen)
	g.render.World = time.Since(worldStarted)
	uiStarted := time.Now()
	g.drawInterface(screen, palette, now, position, biome)
	g.drawBiomeIntro(screen, palette, now)
	g.drawHullCrisis(screen, palette)
	if g.settings.Diagnostics {
		g.debugUI.Draw(screen)
	}
	g.render.UI = time.Since(uiStarted)
	g.frame.Draw = time.Since(drawStarted)
	g.frame.finish(now)
}

// visitShipsBackToFront keeps the controlled ship in the foreground without
// relying on Go's deliberately unstable map iteration order.
func visitShipsBackToFront(flights map[string]*gameclient.Flight, playerShipID string, visit func(string, *gameclient.Flight)) {
	for id, flight := range flights {
		if id != playerShipID {
			visit(id, flight)
		}
	}
	if flight := flights[playerShipID]; flight != nil {
		visit(playerShipID, flight)
	}
}

func shipWorldLabel(shipID, playerShipID, localDisplayName string) string {
	if shipID == playerShipID {
		if name := strings.TrimSpace(localDisplayName); name != "" {
			return name
		}
		return "PILOT"
	}
	identifier := strings.TrimSpace(shipID)
	if separator := strings.LastIndexByte(identifier, ':'); separator >= 0 && separator+1 < len(identifier) {
		identifier = identifier[separator+1:]
	}
	if identifier == "" {
		return "PILOT"
	}
	return elide(identifier, 24)
}

func (g *game) shipTitleForWorldLabel(shipID string) string {
	if g.session != nil && shipID == g.session.Initial.World.PlayerShipID && g.station != nil {
		return strings.TrimSpace(g.station.SelectedTitle)
	}
	return strings.TrimSpace(g.shipTitles[shipID])
}

func (g *game) achievementLabel(id string) string {
	id = strings.TrimSpace(id)
	if id == "" {
		return ""
	}
	if definition, ok := g.achievement(id); ok && strings.TrimSpace(definition.Name) != "" {
		return definition.Name
	}
	return id
}

func shipVisualForDefinition(shipDefinitionID string, ships []session.ShipDefinition) string {
	if shipDefinitionID == "" {
		return ""
	}
	for _, ship := range ships {
		if ship.ID == shipDefinitionID {
			return ship.Visual
		}
	}
	return ""
}

func biomeAt(position movement.Point, world session.WorldDefinition, biomes []session.BiomeDefinition) session.BiomeDefinition {
	dx, dy := position.X-world.StationX, position.Y-world.StationY
	distance := math.Hypot(dx, dy)
	direction := math.Mod(math.Atan2(dy, dx)*180/math.Pi+360, 360)
	for _, biome := range biomes {
		if distance < biome.MinDistance || distance >= biome.MaxDistance {
			continue
		}
		delta := math.Abs(math.Mod(direction-biome.DirectionDegrees+540, 360) - 180)
		if biome.ArcDegrees == 360 || delta < biome.ArcDegrees/2 || (delta == biome.ArcDegrees/2 && direction <= biome.DirectionDegrees) {
			return biome
		}
	}
	return session.BiomeDefinition{Name: "UNCHARTED"}
}

func (g *game) drawShowcaseHUD(screen *ebiten.Image, palette uiPalette) {
	fillPanel(screen, identityPanel, palette.panel, palette.cyanSoft)
	drawText(screen, "SPACEMINER", 110, 98, 3.2, palette.text)
	drawText(screen, g.scene.Mode, 112, 168, 2.0, palette.cyan)
	vector.FillRect(screen, 1885, 64, 603, 142, palette.panel, false)
	vector.StrokeRect(screen, 1885, 64, 603, 142, 3, palette.cyanSoft, true)
	drawText(screen, "PLACEHOLDER ASSETS ACTIVE", 1925, 100, 1.8, palette.amber)
	drawText(screen, "DETERMINISTIC PRESENTATION FIXTURE", 1925, 154, 1.4, palette.muted)
}

func drawMissingEntity(screen *ebiten.Image, at presentation.Point, size float32, label string, accent, panel, textColor color.RGBA) {
	drawPlaceholder(screen, presentation.PlaceholderObject{Label: label, At: at, Size: size}, accent, panel, textColor)
}

func drawDepletedAsteroidPlaceholder(screen *ebiten.Image, at presentation.Point, size float32, palette uiPalette) {
	drawPlaceholder(screen, presentation.PlaceholderObject{Label: depletedAsteroidPlaceholderLabel, At: at, Size: size}, palette.muted, palette.panel, palette.muted)
}

func destinationWorldLabel(label string, selected bool) string {
	prefix := "SAVED LOCATION"
	if selected {
		prefix = "SELECTED LOCATION"
	}
	if label == "" {
		return prefix
	}
	return prefix + " · " + label
}

func drawWorldAnnotation(screen *ebiten.Image, at presentation.Point, label string, clr color.RGBA) {
	drawText(screen, label, float64(at.X)-float64(len([]rune(label)))*3.5, float64(at.Y)-7, .85, clr)
}

func drawWaypointIcon(screen *ebiten.Image, at presentation.Point, radius float32, clr color.RGBA, autopilot bool) {
	drawDiamond := func(r float32, alpha uint8) {
		t := [4]presentation.Point{
			{X: at.X, Y: at.Y - r}, {X: at.X + r, Y: at.Y},
			{X: at.X, Y: at.Y + r}, {X: at.X - r, Y: at.Y},
		}
		lineColor := clr
		lineColor.A = alpha
		for i := range t {
			a, b := t[i], t[(i+1)%len(t)]
			start := presentation.Point{X: a.X + (b.X-a.X)*0.18, Y: a.Y + (b.Y-a.Y)*0.18}
			end := presentation.Point{X: a.X + (b.X-a.X)*0.82, Y: a.Y + (b.Y-a.Y)*0.82}
			vector.StrokeLine(screen, start.X, start.Y, end.X, end.Y, 1.6, lineColor, true)
		}
	}
	if autopilot {
		drawDiamond(radius+4, 74)
	}
	drawDiamond(radius, 178)
	center := clr
	center.A = 190
	vector.FillCircle(screen, at.X, at.Y, 2, center, true)
}

func drawPlaceholder(screen *ebiten.Image, object presentation.PlaceholderObject, accent, panel, textColor color.RGBA) {
	half := object.Size / 2
	x := object.At.X - half
	y := object.At.Y - half
	vector.FillRect(screen, x, y, object.Size, object.Size, panel, false)
	vector.StrokeRect(screen, x, y, object.Size, object.Size, 5, accent, true)
	vector.StrokeLine(screen, x+16, y+16, x+object.Size-16, y+object.Size-16, 4, accent, true)
	vector.StrokeLine(screen, x+object.Size-16, y+16, x+16, y+object.Size-16, 4, accent, true)
	drawText(screen, object.Label, float64(x), float64(y+object.Size+22), 1.5, textColor)
}

func drawBar(screen *ebiten.Image, x, y, width, height float32, value float32, fill, track color.RGBA) {
	vector.FillRect(screen, x, y, width, height, track, false)
	vector.FillRect(screen, x, y, width*value, height, fill, false)
}

func drawText(screen *ebiten.Image, value string, x, y, scale float64, clr color.RGBA) {
	if value == "" || clr.A == 0 {
		return
	}
	drawTextSprite(screen, activeTextSprites.get(value, activeFontRuntime, scale), x, y, clr)
}

// drawTextCentered draws a label horizontally centered on centerX; used for
// entity labels so they sit under the middle of their sprite.
func drawTextCentered(screen *ebiten.Image, value string, centerX, y, scale float64, clr color.RGBA) {
	if value == "" || clr.A == 0 {
		return
	}
	sprite := activeTextSprites.get(value, activeFontRuntime, scale)
	width := float64(sprite.Bounds().Dx()) / textSupersample
	drawTextSprite(screen, sprite, centerX-width/2, y, clr)
}

func MissingAssetMessage(path string) string {
	if path == UIFontAssetPath {
		return fmt.Sprintf("missing asset %q; using built-in Go Regular recovery face", path)
	}
	return fmt.Sprintf("missing asset %q; using explicit placeholder", path)
}
