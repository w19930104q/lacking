package timestep

import "time"

// DefaultMaxCatchUpSteps is the default number of fixed steps that a game
// scene allows one stalled frame to consume. At the default 16ms interval,
// ten steps cover a 160ms frame (about 6fps), which gives enough headroom for
// stalls in the low-teens FPS range while bounding a long loading hitch.
const DefaultMaxCatchUpSteps = 10

// NewSegmenter creates a new Segmenter that produces the specified
// fixed-interval updates.
func NewSegmenter(interval time.Duration) *Segmenter {
	return &Segmenter{
		interval:          interval,
		accumulationLimit: time.Second,
		accumulatedDelta:  0,
	}
}

// Segmenter is a mechanism to get reliable fixed-interval ticks, since for some
// algorithms (like physics) having consistent intervals is a necessity.
type Segmenter struct {
	interval          time.Duration
	accumulationLimit time.Duration
	maxCatchUpSteps   int
	accumulatedDelta  time.Duration

	stepCallback   StepCallback
	fixedCallback  UpdateCallback
	interpCallback InterpolationCallback
}

// Reset clears any accumulated time.
func (t *Segmenter) Reset() {
	t.accumulatedDelta = 0
}

// AccumulationLimit returns the limit on how much time can be accumulated.
func (t *Segmenter) AccumulationLimit() time.Duration {
	return t.accumulationLimit
}

// SetAccumulationLimit sets a limit on how much time can be accumulated.
// This is useful to avoid spiral of death scenarios when the application is
// running too slow.
func (t *Segmenter) SetAccumulationLimit(limit time.Duration) {
	t.accumulationLimit = max(0, limit)
}

// MaxCatchUpSteps returns the maximum number of fixed updates that one call
// to Update may perform. A zero value disables the step-count budget; the
// accumulation time limit still applies.
func (t *Segmenter) MaxCatchUpSteps() int {
	return t.maxCatchUpSteps
}

// SetMaxCatchUpSteps limits the number of fixed updates performed by a single
// Update call. Negative values are treated as zero, which disables the
// step-count budget.
//
// When the budget is reached, the sub-step phase (the remainder modulo the
// fixed interval) is retained for interpolation. Whole steps beyond the
// budget are discarded so that a sustained stall cannot create a catch-up
// spiral.
func (t *Segmenter) SetMaxCatchUpSteps(maxSteps int) {
	t.maxCatchUpSteps = max(0, maxSteps)
}

// MaxSteps is an alias for [Segmenter.MaxCatchUpSteps].
func (t *Segmenter) MaxSteps() int {
	return t.MaxCatchUpSteps()
}

// SetMaxSteps is an alias for [Segmenter.SetMaxCatchUpSteps].
func (t *Segmenter) SetMaxSteps(maxSteps int) {
	t.SetMaxCatchUpSteps(maxSteps)
}

// Remainder returns the duration left after the whole fixed steps from the
// most recent Update have been consumed. It is the sub-step phase used for
// interpolation and is always shorter than the configured interval for a
// valid positive interval.
func (t *Segmenter) Remainder() time.Duration {
	return t.accumulatedDelta
}

// StepCallback returns the callback that is called before fixed time steps are
// made to inform of the number of steps pending.
func (t *Segmenter) StepCallback() StepCallback {
	return t.stepCallback
}

// SetStepCallback sets the callback that is called before fixed time steps are
// made to inform of the number of steps pending.
func (t *Segmenter) SetStepCallback(callback StepCallback) {
	t.stepCallback = callback
}

// FixedCallback returns the callback that is called on each fixed time step.
func (t *Segmenter) FixedCallback() UpdateCallback {
	return t.fixedCallback
}

// SetFixedCallback sets the callback that is called on each fixed time step.
func (t *Segmenter) SetFixedCallback(callback UpdateCallback) {
	t.fixedCallback = callback
}

// InterpCallback returns the callback that is called whenever the timestep has
// overstepped the actual time and linear interpolation needs to be performed.
func (t *Segmenter) InterpCallback() InterpolationCallback {
	return t.interpCallback
}

// SetInterpCallback sets the callback that is called whenever the timestep has
// overstepped the actual time and linear interpolation needs to be performed.
func (t *Segmenter) SetInterpCallback(callback InterpolationCallback) {
	t.interpCallback = callback
}

// Update should be called with the actual delta time elapsed. The fixed
// callback is invoked once for every complete fixed interval contained in the
// accumulated time. Any time shorter than one interval remains accumulated as
// the interpolation remainder.
func (t *Segmenter) Update(delta time.Duration) {
	if t.interval <= 0 {
		// A non-positive interval cannot define fixed ticks. Report a neutral
		// interpolation phase instead of dividing by zero or looping forever.
		if t.interpCallback != nil {
			t.interpCallback(0)
		}
		return
	}

	t.accumulatedDelta += delta
	t.accumulatedDelta = min(t.accumulatedDelta, t.accumulationLimit)

	stepCount := int(t.accumulatedDelta / t.interval)
	if t.maxCatchUpSteps > 0 && stepCount > t.maxCatchUpSteps {
		stepCount = t.maxCatchUpSteps
		// Keep the fractional phase of the accumulated boundary. The extra
		// whole ticks are the catch-up debt that exceeds this frame's budget.
		t.accumulatedDelta = time.Duration(stepCount)*t.interval +
			t.accumulatedDelta%t.interval
	}

	steps := float64(stepCount)
	if t.stepCallback != nil {
		t.stepCallback(steps)
	}

	for range stepCount {
		if t.fixedCallback != nil {
			t.fixedCallback(t.interval)
		}
		t.accumulatedDelta -= t.interval
	}

	if t.interpCallback != nil {
		fraction := float64(t.accumulatedDelta) / float64(t.interval)
		t.interpCallback(fraction)
	}
}
