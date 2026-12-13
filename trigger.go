package main

import "math"

const (
	soundTriggerThresholdDBFS = -45.0
	soundTriggerHoldMS        = 80
	soundPreRollMS            = 500
)

// SoundTrigger starts only after the input RMS stays above the threshold for
// the configured hold interval. A short pre-roll preserves the attack.
type SoundTrigger struct {
	threshold  float64
	holdFrames int
	above      int
	fired      bool
}

func NewSoundTrigger(rate int) *SoundTrigger {
	if rate < 1 {
		rate = 48000
	}
	return &SoundTrigger{
		threshold:  math.Pow(10, soundTriggerThresholdDBFS/20),
		holdFrames: max(1, rate*soundTriggerHoldMS/1000),
	}
}

func (t *SoundTrigger) Update(stereo []float32) bool {
	if t == nil || t.fired || len(stereo) < 2 {
		return false
	}
	var sum float64
	for _, sample := range stereo {
		v := float64(sample)
		if math.IsNaN(v) || math.IsInf(v, 0) {
			continue
		}
		sum += v * v
	}
	rms := math.Sqrt(sum / float64(len(stereo)))
	if rms < t.threshold {
		t.above = 0
		return false
	}
	t.above += len(stereo) / 2
	if t.above >= t.holdFrames {
		t.fired = true
		return true
	}
	return false
}

// PreRollBuffer stores the most recent stereo samples while waiting for sound.
type PreRollBuffer struct {
	maxSamples int
	samples    []float32
}

func NewPreRollBuffer(rate, durationMS int) *PreRollBuffer {
	if rate < 1 {
		rate = 48000
	}
	if durationMS < 1 {
		durationMS = soundPreRollMS
	}
	frames := max(1, rate*durationMS/1000)
	return &PreRollBuffer{maxSamples: frames * 2, samples: make([]float32, 0, frames*2)}
}

func (b *PreRollBuffer) Push(stereo []float32) {
	if b == nil || b.maxSamples == 0 || len(stereo) == 0 {
		return
	}
	if len(stereo) >= b.maxSamples {
		b.samples = append(b.samples[:0], stereo[len(stereo)-b.maxSamples:]...)
		return
	}
	overflow := len(b.samples) + len(stereo) - b.maxSamples
	if overflow > 0 {
		copy(b.samples, b.samples[overflow:])
		b.samples = b.samples[:len(b.samples)-overflow]
	}
	b.samples = append(b.samples, stereo...)
}

func (b *PreRollBuffer) Samples() []float32 {
	if b == nil {
		return nil
	}
	return append([]float32(nil), b.samples...)
}

func (b *PreRollBuffer) Reset() {
	if b != nil {
		b.samples = b.samples[:0]
	}
}
