package timestep_test

import (
	"math"
	"math/rand/v2"
	"reflect"
	"testing"
	"time"

	"github.com/mokiat/lacking/game/timestep"
)

func TestSegmenterSplitsLowFrameIntoFixedStepsAndRetainsRemainder(t *testing.T) {
	const step = 16 * time.Millisecond

	segmenter := timestep.NewSegmenter(step)

	var fixedDurations []time.Duration
	var stepCounts []float64
	var fractions []float64
	segmenter.SetStepCallback(func(steps float64) {
		stepCounts = append(stepCounts, steps)
	})
	segmenter.SetFixedCallback(func(duration time.Duration) {
		fixedDurations = append(fixedDurations, duration)
	})
	segmenter.SetInterpCallback(func(fraction float64) {
		fractions = append(fractions, fraction)
	})

	segmenter.Update(100 * time.Millisecond)

	if want := make([]time.Duration, 6); len(fixedDurations) != len(want) {
		t.Fatalf("fixed callback count = %d, want %d", len(fixedDurations), len(want))
	} else {
		for i, duration := range fixedDurations {
			if duration != step {
				t.Fatalf("fixed step %d = %v, want %v", i, duration, step)
			}
		}
	}
	if !reflect.DeepEqual(stepCounts, []float64{6}) {
		t.Fatalf("step callback counts = %v, want [6]", stepCounts)
	}
	if len(fractions) != 1 || math.Abs(fractions[0]-0.25) > 1e-12 {
		t.Fatalf("interpolation fractions = %v, want [0.25]", fractions)
	}
	if remainder := segmenter.Remainder(); remainder != 4*time.Millisecond {
		t.Fatalf("remainder = %v, want 4ms", remainder)
	}

	// The 4ms phase must join the next frame's delta instead of being lost.
	segmenter.Update(16 * time.Millisecond)

	if len(fixedDurations) != 7 {
		t.Fatalf("total fixed callback count = %d, want 7", len(fixedDurations))
	}
	if remainder := segmenter.Remainder(); remainder != 4*time.Millisecond {
		t.Fatalf("post-frame remainder = %v, want 4ms", remainder)
	}
	if len(fractions) != 2 || math.Abs(fractions[1]-0.25) > 1e-12 {
		t.Fatalf("second interpolation fraction = %v, want 0.25", fractions[1:])
	}
}

func TestSegmenterNormalFrameBehavior(t *testing.T) {
	const step = 16 * time.Millisecond

	t.Run("exact fixed interval", func(t *testing.T) {
		segmenter := timestep.NewSegmenter(step)
		fixedCount := 0
		fraction := -1.0
		segmenter.SetFixedCallback(func(time.Duration) { fixedCount++ })
		segmenter.SetInterpCallback(func(value float64) { fraction = value })

		segmenter.Update(step)

		if fixedCount != 1 {
			t.Fatalf("fixed count = %d, want 1", fixedCount)
		}
		if fraction != 0 {
			t.Fatalf("fraction = %v, want 0", fraction)
		}
		if segmenter.Remainder() != 0 {
			t.Fatalf("remainder = %v, want zero", segmenter.Remainder())
		}
	})

	t.Run("sub-step frame", func(t *testing.T) {
		segmenter := timestep.NewSegmenter(step)
		fixedCount := 0
		fraction := 0.0
		segmenter.SetFixedCallback(func(time.Duration) { fixedCount++ })
		segmenter.SetInterpCallback(func(value float64) { fraction = value })

		segmenter.Update(8 * time.Millisecond)

		if fixedCount != 0 {
			t.Fatalf("fixed count = %d, want 0", fixedCount)
		}
		if math.Abs(fraction-0.5) > 1e-12 {
			t.Fatalf("fraction = %v, want 0.5", fraction)
		}
		if segmenter.Remainder() != 8*time.Millisecond {
			t.Fatalf("remainder = %v, want 8ms", segmenter.Remainder())
		}
	})
}

