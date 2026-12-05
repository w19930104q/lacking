package game

import (
	"math"
	"testing"
	"time"

	"github.com/mokiat/gog/opt"
	"github.com/mokiat/gomath/dprec"
	"github.com/mokiat/lacking/core/spatial/shape3d"
	"github.com/mokiat/lacking/game/physics"
)

func TestSceneLowFrameCatchUpBoundary(t *testing.T) {
	scene := newScene(&Engine{}, SceneInfo{})

	var fixedDurations []time.Duration
	var fractions []float64
	scene.SubscribeFixedUpdate(func(duration time.Duration) {
		fixedDurations = append(fixedDurations, duration)
	})
	scene.SubscribeInterpolation(func(fraction float64) {
		fractions = append(fractions, fraction)
	})

	scene.Update(100 * time.Millisecond)

	if len(fixedDurations) != 6 {
		t.Fatalf("fixed updates = %d, want 6", len(fixedDurations))
	}
	for i, duration := range fixedDurations {
		if duration != 16*time.Millisecond {
			t.Fatalf("fixed update %d duration = %v, want 16ms", i, duration)
		}
	}
	if len(fractions) != 1 || fractions[0] != 0.25 {
		t.Fatalf("interpolation fractions = %v, want [0.25]", fractions)
	}
	if remainder := scene.TimeSegmenter().Remainder(); remainder != 4*time.Millisecond {
		t.Fatalf("remainder = %v, want 4ms", remainder)
	}
}

func TestSceneConfiguredMaxFixedStepsKeepsPhaseRemainder(t *testing.T) {
	scene := newScene(&Engine{}, SceneInfo{
		MaxFixedSteps: opt.V(2),
	})

	var fixedCount int
	var fraction float64
	scene.SubscribeFixedUpdate(func(time.Duration) { fixedCount++ })
	scene.SubscribeInterpolation(func(value float64) { fraction = value })

	scene.Update(100 * time.Millisecond)

	if fixedCount != 2 {
		t.Fatalf("fixed updates = %d, want 2", fixedCount)
	}
	if fraction != 0.25 {
		t.Fatalf("fraction = %v, want 0.25", fraction)
	}
	if remainder := scene.TimeSegmenter().Remainder(); remainder != 4*time.Millisecond {
		t.Fatalf("remainder = %v, want 4ms", remainder)
	}
}

func TestSceneFreezeDoesNotChangeCatchUpScheduleAfterResume(t *testing.T) {
	scene := newScene(&Engine{}, SceneInfo{})

	fixedCount := 0
	scene.SubscribeFixedUpdate(func(time.Duration) { fixedCount++ })

	scene.Freeze()
	scene.Update(100 * time.Millisecond)
	if fixedCount != 0 {
		t.Fatalf("frozen fixed callbacks = %d, want 0", fixedCount)
	}

	scene.Unfreeze()
	scene.Update(16 * time.Millisecond)
	if fixedCount != 1 {
		t.Fatalf("resumed fixed callbacks = %d, want 1", fixedCount)
	}
}

func TestSceneCatchUpPreventsFastBodyCrossingThinWall(t *testing.T) {
	scene := newScene(&Engine{}, SceneInfo{})
	physicsScene := scene.Physics()

	wall := physicsScene.Bodies().CreateHandle(dprec.NewVec3(0.0, 1.0, 0.0), dprec.IdentityQuat())
	wall.SetMass(math.Inf(1.0))
	wall.AttachCollisionBox(physics.CollisionBox{
		Shape: shape3d.NewBox(
			dprec.ZeroVec3(),
			shape3d.IdentityRotation(),
			dprec.NewVec3(0.05, 1.5, 3.0),
		),
	})

	player := physicsScene.Bodies().CreateHandle(
		dprec.NewVec3(-2.0, 1.0, 0.0),
		dprec.IdentityQuat(),
	)
	player.SetMass(1.0)
	player.SetMomentOfInertia(physics.SolidSphereMomentOfInertia(1.0, 0.5))
	player.AttachCollisionSphere(physics.CollisionSphere{
		Shape: shape3d.NewSphere(dprec.ZeroVec3(), 0.5),
	})
	player.SetVelocity(dprec.NewVec3(20.0, 0.0, 0.0))

	var positions []float64
	scene.SubscribeFixedUpdate(func(time.Duration) {
		positions = append(positions, player.Position().X)
	})

	// One loading-stall frame at roughly ten frames per second. The scene
	// must partition it into the configured 16ms physics steps.
	scene.Update(100 * time.Millisecond)

	for i, x := range positions {
		if x >= 0.0 {
			t.Fatalf("catch-up step %d moved player to x=%v on the far side of the wall", i, x)
		}
	}
	if x := player.Position().X; x >= 0.0 {
		t.Fatalf("player ended hitch at x=%v, want left of wall", x)
	}

	// Return to a normal frame rate and verify that the collision result is
	// stable instead of being followed by a teleport through the wall.
	for range 12 {
		scene.Update(16 * time.Millisecond)
		positions = append(positions, player.Position().X)
	}
	for i, x := range positions {
		if x >= 0.0 {
			t.Fatalf("post-recovery step %d moved player to x=%v on the far side of the wall", i, x)
		}
	}
}
