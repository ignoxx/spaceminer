package ebitenapp

import (
	"fmt"
	"image"

	"github.com/ebitengine/debugui"
)

// updateDebugUI deliberately keeps the third-party toolkit behind the F3
// development surface. Player-facing UI remains the authored custom
// immediate-mode layer.
func (g *game) updateDebugUI() (debugui.InputCapturingState, error) {
	return g.debugUI.Update(func(ctx *debugui.Context) error {
		right := max(460, g.width-28)
		left := max(16, right-430)
		ctx.Window("SPACEMINER / LIVE TELEMETRY", image.Rect(left, 54, right, min(g.height-28, 520)), func(_ debugui.ContainerLayout) {
			messages, bytes := uint64(0), uint64(0)
			rtt := "offline"
			if g.session != nil {
				messages, bytes = g.session.InboundTraffic()
				rtt = g.session.RTT().String()
			}
			ctx.Text(fmt.Sprintf("FPS %.1f  |  update %s  |  draw %s", g.frame.FPS, g.frame.Update, g.frame.Draw))
			ctx.Text(fmt.Sprintf("world %s  |  effects %s  |  UI %s", g.render.World, g.render.Effects, g.render.UI))
			ctx.Text(fmt.Sprintf("objects %d/%d  |  effects %d", g.render.DrawnObjects, g.render.TotalObjects, g.render.ActiveEffects))
			ctx.Text(fmt.Sprintf("RTT %s  |  inbound %d msgs / %d bytes", rtt, messages, bytes))
			ctx.Text(fmt.Sprintf("biome %s  |  FTL %.2f  flow %.2f", g.currentBiomeID, g.worldTransition.ftlIntensity, g.worldTransition.flow))
			if g.mining != nil {
				ctx.Text(fmt.Sprintf("mining intent=%t active=%t energy %.1f/%.1f", g.mining.MiningIntent, g.mining.MiningActive, g.mining.Energy, g.mining.MaxEnergy))
			}
			ctx.Text("LIVE PRESENTATION SWITCHES")
			ctx.Checkbox(&g.settings.ReducedEffects, "Reduced effects")
			ctx.Checkbox(&g.settings.SpaceBackground, "Space background")
			ctx.Checkbox(&g.settings.ColorblindIndicators, "Shape indicators")
		})
		return nil
	})
}
