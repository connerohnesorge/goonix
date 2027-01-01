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

	"github.com/connerohnesorge/goonix/internal/fetch"
)

// downloadChecked is the body of a small answer, such as that of an API.
func downloadChecked(rawURL string) ([]byte, error) {
	return downloadWith(rawURL, nil)
}

// downloadWith is downloadChecked with a header for the server.
func downloadWith(rawURL string, header http.Header) ([]byte, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, err
	}
	client := *fetch.Client(u.Hostname())
	client.Timeout = 20 * time.Second
	req, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	for name, values := range header {
		req.Header[name] = values
	}
	resp, err := client.Do(req)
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
func fetchArchive(in fetch.Attrs, rawURL, rev string, header http.Header) (*fetch.Tree, error) {
	tree, err := fetch.Tarball(rawURL, header)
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

// forgeRepo is the repository of an input. It has the commit if the input names
// one, and else the branch or tag to look for.
type forgeRepo struct {
	host, owner, repo, rev, ref string
	// header has the access token for the host, if the settings have one.
	header http.Header
}

func forgeInput(in fetch.Attrs, host string, authorize func(token string) (name, value string)) (forgeRepo, error) {
	r := forgeRepo{host: host, ref: "HEAD"}
	for name, field := range map[string]*string{"host": &r.host, "owner": &r.owner, "repo": &r.repo, "ref": &r.ref} {
		value, ok, err := in.Str(name)
		if err != nil {
			return r, err
		}
		if ok && value != "" {
			*field = value
		}
	}
	token, err := accessToken(r.host)
	if err != nil {
		return r, err
	}
	if token != "" {
		if name, value := authorize(token); name != "" {
			r.header = http.Header{}
			r.header.Set(name, value)
		}
	}
	r.rev, err = in.Rev()
	return r, err
}

func fetchGitHub(in fetch.Attrs) (*fetch.Tree, error) {
	r, err := forgeInput(in, "github.com", githubHeader)
	if err != nil {
		return nil, err
	}
	name := url.PathEscape(r.owner) + "/" + url.PathEscape(r.repo)
	api := "https://" + r.host + "/api/v3/repos/" + name
	archive := api + "/tarball/"
	if r.host == "github.com" {
		api = githubAPI + "/repos/" + name
		archive = api + "/tarball/"
		if r.header == nil {
			// Unlike the API, this address has no low limit on requests.
			archive = "https://codeload.github.com/" + name + "/tar.gz/"
		}
	}
	if r.rev == "" {
		body, err := downloadWith(api+"/commits/"+r.ref, r.header)
		if err != nil {
			return nil, err
		}
		var commit struct {
			SHA string `json:"sha"`
		}
		if err := json.Unmarshal(body, &commit); err != nil || !isGitRev(commit.SHA) {
			return nil, fmt.Errorf("unable to parse GitHub commit for %s/%s", r.owner, r.repo)
		}
		r.rev = commit.SHA
	}
	return fetchArchive(in, archive+r.rev, r.rev, r.header)
}

func fetchGitLab(in fetch.Attrs) (*fetch.Tree, error) {
	r, err := forgeInput(in, "gitlab.com", gitlabHeader)
	if err != nil {
		return nil, err
	}
	api := "https://" + r.host + "/api/v4/projects/" + url.PathEscape(r.owner+"/"+r.repo) + "/repository"
	if r.rev == "" {
		body, err := downloadWith(api+"/commits?ref_name="+url.QueryEscape(r.ref), r.header)
		if err != nil {
			return nil, err
		}
		var commits []struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(body, &commits); err != nil || len(commits) == 0 || !isGitRev(commits[0].ID) {
			return nil, fmt.Errorf("No commits returned by GitLab API -- does the git ref really exist?")
		}
		r.rev = commits[0].ID
	}
	return fetchArchive(in, api+"/archive.tar.gz?sha="+r.rev, r.rev, r.header)
}

func fetchSourceHut(in fetch.Attrs) (*fetch.Tree, error) {
	r, err := forgeInput(in, "git.sr.ht", sourcehutHeader)
	if err != nil {
		return nil, err
	}
	base := "https://" + r.host + "/" + r.owner + "/" + r.repo
	if r.rev == "" {
		// Nix resolves HEAD and tags through the dumb git protocol, not
		// git.sr.ht/<owner>/<repo>/<rev>, which is always a 404.
		if r.rev, err = sourcehutResolveRef(base, r.ref, r.header); err != nil {
			return nil, err
		}
	}
	return fetchArchive(in, base+"/archive/"+r.rev+".tar.gz", r.rev, r.header)
}

var lsRemoteLine = regexp.MustCompile(`^(ref: *)?(\S+)(?:\t+(.*))?$`)

func sourcehutResolveRef(base, ref string, header http.Header) (string, error) {
	pattern := "refs/(heads|tags)/" + ref
	if ref == "HEAD" {
		body, err := downloadWith(base+"/HEAD", header)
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
	body, err := downloadWith(base+"/info/refs", header)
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
