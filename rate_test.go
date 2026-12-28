// Copyright (C) 2026 SynapSeq Contributors
//
// SPDX-License-Identifier: Apache-2.0

package nativespeech

import (
	"math"
	"testing"
)

func TestAVRate(t *testing.T) {
	tests := []struct {
		speed float64
		want  float64
	}{
		{0.5, 0.0},
		{1.0, 0.5},
		{1.5, 0.585},
		{2.0, 0.6815},
		{3.0, 0.7},
	}
	for _, tt := range tests {
		if got := float64(avRate(tt.speed)); math.Abs(got-tt.want) > 0.001 {
			t.Errorf("avRate(%v) = %v, want %v", tt.speed, got, tt.want)
		}
	}
	prev := float32(-1)
	for s := MinSpeed; s <= MaxSpeed; s += 0.01 {
		r := avRate(s)
		if r < prev {
			t.Fatalf("avRate not monotonic at %v", s)
		}
		prev = r
	}
}

func TestSAPIRate(t *testing.T) {
	tests := []struct {
		speed float64
		want  int32
	}{
		{0.5, -6},
		{1.0, 0},
		{1.5, 4},
		{2.0, 6},
		{3.0, 10},
		{9.0, 10},
		{0.1, -10},
	}
	for _, tt := range tests {
		if got := sapiRate(tt.speed); got != tt.want {
			t.Errorf("sapiRate(%v) = %v, want %v", tt.speed, got, tt.want)
		}
	}
}

func TestSAPIPitch(t *testing.T) {
	tests := []struct {
		pitch float64
		want  int32
	}{
		{0.5, -10},
		{0.75, -4},
		{1.0, 0},
		{1.5, 6},
		{2.0, 10},
	}
	for _, tt := range tests {
		if got := sapiPitch(tt.pitch); got != tt.want {
			t.Errorf("sapiPitch(%v) = %v, want %v", tt.pitch, got, tt.want)
		}
	}
}

func TestSAPIVolume(t *testing.T) {
	tests := []struct {
		volume float64
		want   uint16
	}{
		{0.001, 1},
		{0.5, 50},
		{1.0, 100},
	}
	for _, tt := range tests {
		if got := sapiVolume(tt.volume); got != tt.want {
			t.Errorf("sapiVolume(%v) = %v, want %v", tt.volume, got, tt.want)
		}
	}
}

func TestEspeakMappings(t *testing.T) {
	for _, tt := range []struct {
		got, want int32
	}{
		{espeakRate(0.5), 88}, {espeakRate(1), 175}, {espeakRate(2), 350}, {espeakRate(9), 450},
		{espeakPitch(0.5), 0}, {espeakPitch(1), 50}, {espeakPitch(2), 100},
		{espeakVolume(0.001), 1}, {espeakVolume(0.5), 50}, {espeakVolume(1), 100},
	} {
		if tt.got != tt.want {
			t.Errorf("got %d, want %d", tt.got, tt.want)
		}
	}
}
