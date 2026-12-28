// Copyright (C) 2026 SynapSeq Contributors
//
// SPDX-License-Identifier: Apache-2.0

//go:build darwin || windows || linux

package nativespeech

import (
	"context"
	"errors"
	"math"
	"sync"
	"testing"
	"time"
)

// requireEngine skips when no engine is installed (Linux without espeak-ng).
func requireEngine(t *testing.T) {
	t.Helper()
	if !Supported() {
		t.Skip("no speech engine installed")
	}
}

const phrase = "You are entering a deep and calm state of relaxation."

func TestVoices(t *testing.T) {
	requireEngine(t)
	voices, err := Voices()
	if err != nil {
		t.Fatal(err)
	}
	if len(voices) == 0 {
		t.Fatal("no voices installed")
	}
	for _, v := range voices {
		if v.ID == "" || v.Name == "" {
			t.Fatalf("incomplete voice %+v", v)
		}
	}
	known := 0
	for _, v := range voices {
		if v.Gender != GenderUnknown {
			known++
		}
	}
	if known == 0 {
		t.Fatal("no voice reports a gender")
	}
}

func TestSynthesize(t *testing.T) {
	requireEngine(t)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pcm, err := Synthesize(ctx, Request{Text: phrase})
	if err != nil {
		t.Fatal(err)
	}
	seconds := float64(len(pcm.Samples)/pcm.Channels) / float64(pcm.SampleRate)
	if seconds < 1 || seconds > 15 {
		t.Fatalf("unexpected duration %.2fs", seconds)
	}
	if p := peak(pcm.Samples); p < 1000 {
		t.Fatalf("audio is near silent, peak %d", p)
	}
}

func TestSynthesizePostProcessing(t *testing.T) {
	requireEngine(t)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	const leading, trailing = 50 * time.Millisecond, 75 * time.Millisecond
	pcm, err := Synthesize(ctx, Request{
		Text:            phrase,
		LeadingSilence:  leading,
		TrailingSilence: trailing,
		PostProcessing: PostProcessing{
			Warmth:              25,
			Softness:            30,
			DeEsser:             20,
			PitchShiftSemitones: 0.5,
			Compression:         20,
			Fade:                20 * time.Millisecond,
			Normalize:           true,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if pcm.SampleRate <= 0 || pcm.Channels <= 0 || len(pcm.Samples) == 0 {
		t.Fatalf("invalid processed PCM: %+v", pcm)
	}
	wantPeak := int(math.Round(normalizedPeak * 32768))
	if p := int(peak(pcm.Samples)); p < wantPeak-2 || p > wantPeak+2 {
		t.Fatalf("normalized peak = %d, want %d (-1 dBFS)", p, wantPeak)
	}

	leadingSamples := int(leading*time.Duration(pcm.SampleRate)/time.Second) * pcm.Channels
	trailingSamples := int(trailing*time.Duration(pcm.SampleRate)/time.Second) * pcm.Channels
	if peak(pcm.Samples[:leadingSamples]) != 0 || peak(pcm.Samples[len(pcm.Samples)-trailingSamples:]) != 0 {
		t.Fatal("package-added silence was changed by post-processing")
	}
	if peak(pcm.Samples[leadingSamples:leadingSamples+pcm.Channels]) != 0 {
		t.Fatal("fade-in did not reach silence at the start of the speech")
	}
	lastSpeechFrame := len(pcm.Samples) - trailingSamples - pcm.Channels
	if peak(pcm.Samples[lastSpeechFrame:lastSpeechFrame+pcm.Channels]) != 0 {
		t.Fatal("fade-out did not reach silence at the end of the speech")
	}
}

func TestSynthesizeSpeedChangesDuration(t *testing.T) {
	requireEngine(t)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	slow, err := Synthesize(ctx, Request{Text: phrase, Speed: 0.75})
	if err != nil {
		t.Fatal(err)
	}
	fast, err := Synthesize(ctx, Request{Text: phrase, Speed: 1.5})
	if err != nil {
		t.Fatal(err)
	}
	if len(fast.Samples) >= len(slow.Samples) {
		t.Fatalf("speed 1.5 (%d samples) is not shorter than speed 0.75 (%d samples)", len(fast.Samples), len(slow.Samples))
	}
}

func peak(samples []int16) int16 {
	var p int16
	for _, s := range samples {
		p = max(p, s, -s)
	}
	return p
}

func TestSynthesizeVolume(t *testing.T) {
	requireEngine(t)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	full, err := Synthesize(ctx, Request{Text: phrase})
	if err != nil {
		t.Fatal(err)
	}
	quiet, err := Synthesize(ctx, Request{Text: phrase, Volume: 0.25})
	if err != nil {
		t.Fatal(err)
	}
	if float64(peak(quiet.Samples)) > 0.6*float64(peak(full.Samples)) {
		t.Fatalf("volume 0.25 peak %d is not clearly below full peak %d", peak(quiet.Samples), peak(full.Samples))
	}
}

func TestSynthesizePitch(t *testing.T) {
	requireEngine(t)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	for _, pitch := range []float64{MinPitch, MaxPitch} {
		if _, err := Synthesize(ctx, Request{Text: phrase + " <b>&amp;</b>", Pitch: pitch}); err != nil {
			t.Fatalf("pitch %v: %v", pitch, err)
		}
	}
}

func TestSynthesizeSilence(t *testing.T) {
	requireEngine(t)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	plain, err := Synthesize(ctx, Request{Text: phrase})
	if err != nil {
		t.Fatal(err)
	}
	padded, err := Synthesize(ctx, Request{Text: phrase, LeadingSilence: 500 * time.Millisecond, TrailingSilence: 250 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	if diff := padded.Duration() - plain.Duration(); diff < 749*time.Millisecond || diff > 751*time.Millisecond {
		t.Fatalf("silence added %v, want 750ms", diff)
	}
	lead := padded.SampleRate / 2 * padded.Channels
	if peak(padded.Samples[:lead]) != 0 {
		t.Fatal("leading silence is not silent")
	}
}

func TestSynthesizeUnknownVoice(t *testing.T) {
	requireEngine(t)
	_, err := Synthesize(context.Background(), Request{Text: phrase, Voice: "no-such-voice-xyz"})
	if !errors.Is(err, ErrVoiceNotFound) {
		t.Fatalf("want ErrVoiceNotFound, got %v", err)
	}
}

func TestSynthesizeCanceled(t *testing.T) {
	requireEngine(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Synthesize(ctx, Request{Text: phrase}); !errors.Is(err, context.Canceled) {
		t.Fatalf("want context.Canceled, got %v", err)
	}

	ctx, cancel = context.WithTimeout(context.Background(), time.Millisecond)
	defer cancel()
	long := phrase + " " + phrase + " " + phrase + " " + phrase
	if _, err := Synthesize(ctx, Request{Text: long}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("want context.DeadlineExceeded, got %v", err)
	}
}

func TestSynthesizeConcurrent(t *testing.T) {
	requireEngine(t)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	var wg sync.WaitGroup
	errs := make([]error, 4)
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = Synthesize(ctx, Request{Text: phrase})
		}()
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("job %d: %v", i, err)
		}
	}
}
