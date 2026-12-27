// Copyright (C) 2026 SynapSeq Contributors
//
// SPDX-License-Identifier: Apache-2.0

package nativespeech

import (
	"errors"
	"testing"
	"time"
)

func TestNormalizeRequest(t *testing.T) {
	tests := []struct {
		name string
		req  Request
		want params
		err  error
	}{
		{"defaults", Request{Text: "hi"}, params{1, 1, 1}, nil},
		{"explicit", Request{Text: "hi", Speed: 1.5, Pitch: 0.8, Volume: 0.4}, params{1.5, 0.8, 0.4}, nil},
		{"empty text", Request{Text: "  "}, params{}, ErrInvalidRequest},
		{"speed too low", Request{Text: "hi", Speed: 0.4}, params{}, ErrInvalidRequest},
		{"speed too high", Request{Text: "hi", Speed: 2.1}, params{}, ErrInvalidRequest},
		{"pitch too low", Request{Text: "hi", Pitch: 0.49}, params{}, ErrInvalidRequest},
		{"pitch too high", Request{Text: "hi", Pitch: 2.5}, params{}, ErrInvalidRequest},
		{"negative volume", Request{Text: "hi", Volume: -0.1}, params{}, ErrInvalidRequest},
		{"volume too high", Request{Text: "hi", Volume: 1.1}, params{}, ErrInvalidRequest},
		{"negative leading silence", Request{Text: "hi", LeadingSilence: -time.Millisecond}, params{}, ErrInvalidRequest},
		{"negative trailing silence", Request{Text: "hi", TrailingSilence: -time.Millisecond}, params{}, ErrInvalidRequest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := normalizeRequest(&tt.req)
			if !errors.Is(err, tt.err) || got != tt.want {
				t.Fatalf("got (%+v, %v), want (%+v, %v)", got, err, tt.want, tt.err)
			}
		})
	}
}

func TestPadSilence(t *testing.T) {
	pcm := &PCM{SampleRate: 1000, Channels: 2, Samples: []int16{1, 2, 3, 4}}
	got := padSilence(pcm, 2*time.Millisecond, time.Millisecond)
	want := []int16{0, 0, 0, 0, 1, 2, 3, 4, 0, 0}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
	if same := padSilence(pcm, 0, 0); &same[0] != &pcm.Samples[0] {
		t.Fatal("zero silence must not copy")
	}
}

func TestPCMDuration(t *testing.T) {
	pcm := &PCM{SampleRate: 1000, Channels: 2, Samples: make([]int16, 3000)}
	if d := pcm.Duration(); d != 1500*time.Millisecond {
		t.Fatalf("Duration() = %v", d)
	}
	if d := (*PCM)(nil).Duration(); d != 0 {
		t.Fatalf("nil Duration() = %v", d)
	}
}

func TestFindVoice(t *testing.T) {
	all := []Voice{{ID: "a.id", Name: "Samantha"}, {ID: "Samantha", Name: "Other"}}
	if v, _ := findVoice(all, "Samantha"); v.Name != "Other" {
		t.Fatalf("ID match must win, got %+v", v)
	}
	if v, _ := findVoice(all, "samantha"); v.ID != "a.id" {
		t.Fatalf("case-insensitive name match failed, got %+v", v)
	}
	if _, err := findVoice(all, "nope"); !errors.Is(err, ErrVoiceNotFound) {
		t.Fatalf("want ErrVoiceNotFound, got %v", err)
	}
}

func TestStringers(t *testing.T) {
	if GenderFemale.String() != "female" || GenderMale.String() != "male" || GenderUnknown.String() != "unknown" {
		t.Fatal("Gender.String mismatch")
	}
	if QualityDefault.String() != "default" || QualityEnhanced.String() != "enhanced" || QualityPremium.String() != "premium" {
		t.Fatal("Quality.String mismatch")
	}
}
