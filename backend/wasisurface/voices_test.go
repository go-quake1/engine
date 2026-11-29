package wasisurface

import (
	"errors"
	"testing"

	"github.com/wasmdesk/wasmbox/audioring"

	"github.com/go-quake1/engine/backend"
)

type fakeVoiceHost struct {
	st     VoiceStats
	statE  error
	closed int
}

func (f *fakeVoiceHost) Load(id, bits, rate, loopStart, frames int, pcm []byte) error { return nil }
func (f *fakeVoiceHost) Commit([]int32, *[2 * audioring.VoiceSlots]uint32) error      { return nil }
func (f *fakeVoiceHost) Stats() (VoiceStats, error)                                   { return f.st, f.statE }
func (f *fakeVoiceHost) Close()                                                       { f.closed++ }

func TestVoicesAreAbsentUntilAHostIsGiven(t *testing.T) {
	b := New(640, 400, nil, nil)
	if b.Voices() != nil {
		t.Fatal("a backend with no voice host offers a mixer (a typed nil in the interface?)")
	}
	if _, ok := b.VoiceStats(); ok {
		t.Fatal("stats without a host")
	}
	b.WithVoices(&fakeVoiceHost{})
	if b.Voices() == nil || b.VoiceMixer() == nil {
		t.Fatal("no mixer after WithVoices")
	}
	b.WithVoices(nil)
	if b.Voices() != nil {
		t.Fatal("WithVoices(nil) left the mixer")
	}
}

func TestAudioStatsAreTheMixersPaintedFrames(t *testing.T) {
	h := &fakeVoiceHost{st: VoiceStats{Painted: 66150, Underruns: 3}}
	b := New(640, 400, nil, nil).WithVoices(h)
	st := b.AudioStats()
	if st.Offered != 66150 || st.Accepted != 66150 || st.Silent {
		t.Fatalf("%+v", st)
	}
	h.statE = errors.New("gone")
	if st := b.AudioStats(); st.Offered != 0 {
		t.Fatalf("a host that cannot say still reports %+v", st)
	}
}

// The worklet paints from the stream's open, before the map loads (playground
// CI run 46251540172: 1.092 of the game's time with nothing dropped). The run's
// stats count from MarkAudioStart.
func TestAudioStatsCountFromTheRunsStart(t *testing.T) {
	h := &fakeVoiceHost{st: VoiceStats{Painted: 15876}} // 1.44 s of map load
	b := New(640, 400, nil, nil).WithVoices(h)
	b.MarkAudioStart()
	h.st.Painted += 11025
	if st := b.AudioStats(); st.Offered != 11025 || st.Accepted != 11025 {
		t.Fatalf("the load time is in the run's frames: %+v", st)
	}
	New(640, 400, nil, nil).MarkAudioStart() // no mixer: a no-op, no panic
}

// Underruns and starved frames count from the mark too, and a counter that went
// below its mark (the worklet restarted) reads 0, not a wrapped uint32.
func TestRunVoiceStatsCountFromTheMarkAndClamp(t *testing.T) {
	h := &fakeVoiceHost{st: VoiceStats{Painted: 100, Underruns: 1, Starved: 10}}
	b := New(640, 400, nil, nil).WithVoices(h)
	b.MarkAudioStart()
	h.st = VoiceStats{Painted: 300, Underruns: 3, Starved: 87}
	if st, _ := b.RunVoiceStats(); st.Painted != 200 || st.Underruns != 2 || st.Starved != 77 {
		t.Fatalf("%+v", st)
	}
	h.st = VoiceStats{Painted: 50} // restarted below the mark
	if st := b.AudioStats(); st.Offered != 0 || st.Accepted != 0 {
		t.Fatalf("a restarted worklet reports %+v, want 0", st)
	}
}

func TestForwardQueueKeepsTheVoices(t *testing.T) {
	inner := New(640, 400, nil, nil).WithVoices(&fakeVoiceHost{})
	outer := backend.ForwardQueue(struct{ backend.Backend }{inner}, inner)
	vb, ok := outer.(backend.VoiceBackend)
	if !ok || vb.Voices() == nil {
		t.Fatal("a wrapper hides the voice mixer from the runloop")
	}
	if _, ok := outer.(backend.QueuedAudio); !ok {
		t.Fatal("the wrapper lost the queue")
	}
}

func TestCloseVoicesClosesTheHost(t *testing.T) {
	h := &fakeVoiceHost{}
	New(640, 400, nil, nil).WithVoices(h).CloseVoices()
	if h.closed != 1 {
		t.Fatalf("closed %d times", h.closed)
	}
}
