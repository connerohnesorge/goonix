// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package eval

import (
	"fmt"
	"os"
	"strings"

	"github.com/connerohnesorge/goonix/internal/nixconf"
)

// githubAPI is GitHub's API. Tests point
// it at a local server.
var githubAPI = "https://api.github.com"

// githubHeader is the header with an access token for GitHub's API. GitHub
// answers only a few requests an hour from an address that sends none.
func githubHeader(token string) (name, value string) { return "Authorization", "token " + token }

func sourcehutHeader(token string) (name, value string) { return "Authorization", "Bearer " + token }

// gitlabHeader is the header for a token such as PAT:x or OAuth2:x. As in Nix
// any other kind is the name of the header. A token without a kind is not sent,
// and not printed either.
func gitlabHeader(token string) (name, value string) {
	kind, value, ok := strings.Cut(token, ":")
	if !ok {
		fmt.Fprintln(os.Stderr, "warning: a GitLab access token has no type, such as PAT: or OAuth2:, in front")
		return "", ""
	}
	switch kind {
	case "OAuth2":
		return "Authorization", "Bearer " + value
	case "PAT":
		return "Private-Token", value
	}
	fmt.Fprintf(os.Stderr, "warning: Unrecognized GitLab token type %s\n", kind)
	return kind, value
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
