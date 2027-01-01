// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package builder

import "github.com/connerohnesorge/goonix/internal/nixconf"

type nixSettings nixconf.Settings

func loadNixSettings() (nixSettings, error) {
	s, err := nixconf.Load()
	return nixSettings(s), err
}
