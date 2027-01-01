// Copyright 2026 The goonix authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package store

import (
	gonixdrv "github.com/nix-community/go-nix/pkg/derivation"
)

// Derivation is a parsed .drv file.
type Derivation = gonixdrv.Derivation

// Output is one output of a derivation. That of a fixed-output derivation has a
// hash, and an algorithm that starts with "r:" if the hash is of its NAR.
type Output = gonixdrv.Output
