// Copyright (C) 2026 SynapSeq Contributors
//
// SPDX-License-Identifier: Apache-2.0

package nativespeech

import (
	"context"
	"errors"
	"math"
	"reflect"
	"testing"
	"time"
)

func TestPostProcessingValidation(t *testing.T) {
	tests := []struct {
		name     string
		settings PostProcessing
		wantErr  bool
	}{
		{name: "zero value"},
		{name: "maximum values", settings: PostProcessing{
			Warmth: 100, Softness: 100, DeEsser: 100,
			PitchShiftSemitones: 6, Compression: 100, Fade: 5 * time.Second, Normalize: true,
		}},
		{name: "minimum pitch", settings: PostProcessing{PitchShiftSemitones: -6}},
		{name: "negative warmth", settings: PostProcessing{Warmth: -0.1}, wantErr: true},
		{name: "excess warmth", settings: PostProcessing{Warmth: 100.1}, wantErr: true},
		{name: "nan softness", settings: PostProcessing{Softness: math.NaN()}, wantErr: true},
		{name: "infinite de-esser", settings: PostProcessing{DeEsser: math.Inf(1)}, wantErr: true},
		{name: "pitch below range", settings: PostProcessing{PitchShiftSemitones: -6.1}, wantErr: true},
		{name: "pitch above range", settings: PostProcessing{PitchShiftSemitones: 6.1}, wantErr: true},
		{name: "nan pitch", settings: PostProcessing{PitchShiftSemitones: math.NaN()}, wantErr: true},
		{name: "negative compression", settings: PostProcessing{Compression: -1}, wantErr: true},
		{name: "fade below zero", settings: PostProcessing{Fade: -time.Nanosecond}, wantErr: true},
		{name: "fade too long", settings: PostProcessing{Fade: 5*time.Second + time.Nanosecond}, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.settings.validate()
			if (err != nil) != tt.wantErr {
				t.Fatalf("validate() error = %v, wantErr %t", err, tt.wantErr)
			}
			if err != nil && !errors.Is(err, ErrInvalidRequest) {
				t.Fatalf("validate() error = %v, want ErrInvalidRequest", err)
			}
		})
	}
}

func TestNormalizeRequestValidatesPostProcessing(t *testing.T) {
	_, err := normalizeRequest(&Request{Text: "hello", PostProcessing: PostProcessing{Warmth: 101}})
	if !errors.Is(err, ErrInvalidRequest) {
		t.Fatalf("normalizeRequest() error = %v, want ErrInvalidRequest", err)
	}
}

func TestProcessPostProcessingZeroValueIsNoOp(t *testing.T) {
	pcm := &PCM{SampleRate: 22050, Channels: 1, Samples: []int16{0, 100, -200, 300}}
	original := append([]int16(nil), pcm.Samples...)
	first := &pcm.Samples[0]
	if err := processPostProcessing(context.Background(), pcm, PostProcessing{}); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(pcm.Samples, original) {
		t.Fatalf("zero-value processing changed samples: got %v, want %v", pcm.Samples, original)
	}
	if &pcm.Samples[0] != first {
		t.Fatal("zero-value processing unexpectedly allocated a new sample buffer")
	}
}

func TestProcessPostProcessingToneEffectsChangeSamples(t *testing.T) {
	settings := []struct {
		name     string
		settings PostProcessing
	}{
		{name: "warmth", settings: PostProcessing{Warmth: 50}},
		{name: "softness", settings: PostProcessing{Softness: 50}},
		{name: "de-esser", settings: PostProcessing{DeEsser: 50}},
		{name: "compression", settings: PostProcessing{Compression: 50}},
	}

	for _, tt := range settings {
		t.Run(tt.name, func(t *testing.T) {
			pcm := tonePCM(22050, 1, 1)
			original := append([]int16(nil), pcm.Samples...)
			if err := processPostProcessing(context.Background(), pcm, tt.settings); err != nil {
				t.Fatal(err)
			}
			if reflect.DeepEqual(pcm.Samples, original) {
				t.Fatal("effect did not change the test signal")
			}
			if pcm.SampleRate != 22050 || pcm.Channels != 1 || len(pcm.Samples) != len(original) {
				t.Fatalf("PCM format or duration changed: %+v", pcm)
			}
		})
	}
}

