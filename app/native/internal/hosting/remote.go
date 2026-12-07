package hosting

import (
	"net/url"
	"strings"
)

// ParseRemote inspects a Git remote URL (HTTPS, SSH SCP-style, ssh://) and
// matches it against well-known public hosts or user-configured self-managed
// servers (GHES, self-managed GitLab, Forgejo/Gitea, Bitbucket Data Center).
func ParseRemote(rawURL string, servers []HostServer) (RepoTarget, bool) {
	raw := strings.TrimSpace(rawURL)
	if raw == "" {
		return RepoTarget{}, false
	}
	var scheme, host, path string
	if strings.Contains(raw, "://") {
		u, err := url.Parse(raw)
		if err != nil || u.Host == "" {
			return RepoTarget{}, false
		}
		scheme = strings.ToLower(u.Scheme)
		host = strings.ToLower(u.Host)
		path = strings.TrimPrefix(u.Path, "/")
	} else if colon := strings.Index(raw, ":"); colon > 0 && !strings.Contains(raw[:colon], "/") {
		// SCP-like SSH syntax: git@github.com:owner/repo.git
		left := raw[:colon]
		if at := strings.LastIndex(left, "@"); at >= 0 {
			left = left[at+1:]
		}
		scheme = "https"
		host = strings.ToLower(strings.TrimSpace(left))
		path = strings.TrimPrefix(raw[colon+1:], "/")
	} else {
		return RepoTarget{}, false
	}
	if scheme != "http" {
		scheme = "https"
	}
	path = strings.TrimSuffix(strings.TrimSuffix(path, "/"), ".git")
	if host == "" || path == "" {
		return RepoTarget{}, false
	}
	baseURL := scheme + "://" + host

	// Check configured custom servers first so self-managed hosts map accurately.
	var configuredKind ProviderKind
	for _, srv := range servers {
		if u, err := url.Parse(strings.TrimSpace(srv.BaseURL)); err == nil && strings.EqualFold(u.Host, host) {
			configuredKind = srv.Kind
			if u.Scheme != "" {
				baseURL = strings.ToLower(u.Scheme) + "://" + strings.ToLower(u.Host)
			}
			break
		}
	}

	segs := strings.Split(path, "/")

	// Azure DevOps: dev.azure.com/{org}/{project}/_git/{repo}
	if host == "dev.azure.com" || configuredKind == ProviderAzureDevOps {
		if len(segs) >= 4 && segs[2] == "_git" {
			return RepoTarget{
				Kind:      ProviderAzureDevOps,
				Host:      host,
				BaseURL:   baseURL,
				Owner:     segs[0],
				Project:   segs[1],
				Repo:      segs[3],
				RemoteURL: raw,
			}, true
		}
		if len(segs) >= 3 && segs[1] == "_git" {
			return RepoTarget{
				Kind:      ProviderAzureDevOps,
				Host:      host,
				BaseURL:   baseURL,
				Owner:     segs[0],
				Project:   segs[0],
				Repo:      segs[2],
				RemoteURL: raw,
			}, true
		}
	}
	if strings.HasSuffix(host, ".visualstudio.com") && len(segs) >= 3 && segs[1] == "_git" {
		org := strings.TrimSuffix(host, ".visualstudio.com")
		return RepoTarget{
			Kind:      ProviderAzureDevOps,
			Host:      "dev.azure.com",
			BaseURL:   "https://dev.azure.com",
			Owner:     org,
			Project:   segs[0],
			Repo:      segs[2],
			RemoteURL: raw,
		}, true
	}

	// Bitbucket Data Center / Server: /scm/{project}/{repo} or /projects/{project}/repos/{repo}
	if configuredKind == ProviderBitbucketServer || (len(segs) >= 3 && segs[0] == "scm") || (len(segs) >= 4 && segs[0] == "projects" && segs[2] == "repos") {
		if len(segs) >= 3 && segs[0] == "scm" {
			return RepoTarget{
				Kind:      ProviderBitbucketServer,
				Host:      host,
				BaseURL:   baseURL,
				Project:   segs[1],
				Owner:     segs[1],
				Repo:      segs[2],
				RemoteURL: raw,
			}, true
		}
		if len(segs) >= 4 && segs[0] == "projects" && segs[2] == "repos" {
			return RepoTarget{
				Kind:      ProviderBitbucketServer,
				Host:      host,
				BaseURL:   baseURL,
				Project:   segs[1],
				Owner:     segs[1],
				Repo:      segs[3],
				RemoteURL: raw,
			}, true
		}
		if len(segs) >= 2 && configuredKind == ProviderBitbucketServer {
			return RepoTarget{
				Kind:      ProviderBitbucketServer,
				Host:      host,
				BaseURL:   baseURL,
				Project:   segs[0],
				Owner:     segs[0],
				Repo:      segs[1],
				RemoteURL: raw,
			}, true
		}
	}

	if len(segs) < 2 {
		return RepoTarget{}, false
	}
	owner := strings.Join(segs[:len(segs)-1], "/")
	repo := segs[len(segs)-1]

	kind := configuredKind
	if kind == "" {
		switch {
		case host == "github.com":
			kind = ProviderGitHub
		case host == "gitlab.com" || strings.Contains(host, "gitlab"):
			kind = ProviderGitLab
		case host == "bitbucket.org":
			kind = ProviderBitbucket
		case host == "codeberg.org" || strings.Contains(host, "forgejo") || strings.Contains(host, "gitea"):
			kind = ProviderForgejo
		default:
			return RepoTarget{}, false
		}
	}
	return RepoTarget{
		Kind:      kind,
		Host:      host,
		BaseURL:   baseURL,
		Owner:     owner,
		Repo:      repo,
		RemoteURL: raw,
	}, true
}

// NormalizeHostOrigin extracts lowercase scheme://host for strict token binding.
func NormalizeHostOrigin(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return ""
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme == "" {
		scheme = "https"
	}
	return scheme + "://" + strings.ToLower(u.Host)
}
