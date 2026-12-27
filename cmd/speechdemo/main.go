// Copyright (C) 2026 SynapSeq Contributors
//
// SPDX-License-Identifier: Apache-2.0

// Command speechdemo lists voices or writes a spoken phrase to a WAV file.
package main

import (
	"context"
	"encoding/binary"
	"flag"
	"fmt"
	"os"
	"time"

	nativespeech "github.com/synapseq-foundation/native-speech"
)

func main() {
	nativespeech.Main(run)
}

func run() {
	list := flag.Bool("voices", false, "list installed voices")
	voice := flag.String("voice", "", "voice name or ID")
	speed := flag.Float64("speed", 1, "speed multiplier (0.5..2)")
	pitch := flag.Float64("pitch", 1, "pitch multiplier (0.5..2)")
	volume := flag.Float64("volume", 1, "volume (0..1]")
	lead := flag.Duration("lead", 0, "leading silence, e.g. 500ms")
	trail := flag.Duration("trail", 0, "trailing silence, e.g. 1s")
	out := flag.String("o", "out.wav", "output WAV path")
	timeout := flag.Duration("timeout", time.Minute, "synthesis timeout")
	flag.Parse()

	if *list {
		voices, err := nativespeech.Voices()
		exitOn(err)
		for _, v := range voices {
			fmt.Printf("%-32s %-8s %-8s %-9s %s\n", v.Name, v.Language, v.Gender, v.Quality, v.ID)
		}
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()
	start := time.Now()
	pcm, err := nativespeech.Synthesize(ctx, nativespeech.Request{
		Text:            flag.Arg(0),
		Voice:           *voice,
		Speed:           *speed,
		Pitch:           *pitch,
		Volume:          *volume,
		LeadingSilence:  *lead,
		TrailingSilence: *trail,
	})
	exitOn(err)
	fmt.Printf("%d Hz, %d ch, %.2fs audio in %s\n", pcm.SampleRate, pcm.Channels, pcm.Duration().Seconds(), time.Since(start).Round(time.Millisecond))
	exitOn(writeWAV(*out, pcm))
}

func writeWAV(path string, pcm *nativespeech.PCM) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	dataLen := uint32(len(pcm.Samples) * 2)
	hdr := []any{
		[4]byte{'R', 'I', 'F', 'F'}, 36 + dataLen, [4]byte{'W', 'A', 'V', 'E'},
		[4]byte{'f', 'm', 't', ' '}, uint32(16), uint16(1), uint16(pcm.Channels), uint32(pcm.SampleRate),
		uint32(pcm.SampleRate * pcm.Channels * 2), uint16(pcm.Channels * 2), uint16(16),
		[4]byte{'d', 'a', 't', 'a'}, dataLen, pcm.Samples,
	}
	for _, v := range hdr {
		if err := binary.Write(f, binary.LittleEndian, v); err != nil {
			return err
		}
	}
	return nil
}

func exitOn(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
