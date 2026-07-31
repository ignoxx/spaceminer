package ebitenapp

import (
	"testing"

	"github.com/ignoxx/spaceminer/internal/presentation"
)

func TestAsteroidPoseDoesNotApplyMiningShakeToCluster(t *testing.T) {
	pose := asteroidPose(presentation.Point{X: 100, Y: 200}, 7, -4, 3, 5)
	if pose.Cluster != (presentation.Point{X: 107, Y: 196}) {
		t.Fatalf("cluster = %+v", pose.Cluster)
	}
	if pose.Core != (presentation.Point{X: 110, Y: 201}) {
		t.Fatalf("core = %+v", pose.Core)
	}
}
