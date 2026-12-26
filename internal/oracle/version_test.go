// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package oracle_test

import (
	"testing"

	"github.com/connerohnesorge/goonix/internal/oracle"
)

func TestPinnedNixVersionWhenPresent(t *testing.T) { oracle.RequireNix224(t) }
