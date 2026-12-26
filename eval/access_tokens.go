// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package eval

import (
	"strings"

	"github.com/connerohnesorge/goonix/internal/nixconf"
)

// githubAPI is the host that names the commit of a branch or tag. Tests point
// it at a local server.
var githubAPI = "https://api.github.com"

// githubAuthorization is the Authorization header for GitHub's API, or empty
// without a token. GitHub answers only a few requests an hour from an address
// that sends none.
func githubAuthorization() (string, error) {
	token, err := accessToken("github.com")
	if err != nil || token == "" {
		return "", err
	}
	return "token " + token, nil
}

// accessToken is the token for host in Nix's access-tokens setting, or empty.
func accessToken(host string) (string, error) {
	settings, err := nixconf.Load()
	if err != nil {
		return "", err
	}
	for _, field := range strings.Fields(settings["access-tokens"] + " " + settings["extra-access-tokens"]) {
		// As in Nix, the first one for a host counts.
		if h, token, ok := strings.Cut(field, "="); ok && h == host {
			return token, nil
		}
	}
	return "", nil
}
