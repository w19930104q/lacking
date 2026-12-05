package sound_test

import (
	"testing"
	"time"

	"github.com/mokiat/gomath/sprec"
	"github.com/mokiat/lacking/core/audio"
	"github.com/mokiat/lacking/game/sound"
)

func TestMusicPauseKeepsAudiblePosition(t *testing.T) {
	api := newRegressionClockAPI()
	scene := sound.NewScene(api)
	music := scene.Music()
	music.Play(sound.MusicTrackInfo{Media: regressionClockMedia{length: 10}})
	scene.Update(0)

	playback := api.playbacks[0]
	scene.Update(2 * time.Second)
	playback.advance(2 * time.Second)
	if got := playback.position; !near(got, 2.0) {
		t.Fatalf("position before pause = %v, want 2", got)
	}

	music.Bus().Pause()
	if !music.Bus().Paused() {
		t.Fatal("music bus was not paused")
	}

	scene.Update(3 * time.Second)
	playback.advance(3 * time.Second)
	if got := playback.position; !near(got, 2.0) {
		t.Fatalf("position advanced during 3s pause: got %v, want 2", got)
	}

	music.Bus().Resume()
	scene.Update(time.Second)
	playback.advance(time.Second)
	if got := playback.position; !near(got, 3.0) {
		t.Fatalf("position after resume = %v, want 3", got)
	}
}

func TestStaleMusicCompletionDoesNotInterruptNewTrack(t *testing.T) {
	api := newFakeAPI()
	scene := sound.NewScene(api)
	music := scene.Music()

	var finished []sound.MusicTrackID
	music.SubscribeTrackFinished(func(id sound.MusicTrackID) {
		finished = append(finished, id)
	})

	firstMedia := newFakeMedia(10)
	secondMedia := newFakeMedia(10)
	thirdMedia := newFakeMedia(10)

	first := music.Play(sound.MusicTrackInfo{Media: firstMedia})
	scene.Update(frame)
	firstPlayback := api.playbackOf(firstMedia)

	second := music.Play(sound.MusicTrackInfo{Media: secondMedia})
	scene.Update(frame)
	secondPlayback := api.playbackOf(secondMedia)
	if music.Current() != second {
		t.Fatalf("current = %v, want second track", music.Current())
	}
	if firstPlayback.onFinished != nil {
		t.Fatal("released first playback still has a completion callback")
	}

	// The first backend can deliver its completion after the scene has moved
	// on to the second track.
	firstPlayback.finish()
	scene.Update(frame)
	if music.Current() != second {
		t.Fatalf("stale completion changed current to %v", music.Current())
	}

	third := music.Play(sound.MusicTrackInfo{Media: thirdMedia})
	scene.Update(frame)
	thirdPlayback := api.playbackOf(thirdMedia)
	if music.Current() != third {
		t.Fatalf("current = %v, want third track", music.Current())
	}
	if secondPlayback.onFinished != nil {
		t.Fatal("released second playback still has a completion callback")
	}

	// Both previous playback instances can deliver delayed completions after
	// their slots have been released. The first slot is reused by the third
	// track, so identity and callback detachment must protect the new track.
	firstPlayback.finish()
	secondPlayback.finish()
	scene.Update(frame)
	if music.Current() != third {
		t.Fatalf("old callback after slot reuse changed current to %v", music.Current())
	}
	if !thirdPlayback.playing {
		t.Fatal("new track stopped after stale completion callback")
	}

	if len(finished) != 2 || finished[0] != first || finished[1] != second {
		t.Fatalf("finished notifications = %v, want [%v %v]", finished, first, second)
	}
}

type regressionClockAPI struct {
	audio.API
	playbacks []*regressionClockPlayback
}

func newRegressionClockAPI() *regressionClockAPI {
	return &regressionClockAPI{API: audio.NewNopAPI()}
}

func (a *regressionClockAPI) CreateBus(audio.BusSettings) audio.Bus {
	return &regressionClockBus{}
}

