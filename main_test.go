// Copyright (C) 2026 SynapSeq Contributors
//
// SPDX-License-Identifier: Apache-2.0

package nativespeech

import (
	"os"
	"testing"
)

func TestMain(m *testing.M) {
	code := 0
	Main(func() { code = m.Run() })
	os.Exit(code)
}
