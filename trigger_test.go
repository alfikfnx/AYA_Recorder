package main

import (
	"testing"
)

func TestSoundTriggerRequiresSustainedSignal(t *testing.T) {
	tr := NewSoundTrigger(48000)
	quiet := make([]float32, 480*2)
	loud := make([]float32, 480*2)
	for i := range loud {
		loud[i] = 0.02
	}
	if tr.Update(quiet) {
		t.Fatal("silence must not trigger recording")
	}
	for i := 0; i < 7; i++ {
		if tr.Update(loud) {
			t.Fatalf("triggered too early at packet %d", i+1)
		}
	}
	if !tr.Update(loud) {
		t.Fatal("sustained signal should trigger after the hold interval")
	}
	if tr.Update(loud) {
		t.Fatal("trigger should fire only once")
	}
}

func TestSoundTriggerResetsAfterQuietPacket(t *testing.T) {
	tr := NewSoundTrigger(48000)
	loud := make([]float32, 480*2)
	quiet := make([]float32, 480*2)
	for i := range loud {
		loud[i] = 0.02
	}
	for i := 0; i < 4; i++ {
		tr.Update(loud)
	}
	tr.Update(quiet)
	for i := 0; i < 7; i++ {
		if tr.Update(loud) {
			t.Fatal("quiet packet should reset the hold counter")
		}
	}
	if !tr.Update(loud) {
		t.Fatal("trigger did not fire after a fresh sustained signal")
	}
}

func TestPreRollBufferKeepsOnlyMostRecentHalfSecond(t *testing.T) {
	b := NewPreRollBuffer(4, 500) // 4 frames/sec for 500 ms = 2 frames
	b.Push([]float32{1, 1, 2, 2, 3, 3})
	b.Push([]float32{4, 4, 5, 5})
	got := b.Samples()
	want := []float32{4, 4, 5, 5}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}