func (a *regressionClockAPI) CreatePlayback(bus audio.Bus, media audio.Media, settings audio.PlaybackSettings) audio.Playback {
	playback := &regressionClockPlayback{media: media, bus: bus.(*regressionClockBus)}
	a.playbacks = append(a.playbacks, playback)
	return playback
}

func (a *regressionClockAPI) CreateSpatialPlayback(bus audio.Bus, media audio.Media, settings audio.PlaybackSettings) audio.SpatialPlayback {
	playback := &regressionClockPlayback{media: media, bus: bus.(*regressionClockBus)}
	a.playbacks = append(a.playbacks, playback)
	return playback
}

type regressionClockBus struct {
	paused bool
}

func (b *regressionClockBus) Gain() float32                  { return 1 }
func (b *regressionClockBus) SetGain(float32)                {}
func (b *regressionClockBus) Compression() audio.Compression { return nil }
func (b *regressionClockBus) Reverb() audio.Reverb           { return nil }
func (b *regressionClockBus) Pause()                         { b.paused = true }
func (b *regressionClockBus) Resume()                        { b.paused = false }
func (b *regressionClockBus) Release()                       {}

type regressionClockMedia struct{ length float64 }

func (m regressionClockMedia) Length() float64 { return m.length }
func (m regressionClockMedia) Release()        {}

type regressionClockPlayback struct {
	media    audio.Media
	bus      *regressionClockBus
	position float64
	playing  bool
}

func (p *regressionClockPlayback) Start(at float64) {
	p.position = at
	p.playing = true
}

func (p *regressionClockPlayback) Stop()                                 { p.playing = false }
func (p *regressionClockPlayback) Pause()                                {}
func (p *regressionClockPlayback) Resume()                               {}
func (p *regressionClockPlayback) Looping() bool                         { return false }
func (p *regressionClockPlayback) SetLooping(bool)                       {}
func (p *regressionClockPlayback) LoopStart() float64                    { return 0 }
func (p *regressionClockPlayback) SetLoopStart(float64)                  {}
func (p *regressionClockPlayback) LoopEnd() float64                      { return p.media.Length() }
func (p *regressionClockPlayback) SetLoopEnd(float64)                    {}
func (p *regressionClockPlayback) Playing() bool                         { return p.playing }
func (p *regressionClockPlayback) PlaybackRate() float32                 { return 1 }
func (p *regressionClockPlayback) SetPlaybackRate(float32)               {}
func (p *regressionClockPlayback) Gain() float32                         { return 1 }
func (p *regressionClockPlayback) SetGain(float32)                       {}
func (p *regressionClockPlayback) LowPassFilter() audio.FrequencyFilter  { return nil }
func (p *regressionClockPlayback) HighPassFilter() audio.FrequencyFilter { return nil }
func (p *regressionClockPlayback) SetOnFinished(func())                  {}
func (p *regressionClockPlayback) Release()                              {}
func (p *regressionClockPlayback) Position() sprec.Vec3                  { return sprec.ZeroVec3() }
func (p *regressionClockPlayback) SetPosition(sprec.Vec3)                {}
func (p *regressionClockPlayback) Rotation() sprec.Quat                  { return sprec.IdentityQuat() }
func (p *regressionClockPlayback) SetRotation(sprec.Quat)                {}
func (p *regressionClockPlayback) InnerConeAngle() sprec.Angle           { return 0 }
func (p *regressionClockPlayback) SetInnerConeAngle(sprec.Angle)         {}
func (p *regressionClockPlayback) OuterConeAngle() sprec.Angle           { return 0 }
func (p *regressionClockPlayback) SetOuterConeAngle(sprec.Angle)         {}
func (p *regressionClockPlayback) OuterConeGain() float32                { return 0 }
func (p *regressionClockPlayback) SetOuterConeGain(float32)              {}

func (p *regressionClockPlayback) advance(delta time.Duration) {
	if p.playing && !p.bus.paused {
		p.position += delta.Seconds()
	}
}

func near(actual, expected float64) bool {
	const epsilon = 1e-9
	diff := actual - expected
	if diff < 0 {
		diff = -diff
	}
	return diff <= epsilon
}
