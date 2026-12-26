// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package eval

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/connerohnesorge/goonix/fetch"
)

// These are the hosts of the forges. Tests point them at a local server.
var (
	githubAPI     = "https://api.github.com"
	githubArchive = "https://codeload.github.com"
	gitlabAPI     = "https://gitlab.com/api/v4"
	sourcehutRoot = "https://git.sr.ht"
)

// downloadChecked is the body of a small answer, such as that of an API.
func downloadChecked(rawURL string) ([]byte, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, err
	}
	client := *fetch.Client(u.Hostname())
	client.Timeout = 20 * time.Second
	resp, err := client.Get(rawURL)
	if err != nil {
		return nil, fmt.Errorf("unable to download '%s': %s", rawURL, err.Error())
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unable to download '%s': HTTP error %d\n\nresponse body:\n\n%s", rawURL, resp.StatusCode, body)
	}
	return body, nil
}

// fetchArchive gets the archive of the commit rev of the input in.
func fetchArchive(in fetch.Attrs, rawURL, rev string) (*fetch.Tree, error) {
	tree, err := fetch.Fetch(fetch.Attrs{"type": "tarball", "url": rawURL})
	if err != nil {
		return nil, err
	}
	out := fetch.Attrs{"rev": rev}
	for k, v := range in {
		if k != "ref" && k != "rev" {
			out[k] = v
		}
	}
	if t, ok := tree.Attrs["lastModified"]; ok {
		out["lastModified"] = t
	}
	tree.Attrs = out
	return tree, nil
}

// forgeInput is the repository of an input, its commit if it names one, and
// else the branch or tag to look for.
func forgeInput(in fetch.Attrs) (owner, repo, rev, ref string, err error) {
	owner, _ = in["owner"].(string)
	repo, _ = in["repo"].(string)
	if rev, err = in.Rev(); err != nil {
		return "", "", "", "", err
	}
	ref, hasRef, err := in.Str("ref")
	if err != nil {
		return "", "", "", "", err
	}
	if !hasRef || ref == "" {
		ref = "HEAD"
	}
	return owner, repo, rev, ref, nil
}

func fetchGitHub(in fetch.Attrs) (*fetch.Tree, error) {
	owner, repo, rev, ref, err := forgeInput(in)
	if err != nil {
		return nil, err
	}
	name := url.PathEscape(owner) + "/" + url.PathEscape(repo)
	if rev == "" {
		body, err := downloadChecked(githubAPI + "/repos/" + name + "/commits/" + ref)
		if err != nil {
			return nil, err
		}
		var commit struct {
			SHA string `json:"sha"`
		}
		if err := json.Unmarshal(body, &commit); err != nil || !isGitRev(commit.SHA) {
			return nil, fmt.Errorf("unable to parse GitHub commit for %s/%s", owner, repo)
		}
		rev = commit.SHA
	}
	return fetchArchive(in, githubArchive+"/"+name+"/tar.gz/"+rev, rev)
}

func fetchGitLab(in fetch.Attrs) (*fetch.Tree, error) {
	owner, repo, rev, ref, err := forgeInput(in)
	if err != nil {
		return nil, err
	}
	if rev != "" {
		ref = rev
	}
	project := gitlabAPI + "/projects/" + url.PathEscape(owner+"/"+repo) + "/repository"
	body, err := downloadChecked(project + "/commits?ref_name=" + url.QueryEscape(ref))
	if err != nil {
		return nil, err
	}
	var commits []struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(body, &commits); err != nil || len(commits) == 0 || !isGitRev(commits[0].ID) {
		return nil, fmt.Errorf("No commits returned by GitLab API -- does the git ref really exist?")
	}
	return fetchArchive(in, project+"/archive.tar.gz?sha="+commits[0].ID, commits[0].ID)
}

func fetchSourceHut(in fetch.Attrs) (*fetch.Tree, error) {
	owner, repo, rev, ref, err := forgeInput(in)
	if err != nil {
		return nil, err
	}
	base := sourcehutRoot + "/" + owner + "/" + repo
	if rev == "" {
		// Nix resolves HEAD and tags through the dumb git protocol, not
		// git.sr.ht/<owner>/<repo>/<rev>, which is always a 404.
		if rev, err = sourcehutResolveRef(base, ref); err != nil {
			return nil, err
		}
	}
	return fetchArchive(in, base+"/archive/"+rev+".tar.gz", rev)
}

var lsRemoteLine = regexp.MustCompile(`^(ref: *)?(\S+)(?:\t+(.*))?$`)

func sourcehutResolveRef(base, ref string) (string, error) {
	pattern := "refs/(heads|tags)/" + ref
	if ref == "HEAD" {
		body, err := downloadChecked(base + "/HEAD")
		if err != nil {
			return "", err
		}
		line, _, _ := strings.Cut(string(body), "\n")
		_, target, _, ok := parseLsRemoteLine(strings.TrimRight(line, "\r"))
		if !ok {
			return "", fmt.Errorf("in '%s', couldn't resolve HEAD ref '%s'", base, ref)
		}
		pattern = target
	}
	re, err := regexp.Compile("^(?:" + pattern + ")$")
	if err != nil {
		return "", err
	}
	body, err := downloadChecked(base + "/info/refs")
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(string(body), "\n") {
		_, target, reference, ok := parseLsRemoteLine(strings.TrimRight(line, "\r"))
		if ok && reference != "" && re.MatchString(reference) {
			return target, nil
		}
	}
	return "", fmt.Errorf("in '%s', couldn't find ref '%s'", base, ref)
}

func parseLsRemoteLine(line string) (symbolic bool, target, reference string, ok bool) {
	m := lsRemoteLine.FindStringSubmatch(line)
	if m == nil {
		return false, "", "", false
	}
	return m[1] != "", m[2], m[3], true
}