func TestSegmenterMaxCatchUpStepsPreservesPhaseRemainder(t *testing.T) {
	const step = 16 * time.Millisecond

	segmenter := timestep.NewSegmenter(step)
	segmenter.SetMaxSteps(3)

	var fixedCount int
	var fraction float64
	segmenter.SetFixedCallback(func(time.Duration) { fixedCount++ })
	segmenter.SetInterpCallback(func(value float64) { fraction = value })

	segmenter.Update(100 * time.Millisecond)

	if fixedCount != 3 {
		t.Fatalf("fixed count = %d, want 3", fixedCount)
	}
	if math.Abs(fraction-0.25) > 1e-12 {
		t.Fatalf("fraction = %v, want 0.25", fraction)
	}
	if remainder := segmenter.Remainder(); remainder != 4*time.Millisecond {
		t.Fatalf("remainder = %v, want 4ms phase", remainder)
	}

	// The discarded whole-step debt must not create an immediate burst on
	// the following normal frame.
	segmenter.Update(step)
	if fixedCount != 4 {
		t.Fatalf("total fixed count = %d, want 4", fixedCount)
	}
	if remainder := segmenter.Remainder(); remainder != 4*time.Millisecond {
		t.Fatalf("next remainder = %v, want 4ms", remainder)
	}
}

func TestSegmenterAccumulationLimitRemainsCompatible(t *testing.T) {
	const step = 16 * time.Millisecond

	segmenter := timestep.NewSegmenter(step)
	if got := segmenter.AccumulationLimit(); got != time.Second {
		t.Fatalf("default accumulation limit = %v, want 1s", got)
	}
	if got := segmenter.MaxCatchUpSteps(); got != 0 {
		t.Fatalf("default max catch-up steps = %d, want 0", got)
	}

	segmenter.SetAccumulationLimit(50 * time.Millisecond)

	var fixedCount int
	var fraction float64
	segmenter.SetFixedCallback(func(time.Duration) { fixedCount++ })
	segmenter.SetInterpCallback(func(value float64) { fraction = value })

	segmenter.Update(100 * time.Millisecond)

	if fixedCount != 3 { // 50ms contains three 16ms steps and 2ms remainder.
		t.Fatalf("fixed count = %d, want 3", fixedCount)
	}
	if math.Abs(fraction-0.125) > 1e-12 {
		t.Fatalf("fraction = %v, want 0.125", fraction)
	}
	if remainder := segmenter.Remainder(); remainder != 2*time.Millisecond {
		t.Fatalf("remainder = %v, want 2ms", remainder)
	}
}

func TestSegmenterCatchUpBoundaryInvariants(t *testing.T) {
	const step = 16 * time.Millisecond

	segmenter := timestep.NewSegmenter(step)
	segmenter.SetMaxCatchUpSteps(timestep.DefaultMaxCatchUpSteps)

	maxStepsPerFrame := 0
	maxFraction := 0.0
	segmenter.SetStepCallback(func(steps float64) {
		maxStepsPerFrame = max(maxStepsPerFrame, int(steps))
	})
	segmenter.SetInterpCallback(func(fraction float64) {
		maxFraction = max(maxFraction, fraction)
		if fraction < 0.0 || fraction > 1.0 {
			t.Fatalf("interpolation fraction %v outside [0,1]", fraction)
		}
	})

	rng := rand.New(rand.NewPCG(68965, 0))
	for range 10000 {
		delta := time.Duration(rng.Int64N(300_000_000)) // 0..300ms
		segmenter.Update(delta)

		remainder := segmenter.Remainder()
		if remainder < 0 || remainder >= step {
			t.Fatalf("remainder %v outside [0,%v)", remainder, step)
		}
	}

	if maxStepsPerFrame > timestep.DefaultMaxCatchUpSteps {
		t.Fatalf("max steps per frame = %d, budget %d", maxStepsPerFrame, timestep.DefaultMaxCatchUpSteps)
	}
	if maxFraction > 1.0 {
		t.Fatalf("maximum interpolation fraction = %v, want <= 1", maxFraction)
	}
}
