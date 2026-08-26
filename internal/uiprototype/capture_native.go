//go:build !js || !wasm

package uiprototype

import "github.com/hajimehoshi/ebiten/v2"

func captureRenderedFrame(_ *ebiten.Image) {}
