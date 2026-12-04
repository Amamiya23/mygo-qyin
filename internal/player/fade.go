package player

import (
	"math"
	"sync"
	"time"

	"github.com/egoist/mygo/audio"
)

// How long pausing and resuming fade the music out and in.
const (
	// FadeOutDuration is shared by pause and application shutdown.
	FadeOutDuration = 750 * time.Millisecond
	fadeIn          = 500 * time.Millisecond
)

// fader sets the volume of the player playing: the listener's volume and
// the track's normalizing gain, times a level that fades as playback
// pauses and resumes. It ramps the level on a goroutine of its own, since
// package audio lets any goroutine change a player, and the main thread
// would redraw the windows with each step.
type fader struct {
	mu    sync.Mutex
	out   *audio.Player
	gain  float64 // the listener's volume and the track's gain, together
	from  float64 // the level faded from at start, to to over dur
	to    float64
	start time.Time
	dur   time.Duration
	gen   int // counts fades, to stop the goroutine of one overtaken

	gainFrom  float64
	gainStart time.Time
	gainDur   time.Duration
	gainGen   int
}

// level returns the level at now, easing in and out.
func (f *fader) level(now time.Time) float64 {
	t := 1.0
	if f.dur > 0 {
		t = min(1, now.Sub(f.start).Seconds()/f.dur.Seconds())
	}
	return f.from + (f.to-f.from)*(0.5-0.5*math.Cos(math.Pi*t))
}

func (f *fader) apply(now time.Time) {
	if f.out != nil {
		f.out.SetVolume(f.currentGain(now) * f.level(now))
	}
}

// attach makes out the player faded, at level.
func (f *fader) attach(out *audio.Player, level float64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.gen++
	f.gainGen++
	f.gainDur = 0
	f.out, f.from, f.to, f.dur = out, level, level, 0
	f.apply(time.Now())
}

// setGain changes the volume and gain, at once.
func (f *fader) setGain(g float64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.gain = g
	f.gainGen++
	f.gainDur = 0
	f.apply(time.Now())
}

func (f *fader) currentGain(now time.Time) float64 {
	if f.gainDur <= 0 {
		return f.gain
	}
	t := min(1, max(0, now.Sub(f.gainStart).Seconds()/f.gainDur.Seconds()))
	return f.gainFrom + (f.gain-f.gainFrom)*(0.5-0.5*math.Cos(math.Pi*t))
}

// Gain ramps are independent of pause fades, including their completion callbacks.
func (f *fader) rampGain(g float64, d time.Duration) {
	f.mu.Lock()
	now := time.Now()
	f.gainFrom = f.currentGain(now)
	f.gain, f.gainStart, f.gainDur = g, now, d
	f.gainGen++
	gen := f.gainGen
	if f.gainFrom == g || d <= 0 {
		f.gainDur = 0
		f.apply(now)
		f.mu.Unlock()
		return
	}
	f.apply(now)
	f.mu.Unlock()
	go func() {
		tick := time.NewTicker(8 * time.Millisecond)
		defer tick.Stop()
		for range tick.C {
			f.mu.Lock()
			if f.gainGen != gen {
				f.mu.Unlock()
				return
			}
			now := time.Now()
			f.apply(now)
			finished := now.Sub(f.gainStart) >= f.gainDur
			if finished {
				f.gainDur = 0
			}
			f.mu.Unlock()
			if finished {
				return
			}
		}
	}()
}

// silent reports whether the level is at nothing, faded out.
func (f *fader) silent() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.level(time.Now()) == 0
}

// fadingOut reports whether a pause fade is still ramping down toward silence.
func (f *fader) fadingOut() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.to == 0 && f.level(time.Now()) > 0
}

// fade ramps the level from where it is to to, over d at most, then calls
// done on its goroutine, unless another fade overtook it.
func (f *fader) fade(to float64, d time.Duration, done func()) {
	f.mu.Lock()
	now := time.Now()
	from := f.level(now)
	f.gen++
	gen := f.gen
	// Part of the way already: the rest of the time.
	if span := math.Abs(to - from); span < 1 {
		d = time.Duration(float64(d) * span)
	}
	f.from, f.to, f.start, f.dur = from, to, now, d
	if from == to || d <= 0 {
		f.apply(now)
		f.mu.Unlock()
		if done != nil {
			go done()
		}
		return
	}
	f.mu.Unlock()
	go func() {
		tick := time.NewTicker(8 * time.Millisecond)
		defer tick.Stop()
		for {
			f.mu.Lock()
			if f.gen != gen {
				f.mu.Unlock()
				return
			}
			now := time.Now()
			f.apply(now)
			finished := now.Sub(f.start) >= f.dur
			f.mu.Unlock()
			if finished {
				if done != nil {
					done()
				}
				return
			}
			<-tick.C
		}
	}()
}
