package sound_test

import (
	"time"

	"github.com/mokiat/gog/opt"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/mokiat/lacking/game/sound"
)

var _ = Describe("Voice budget", func() {
	var (
		api    *fakeAPI
		scene  *sound.Scene
		media  *fakeMedia
		finish []sound.EffectID
	)

	BeforeEach(func() {
		api = newFakeAPI()
		scene = sound.NewScene(api)
		media = newFakeMedia(10.0)

		finish = nil
		scene.Effects().SubscribeFinished(func(id sound.EffectID) {
			finish = append(finish, id)
		})
	})

	It("defaults to unlimited voices", func() {
		Expect(scene.VoiceBudget()).To(BeZero())
		for range 10 {
			Expect(scene.Effects().Play(sound.EffectInfo{Media: media})).
				NotTo(Equal(sound.NilEffectID))
		}
	})

	It("reclaims the oldest expendable effect when full", func() {
		scene.SetVoiceBudget(2)

		first := scene.Effects().Play(sound.EffectInfo{Media: media})
		second := scene.Effects().Play(sound.EffectInfo{Media: media})
		third := scene.Effects().Play(sound.EffectInfo{Media: media})

		Expect(third).NotTo(Equal(sound.NilEffectID))
		Expect(scene.Effects().IsValid(first)).To(BeFalse())
		Expect(scene.Effects().IsValid(second)).To(BeTrue())
		Expect(scene.Effects().IsValid(third)).To(BeTrue())
		Expect(api.playbacks[0].playing).To(BeFalse())
		Expect(api.playbacks[0].released).To(BeTrue())

		// Reclamation is silent, like an explicit Stop.
		Expect(finish).To(BeEmpty())
	})

	It("ignores a late completion of a reclaimed effect", func() {
		scene.SetVoiceBudget(1)

		first := scene.Effects().Play(sound.EffectInfo{Media: media})
		reclaimed := api.lastPlayback()
		second := scene.Effects().Play(sound.EffectInfo{Media: media})
		Expect(scene.Effects().IsValid(first)).To(BeFalse())
		Expect(scene.Effects().IsValid(second)).To(BeTrue())

		// A completion event of the reclaimed effect arriving late must
		// not be reported nor affect the effect that replaced it.
		reclaimed.finish()
		scene.Update(frame)
		Expect(finish).To(BeEmpty())
		Expect(scene.Effects().IsValid(second)).To(BeTrue())
	})

	It("never reclaims an effect that is not expendable", func() {
		scene.SetVoiceBudget(1)

		alert := scene.Effects().Play(sound.EffectInfo{
			Media:      media,
			Expendable: opt.V(false),
		})
		Expect(scene.Effects().Play(sound.EffectInfo{Media: media})).
			To(Equal(sound.NilEffectID))

		Expect(scene.Effects().IsValid(alert)).To(BeTrue())
		Expect(api.playbacks).To(HaveLen(1))
		Expect(api.playbacks[0].playing).To(BeTrue())
	})

	It("reclaims an expendable voice before touching a protected one", func() {
		scene.SetVoiceBudget(2)

		alert := scene.Effects().Play(sound.EffectInfo{
			Media:      media,
			Expendable: opt.V(false),
		})
		click := scene.Effects().Play(sound.EffectInfo{Media: media})

		next := scene.Effects().Play(sound.EffectInfo{Media: media})
		Expect(next).NotTo(Equal(sound.NilEffectID))
		Expect(scene.Effects().IsValid(alert)).To(BeTrue())
		Expect(scene.Effects().IsValid(click)).To(BeFalse())
	})

	It("counts pooled playbacks against the same budget", func() {
		scene.SetVoiceBudget(2)
		pool := scene.EffectPools().CreateHandle(sound.EffectPoolInfo{
			Media:    media,
			Capacity: 3,
			Spatial:  opt.V(false),
		})

		Expect(pool.Play(sound.NilEmitterID)).To(BeTrue())
		Expect(pool.Play(sound.NilEmitterID)).To(BeTrue())

		// The third play reclaims the oldest pooled play rather than
		// exceeding the budget, and never allocates a new playback.
		Expect(pool.Play(sound.NilEmitterID)).To(BeTrue())
		Expect(pool.PlayingCount()).To(Equal(2))
		Expect(api.playbacks).To(HaveLen(3))
		Expect(api.playbacks[0].startCount).To(Equal(2))
	})

	It("reclaims an expendable pooled playback for an individual effect", func() {
		scene.SetVoiceBudget(1)
		pool := scene.EffectPools().CreateHandle(sound.EffectPoolInfo{
			Media:    media,
			Capacity: 2,
			Spatial:  opt.V(false),
		})
		Expect(pool.Play(sound.NilEmitterID)).To(BeTrue())

		id := scene.Effects().Play(sound.EffectInfo{Media: media})
		Expect(id).NotTo(Equal(sound.NilEffectID))
		Expect(pool.PlayingCount()).To(BeZero())
		Expect(scene.Effects().IsValid(id)).To(BeTrue())
	})

	It("does not reclaim a pooled playback that is not expendable", func() {
		scene.SetVoiceBudget(1)
		pool := scene.EffectPools().CreateHandle(sound.EffectPoolInfo{
			Media:      media,
			Capacity:   1,
			Spatial:    opt.V(false),
			Expendable: opt.V(false),
		})
		Expect(pool.Play(sound.NilEmitterID)).To(BeTrue())

		Expect(scene.Effects().Play(sound.EffectInfo{Media: media})).
			To(Equal(sound.NilEffectID))
		Expect(pool.PlayingCount()).To(Equal(1))
	})

	It("does not steal within a pool that skips on overflow", func() {
		scene.SetVoiceBudget(1)
		pool := scene.EffectPools().CreateHandle(sound.EffectPoolInfo{
			Media:    media,
			Capacity: 2,
			Spatial:  opt.V(false),
			Overflow: sound.EffectPoolOverflowSkip,
		})
		Expect(pool.Play(sound.NilEmitterID)).To(BeTrue())

		// The pool has an inactive slot, but the budget is full and no
		// expendable voice exists outside it, so the play must be skipped
		// rather than stealing the playing one.
		Expect(pool.Play(sound.NilEmitterID)).To(BeFalse())
		Expect(pool.PlayingCount()).To(Equal(1))
		Expect(api.playbacks[0].startCount).To(Equal(1))
	})

	It("reclaims across pools in start order", func() {
		scene.SetVoiceBudget(2)
		older := scene.EffectPools().CreateHandle(sound.EffectPoolInfo{
			Media:    media,
			Capacity: 1,
			Spatial:  opt.V(false),
		})
		newer := scene.EffectPools().CreateHandle(sound.EffectPoolInfo{
			Media:    media,
			Capacity: 1,
			Spatial:  opt.V(false),
		})

		Expect(older.Play(sound.NilEmitterID)).To(BeTrue())
		Expect(newer.Play(sound.NilEmitterID)).To(BeTrue())

		id := scene.Effects().Play(sound.EffectInfo{Media: media})
		Expect(id).NotTo(Equal(sound.NilEffectID))
		Expect(older.PlayingCount()).To(BeZero())
		Expect(newer.PlayingCount()).To(Equal(1))
	})

	It("frees budget when a lifetime expires", func() {
		scene.SetVoiceBudget(1)
		first := scene.Effects().Play(sound.EffectInfo{
			Media:    media,
			Lifetime: 50 * time.Millisecond,
		})
		Expect(first).NotTo(Equal(sound.NilEffectID))

		scene.Update(60 * time.Millisecond)
		Expect(scene.Effects().IsValid(first)).To(BeFalse())

		second := scene.Effects().Play(sound.EffectInfo{Media: media})
		Expect(second).NotTo(Equal(sound.NilEffectID))
	})

	It("reclaims the oldest voice across pools and effects", func() {
		scene.SetVoiceBudget(2)
		pool := scene.EffectPools().CreateHandle(sound.EffectPoolInfo{
			Media:    media,
			Capacity: 2,
			Spatial:  opt.V(false),
		})

		pool.Play(sound.NilEmitterID)
		effect := scene.Effects().Play(sound.EffectInfo{Media: media})

		next := scene.Effects().Play(sound.EffectInfo{Media: media})
		Expect(next).NotTo(Equal(sound.NilEffectID))
		Expect(pool.PlayingCount()).To(BeZero())
		Expect(scene.Effects().IsValid(effect)).To(BeTrue())
	})

	It("frees budget again when voices finish", func() {
		scene.SetVoiceBudget(1)
		first := scene.Effects().Play(sound.EffectInfo{Media: media})
		Expect(first).NotTo(Equal(sound.NilEffectID))
		second := scene.Effects().Play(sound.EffectInfo{Media: media})
		Expect(second).NotTo(Equal(sound.NilEffectID))
		Expect(scene.Effects().IsValid(first)).To(BeFalse())

		api.playbacks[1].finish()
		scene.Update(frame)

		third := scene.Effects().Play(sound.EffectInfo{Media: media})
		Expect(third).NotTo(Equal(sound.NilEffectID))
	})
})