func TestPitchShiftPreservesDurationAndRaisesPitch(t *testing.T) {
	const sampleRate = 22050
	pcm := &PCM{SampleRate: sampleRate, Channels: 1, Samples: sinePCM(sampleRate, 440, sampleRate/2)}
	if err := processPostProcessing(context.Background(), pcm, PostProcessing{PitchShiftSemitones: 6}); err != nil {
		t.Fatal(err)
	}
	if len(pcm.Samples) != sampleRate/2 {
		t.Fatalf("pitch shift changed sample count: got %d", len(pcm.Samples))
	}
	frequency := estimateFrequency(pcm.Samples, sampleRate, sampleRate/10, sampleRate*4/10)
	want := 440 * math.Pow(2, 6.0/12)
	if math.Abs(frequency-want)/want > 0.06 {
		t.Fatalf("shifted frequency = %.1f Hz, want about %.1f Hz", frequency, want)
	}
}

func TestFadeAppliesToSpeechAndPreservesChannels(t *testing.T) {
	const sampleRate = 22050
	frames := sampleRate
	samples := make([]int16, frames*2)
	for frame := 0; frame < frames; frame++ {
		samples[frame*2], samples[frame*2+1] = 12000, -12000
	}
	pcm := &PCM{SampleRate: sampleRate, Channels: 2, Samples: samples}
	if err := processPostProcessing(context.Background(), pcm, PostProcessing{Fade: 100 * time.Millisecond}); err != nil {
		t.Fatal(err)
	}
	if pcm.Channels != 2 || len(pcm.Samples) != frames*2 {
		t.Fatalf("fade changed PCM format: %+v", pcm)
	}
	if pcm.Samples[0] != 0 || pcm.Samples[1] != 0 || pcm.Samples[len(pcm.Samples)-2] != 0 || pcm.Samples[len(pcm.Samples)-1] != 0 {
		t.Fatal("fade did not reach silence at both speech edges")
	}
	if pcm.Samples[frames] == 0 || pcm.Samples[frames+1] == 0 {
		t.Fatal("fade unexpectedly silenced the middle of the speech")
	}
}

func TestNormalizeTargetsMinusOneDBFS(t *testing.T) {
	pcm := &PCM{SampleRate: 22050, Channels: 1, Samples: []int16{1000, -5000, 3000}}
	if err := processPostProcessing(context.Background(), pcm, PostProcessing{Normalize: true}); err != nil {
		t.Fatal(err)
	}
	peak := 0
	for _, sample := range pcm.Samples {
		value := int(sample)
		if value < 0 {
			value = -value
		}
		peak = max(peak, value)
	}
	want := int(math.Round(normalizedPeak * 32768))
	if abs(peak-want) > 1 {
		t.Fatalf("normalized peak = %d, want %d", peak, want)
	}
}

func TestPostProcessingHonorsCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	pcm := &PCM{SampleRate: 22050, Channels: 1, Samples: make([]int16, 22050)}
	err := processPostProcessing(ctx, pcm, PostProcessing{PitchShiftSemitones: 1})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("processPostProcessing() error = %v, want context.Canceled", err)
	}
}

func TestFFTForwardInverse(t *testing.T) {
	original := []complex128{1 + 2i, 2 - 1i, -3 + 0.5i, 0, 2 + 3i, -1 - 2i, 0.5 + 1i, -2}
	transformed := append([]complex128(nil), original...)
	fft(transformed, false)
	fft(transformed, true)
	for index, value := range transformed {
		if cmplxDistance(value, original[index]) > 1e-9 {
			t.Fatalf("FFT round trip at %d = %v, want %v", index, value, original[index])
		}
	}
}

func tonePCM(sampleRate, channels, seconds int) *PCM {
	frames := sampleRate * seconds
	samples := make([]int16, frames*channels)
	for frame := 0; frame < frames; frame++ {
		position := float64(frame) / float64(sampleRate)
		value := 0.16*math.Sin(2*math.Pi*180*position) + 0.52*math.Sin(2*math.Pi*6500*position) + 0.08*math.Sin(2*math.Pi*440*position)
		quantized := quantizePCM(value)
		for channel := 0; channel < channels; channel++ {
			samples[frame*channels+channel] = quantized
		}
	}
	return &PCM{SampleRate: sampleRate, Channels: channels, Samples: samples}
}

func sinePCM(sampleRate, frequency, frames int) []int16 {
	samples := make([]int16, frames)
	for frame := range samples {
		value := 0.4 * math.Sin(2*math.Pi*float64(frequency*frame)/float64(sampleRate))
		samples[frame] = quantizePCM(value)
	}
	return samples
}

func estimateFrequency(samples []int16, sampleRate, start, end int) float64 {
	crossings := 0
	for index := start + 1; index < end; index++ {
		if samples[index-1] <= 0 && samples[index] > 0 {
			crossings++
		}
	}
	return float64(crossings) * float64(sampleRate) / float64(end-start)
}

func cmplxDistance(a, b complex128) float64 {
	return math.Hypot(real(a-b), imag(a-b))
}

func abs(value int) int {
	if value < 0 {
		return -value
	}
	return value
}
