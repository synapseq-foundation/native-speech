// Copyright (C) 2026 SynapSeq Contributors
//
// SPDX-License-Identifier: Apache-2.0

package nativespeech_test

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	nativespeech "github.com/synapseq-foundation/native-speech"
)

// Wrap the program's main function with Main so that synthesis works on
// macOS. On other platforms Main simply calls the function.
func ExampleMain() {
	nativespeech.Main(func() {
		// The rest of the program runs here.
		fmt.Println("speech supported:", nativespeech.Supported())
	})
}

func ExampleVoices() {
	voices, err := nativespeech.Voices()
	if errors.Is(err, nativespeech.ErrUnsupported) {
		log.Fatal("no text-to-speech on this platform")
	}
	if err != nil {
		log.Fatal(err)
	}
	for _, v := range voices {
		fmt.Printf("%s (%s) %s\n", v.Name, v.Language, v.ID)
	}
}

func ExampleSynthesize() {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	pcm, err := nativespeech.Synthesize(ctx, nativespeech.Request{
		Text:  "You are entering a deep state of relaxation.",
		Voice: "Samantha", // ID or name; empty selects the system default
		Speed: 0.9,        // multiplier within [MinSpeed, MaxSpeed]
		PostProcessing: nativespeech.PostProcessing{
			Warmth:      25,
			Softness:    30,
			DeEsser:     20,
			Compression: 20,
			Fade:        500 * time.Millisecond,
			Normalize:   true,
		},
	})
	var notFound *nativespeech.VoiceNotFoundError
	if errors.As(err, &notFound) {
		log.Fatalf("install the voice %q first", notFound.Name)
	}
	if err != nil {
		log.Fatal(err)
	}

	frames := len(pcm.Samples) / pcm.Channels
	fmt.Printf("%.2fs of audio at %d Hz\n", float64(frames)/float64(pcm.SampleRate), pcm.SampleRate)
}
