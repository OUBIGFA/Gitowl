package hosting

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

func githubAPIBase(target RepoTarget) (apiBase, expectedOrigin string) {
	if strings.EqualFold(target.Host, "github.com") {
		return "https://api.github.com", "https://api.github.com"
	}
	origin := NormalizeHostOrigin(target.BaseURL)
	return origin + "/api/v3", origin
}

func (c *Client) githubListPRs(ctx context.Context, target RepoTarget, token, state string) ([]PullRequest, error) {
	if state == "" {
		state = "open"
	}
	api, origin := githubAPIBase(target)
	endpoint := fmt.Sprintf("%s/repos/%s/%s/pulls?state=%s&per_page=50", api, target.Owner, target.Repo, url.QueryEscape(state))
	var raw []struct {
		Number    int    `json:"number"`
		Title     string `json:"title"`
		Body      string `json:"body"`
		State     string `json:"state"`
		Draft     bool   `json:"draft"`
		HTMLURL   string `json:"html_url"`
		CreatedAt string `json:"created_at"`
		UpdatedAt string `json:"updated_at"`
		MergedAt  string `json:"merged_at"`
		User      struct {
			Login string `json:"login"`
		} `json:"user"`
		Head struct {
			Ref string `json:"ref"`
			SHA string `json:"sha"`
		} `json:"head"`
		Base struct {
			Ref string `json:"ref"`
			SHA string `json:"sha"`
		} `json:"base"`
		Labels []struct {
			Name string `json:"name"`
		} `json:"labels"`
		RequestedReviewers []struct {
			Login string `json:"login"`
		} `json:"requested_reviewers"`
	}
	headers := map[string]string{"Accept": "application/vnd.github+json"}
	if err := c.doJSON(ctx, http.MethodGet, endpoint, origin, "Bearer", token, nil, headers, &raw); err != nil {
		return nil, err
	}
	out := make([]PullRequest, 0, len(raw))
	for _, r := range raw {
		st := r.State
		if r.MergedAt != "" {
			st = "merged"
		}
		labels := make([]string, 0, len(r.Labels))
		for _, l := range r.Labels {
			labels = append(labels, l.Name)
		}
		reviewers := make([]string, 0, len(r.RequestedReviewers))
		for _, rv := range r.RequestedReviewers {
			reviewers = append(reviewers, rv.Login)
		}
		out = append(out, PullRequest{
			Number:             r.Number,
			Title:              r.Title,
			Body:               r.Body,
			State:              st,
			Draft:              r.Draft,
			Author:             r.User.Login,
			SourceBranch:       r.Head.Ref,
			TargetBranch:       r.Base.Ref,
			HeadSHA:            r.Head.SHA,
			BaseSHA:            r.Base.SHA,
			URL:                r.HTMLURL,
			Labels:             labels,
			RequestedReviewers: reviewers,
			CreatedAt:          r.CreatedAt,
			UpdatedAt:          r.UpdatedAt,
		})
	}
	return out, nil
}

func (c *Client) githubPRDetail(ctx context.Context, target RepoTarget, token string, number int) (PrDetail, error) {
	api, origin := githubAPIBase(target)
	headers := map[string]string{"Accept": "application/vnd.github+json"}
	var raw struct {
		Number       int    `json:"number"`
		Title        string `json:"title"`
		Body         string `json:"body"`
		State        string `json:"state"`
		Draft        bool   `json:"draft"`
		HTMLURL      string `json:"html_url"`
		Additions    int    `json:"additions"`
		Deletions    int    `json:"deletions"`
		ChangedFiles int    `json:"changed_files"`
		Mergeable    *bool  `json:"mergeable"`
		CreatedAt    string `json:"created_at"`
		UpdatedAt    string `json:"updated_at"`
		MergedAt     string `json:"merged_at"`
		User         struct {
			Login string `json:"login"`
		} `json:"user"`
		Head struct {
			Ref string `json:"ref"`
			SHA string `json:"sha"`
		} `json:"head"`
		Base struct {
			Ref string `json:"ref"`
			SHA string `json:"sha"`
		} `json:"base"`
	}
	if err := c.doJSON(ctx, http.MethodGet, fmt.Sprintf("%s/repos/%s/%s/pulls/%d", api, target.Owner, target.Repo, number), origin, "Bearer", token, nil, headers, &raw); err != nil {
		return PrDetail{}, err
	}
	st := raw.State
	if raw.MergedAt != "" {
		st = "merged"
	}
	detail := PrDetail{
		PR: PullRequest{
			Number:       raw.Number,
			Title:        raw.Title,
			Body:         raw.Body,
			State:        st,
			Draft:        raw.Draft,
			Author:       raw.User.Login,
			SourceBranch: raw.Head.Ref,
			TargetBranch: raw.Base.Ref,
			HeadSHA:      raw.Head.SHA,
			BaseSHA:      raw.Base.SHA,
			URL:          raw.HTMLURL,
			Additions:    raw.Additions,
			Deletions:    raw.Deletions,
			ChangedFiles: raw.ChangedFiles,
			CreatedAt:    raw.CreatedAt,
			UpdatedAt:    raw.UpdatedAt,
		},
		Mergeable: raw.Mergeable == nil || *raw.Mergeable,
	}
	var rawFiles []struct {
		Filename         string `json:"filename"`
		PreviousFilename string `json:"previous_filename"`
		Status           string `json:"status"`
		Additions        int    `json:"additions"`
		Deletions        int    `json:"deletions"`
		Patch            string `json:"patch"`
	}
	if err := c.doJSON(ctx, http.MethodGet, fmt.Sprintf("%s/repos/%s/%s/pulls/%d/files?per_page=100", api, target.Owner, target.Repo, number), origin, "Bearer", token, nil, headers, &rawFiles); err == nil {
		for _, f := range rawFiles {
			detail.Files = append(detail.Files, PrFile{
				Path:      f.Filename,
				OldPath:   f.PreviousFilename,
				Status:    f.Status,
				Additions: f.Additions,
				Deletions: f.Deletions,
				Patch:     f.Patch,
			})
		}
	}
	var rawComments []struct {
		ID        int64  `json:"id"`
		Body      string `json:"body"`
		CreatedAt string `json:"created_at"`
		UpdatedAt string `json:"updated_at"`
		User      struct {
			Login string `json:"login"`
		} `json:"user"`
	}
	if err := c.doJSON(ctx, http.MethodGet, fmt.Sprintf("%s/repos/%s/%s/issues/%d/comments?per_page=100", api, target.Owner, target.Repo, number), origin, "Bearer", token, nil, headers, &rawComments); err == nil {
		for _, cm := range rawComments {
			detail.Comments = append(detail.Comments, PrComment{
				ID:        strconv.FormatInt(cm.ID, 10),
				Author:    cm.User.Login,
				Body:      cm.Body,
				CreatedAt: cm.CreatedAt,
				UpdatedAt: cm.UpdatedAt,
			})
		}
	}
	return detail, nil
}

func (c *Client) githubCreatePR(ctx context.Context, target RepoTarget, token string, req CreatePrRequest) (PullRequest, error) {
	api, origin := githubAPIBase(target)
	headers := map[string]string{"Accept": "application/vnd.github+json"}
	payload := map[string]any{
		"title": req.Title,
		"body":  req.Body,
		"head":  req.SourceBranch,
		"base":  req.TargetBranch,
		"draft": req.Draft,
	}
	var res struct {
		Number  int    `json:"number"`
		Title   string `json:"title"`
		State   string `json:"state"`
		HTMLURL string `json:"html_url"`
	}
	if err := c.doJSON(ctx, http.MethodPost, fmt.Sprintf("%s/repos/%s/%s/pulls", api, target.Owner, target.Repo), origin, "Bearer", token, payload, headers, &res); err != nil {
		return PullRequest{}, err
	}
	return PullRequest{Number: res.Number, Title: res.Title, State: res.State, URL: res.HTMLURL, SourceBranch: req.SourceBranch, TargetBranch: req.TargetBranch, Draft: req.Draft}, nil
}

func (c *Client) githubAddComment(ctx context.Context, target RepoTarget, token string, number int, body string) error {
	api, origin := githubAPIBase(target)
	headers := map[string]string{"Accept": "application/vnd.github+json"}
	return c.doJSON(ctx, http.MethodPost, fmt.Sprintf("%s/repos/%s/%s/issues/%d/comments", api, target.Owner, target.Repo, number), origin, "Bearer", token, map[string]string{"body": body}, headers, nil)
}

func (c *Client) githubAddLineComment(ctx context.Context, target RepoTarget, token string, number int, req PrLineCommentRequest) error {
	api, origin := githubAPIBase(target)
	headers := map[string]string{"Accept": "application/vnd.github+json"}
	payload := map[string]any{"body": req.Body, "path": req.Path, "line": req.Line, "side": req.Side}
	if req.CommitID != "" {
		payload["commit_id"] = req.CommitID
	}
	return c.doJSON(ctx, http.MethodPost, fmt.Sprintf("%s/repos/%s/%s/pulls/%d/comments", api, target.Owner, target.Repo, number), origin, "Bearer", token, payload, headers, nil)
}

func (c *Client) githubSubmitReview(ctx context.Context, target RepoTarget, token string, number int, req PrReviewRequest) error {
	api, origin := githubAPIBase(target)
	headers := map[string]string{"Accept": "application/vnd.github+json"}
	return c.doJSON(ctx, http.MethodPost, fmt.Sprintf("%s/repos/%s/%s/pulls/%d/reviews", api, target.Owner, target.Repo, number), origin, "Bearer", token, map[string]string{"event": req.Event, "body": req.Body}, headers, nil)
}

func (c *Client) githubMergePR(ctx context.Context, target RepoTarget, token string, number int, req PrMergeRequest) error {
	api, origin := githubAPIBase(target)
	headers := map[string]string{"Accept": "application/vnd.github+json"}
	payload := map[string]any{"merge_method": req.Method}
	if req.CommitTitle != "" {
		payload["commit_title"] = req.CommitTitle
	}
	if req.CommitMessage != "" {
		payload["commit_message"] = req.CommitMessage
	}
	return c.doJSON(ctx, http.MethodPut, fmt.Sprintf("%s/repos/%s/%s/pulls/%d/merge", api, target.Owner, target.Repo, number), origin, "Bearer", token, payload, headers, nil)
}

func (c *Client) githubListCIRuns(ctx context.Context, target RepoTarget, token, branch string) ([]CIRun, error) {
	api, origin := githubAPIBase(target)
	headers := map[string]string{"Accept": "application/vnd.github+json"}
	endpoint := fmt.Sprintf("%s/repos/%s/%s/actions/runs?per_page=30", api, target.Owner, target.Repo)
	if branch != "" {
		endpoint += "&branch=" + url.QueryEscape(branch)
	}
	var raw struct {
		WorkflowRuns []struct {
			ID         int64  `json:"id"`
			Name       string `json:"name"`
			HeadBranch string `json:"head_branch"`
			HeadSHA    string `json:"head_sha"`
			Event      string `json:"event"`
			Status     string `json:"status"`
			Conclusion string `json:"conclusion"`
			HTMLURL    string `json:"html_url"`
			CreatedAt  string `json:"created_at"`
			UpdatedAt  string `json:"updated_at"`
		} `json:"workflow_runs"`
	}
	if err := c.doJSON(ctx, http.MethodGet, endpoint, origin, "Bearer", token, nil, headers, &raw); err != nil {
		return nil, err
	}
	out := make([]CIRun, 0, len(raw.WorkflowRuns))
	for _, r := range raw.WorkflowRuns {
		out = append(out, CIRun{
			ID:         strconv.FormatInt(r.ID, 10),
			Name:       r.Name,
			Workflow:   r.Name,
			Branch:     r.HeadBranch,
			HeadSHA:    r.HeadSHA,
			Event:      r.Event,
			Status:     r.Status,
			Conclusion: r.Conclusion,
			URL:        r.HTMLURL,
			CreatedAt:  r.CreatedAt,
			UpdatedAt:  r.UpdatedAt,
		})
	}
	return out, nil
}

func (c *Client) githubCIRunJobs(ctx context.Context, target RepoTarget, token, runID string) ([]CIJob, error) {
	api, origin := githubAPIBase(target)
	headers := map[string]string{"Accept": "application/vnd.github+json"}
	var raw struct {
		Jobs []struct {
			ID         int64  `json:"id"`
			Name       string `json:"name"`
			Status     string `json:"status"`
			Conclusion string `json:"conclusion"`
			HTMLURL    string `json:"html_url"`
			Steps      []struct {
				Number     int    `json:"number"`
				Name       string `json:"name"`
				Status     string `json:"status"`
				Conclusion string `json:"conclusion"`
			} `json:"steps"`
		} `json:"jobs"`
	}
	if err := c.doJSON(ctx, http.MethodGet, fmt.Sprintf("%s/repos/%s/%s/actions/runs/%s/jobs?per_page=100", api, target.Owner, target.Repo, url.PathEscape(runID)), origin, "Bearer", token, nil, headers, &raw); err != nil {
		return nil, err
	}
	out := make([]CIJob, 0, len(raw.Jobs))
	for _, j := range raw.Jobs {
		steps := make([]CIStep, 0, len(j.Steps))
		for _, s := range j.Steps {
			steps = append(steps, CIStep{Number: s.Number, Name: s.Name, Status: s.Status, Conclusion: s.Conclusion})
		}
		out = append(out, CIJob{ID: strconv.FormatInt(j.ID, 10), Name: j.Name, Status: j.Status, Conclusion: j.Conclusion, URL: j.HTMLURL, Steps: steps})
	}
	return out, nil
}

func (c *Client) githubCIJobLog(ctx context.Context, target RepoTarget, token, jobID string) (string, error) {
	api, origin := githubAPIBase(target)
	return c.doText(ctx, fmt.Sprintf("%s/repos/%s/%s/actions/jobs/%s/logs", api, target.Owner, target.Repo, url.PathEscape(jobID)), origin, "Bearer", token)
}

func (c *Client) githubRerunFailed(ctx context.Context, target RepoTarget, token, runID string) error {
	api, origin := githubAPIBase(target)
	headers := map[string]string{"Accept": "application/vnd.github+json"}
	return c.doJSON(ctx, http.MethodPost, fmt.Sprintf("%s/repos/%s/%s/actions/runs/%s/rerun-failed-jobs", api, target.Owner, target.Repo, url.PathEscape(runID)), origin, "Bearer", token, nil, headers, nil)
}

func (c *Client) githubCommitStatus(ctx context.Context, target RepoTarget, token, sha string) (string, error) {
	api, origin := githubAPIBase(target)
	headers := map[string]string{"Accept": "application/vnd.github+json"}
	var raw struct {
		State string `json:"state"`
	}
	if err := c.doJSON(ctx, http.MethodGet, fmt.Sprintf("%s/repos/%s/%s/commits/%s/status", api, target.Owner, target.Repo, url.PathEscape(sha)), origin, "Bearer", token, nil, headers, &raw); err != nil {
		return "", err
	}
	return raw.State, nil
}

func (c *Client) githubListIssues(ctx context.Context, target RepoTarget, token, state string) ([]Issue, error) {
	if state == "" {
		state = "open"
	}
	api, origin := githubAPIBase(target)
	headers := map[string]string{"Accept": "application/vnd.github+json"}
	var raw []struct {
		Number      int    `json:"number"`
		Title       string `json:"title"`
		Body        string `json:"body"`
		State       string `json:"state"`
		Comments    int    `json:"comments"`
		HTMLURL     string `json:"html_url"`
		CreatedAt   string `json:"created_at"`
		UpdatedAt   string `json:"updated_at"`
		PullRequest any    `json:"pull_request"`
		User        struct {
			Login string `json:"login"`
		} `json:"user"`
	}
	if err := c.doJSON(ctx, http.MethodGet, fmt.Sprintf("%s/repos/%s/%s/issues?state=%s&per_page=50", api, target.Owner, target.Repo, url.QueryEscape(state)), origin, "Bearer", token, nil, headers, &raw); err != nil {
		return nil, err
	}
	var out []Issue
	for _, r := range raw {
		if r.PullRequest != nil {
			continue
		}
		out = append(out, Issue{
			Number:        r.Number,
			Title:         r.Title,
			Body:          r.Body,
			State:         r.State,
			Author:        r.User.Login,
			CommentsCount: r.Comments,
			URL:           r.HTMLURL,
			CreatedAt:     r.CreatedAt,
			UpdatedAt:     r.UpdatedAt,
		})
	}
	return out, nil
}

func (c *Client) githubIssueDetail(ctx context.Context, target RepoTarget, token string, number int) (IssueDetail, error) {
	api, origin := githubAPIBase(target)
	headers := map[string]string{"Accept": "application/vnd.github+json"}
	var raw struct {
		Number    int    `json:"number"`
		Title     string `json:"title"`
		Body      string `json:"body"`
		State     string `json:"state"`
		Comments  int    `json:"comments"`
		HTMLURL   string `json:"html_url"`
		CreatedAt string `json:"created_at"`
		UpdatedAt string `json:"updated_at"`
		User      struct {
			Login string `json:"login"`
		} `json:"user"`
	}
	if err := c.doJSON(ctx, http.MethodGet, fmt.Sprintf("%s/repos/%s/%s/issues/%d", api, target.Owner, target.Repo, number), origin, "Bearer", token, nil, headers, &raw); err != nil {
		return IssueDetail{}, err
	}
	return IssueDetail{
		Issue: Issue{
			Number:        raw.Number,
			Title:         raw.Title,
			Body:          raw.Body,
			State:         raw.State,
			Author:        raw.User.Login,
			CommentsCount: raw.Comments,
			URL:           raw.HTMLURL,
			CreatedAt:     raw.CreatedAt,
			UpdatedAt:     raw.UpdatedAt,
		},
	}, nil
}

func (c *Client) githubListReleases(ctx context.Context, target RepoTarget, token string) ([]Release, error) {
	api, origin := githubAPIBase(target)
	headers := map[string]string{"Accept": "application/vnd.github+json"}
	var raw []struct {
		ID          int64  `json:"id"`
		TagName     string `json:"tag_name"`
		Name        string `json:"name"`
		Body        string `json:"body"`
		Draft       bool   `json:"draft"`
		Prerelease  bool   `json:"prerelease"`
		PublishedAt string `json:"published_at"`
		HTMLURL     string `json:"html_url"`
		Author      struct {
			Login string `json:"login"`
		} `json:"author"`
	}
	if err := c.doJSON(ctx, http.MethodGet, fmt.Sprintf("%s/repos/%s/%s/releases?per_page=30", api, target.Owner, target.Repo), origin, "Bearer", token, nil, headers, &raw); err != nil {
		return nil, err
	}
	out := make([]Release, 0, len(raw))
	for _, r := range raw {
		out = append(out, Release{
			ID:          strconv.FormatInt(r.ID, 10),
			TagName:     r.TagName,
			Name:        r.Name,
			Body:        r.Body,
			Draft:       r.Draft,
			Prerelease:  r.Prerelease,
			Author:      r.Author.Login,
			PublishedAt: r.PublishedAt,
			URL:         r.HTMLURL,
		})
	}
	return out, nil
}

func (c *Client) githubListNotifications(ctx context.Context, target RepoTarget, token string, includeRead bool) ([]Notification, error) {
	api, origin := githubAPIBase(target)
	headers := map[string]string{"Accept": "application/vnd.github+json"}
	endpoint := fmt.Sprintf("%s/notifications?all=%v&per_page=50", api, includeRead)
	var raw []struct {
		ID        string `json:"id"`
		Reason    string `json:"reason"`
		Unread    bool   `json:"unread"`
		UpdatedAt string `json:"updated_at"`
		Subject   struct {
			Title string `json:"title"`
			Type  string `json:"type"`
			URL   string `json:"url"`
		} `json:"subject"`
		Repository struct {
			FullName string `json:"full_name"`
		} `json:"repository"`
	}
	if err := c.doJSON(ctx, http.MethodGet, endpoint, origin, "Bearer", token, nil, headers, &raw); err != nil {
		return nil, err
	}
	out := make([]Notification, 0, len(raw))
	for _, n := range raw {
		out = append(out, Notification{
			ID:           n.ID,
			Reason:       n.Reason,
			Title:        n.Subject.Title,
			Type:         n.Subject.Type,
			RepoFullName: n.Repository.FullName,
			Unread:       n.Unread,
			UpdatedAt:    n.UpdatedAt,
			URL:          n.Subject.URL,
		})
	}
	return out, nil
}

func (c *Client) githubMarkNotificationRead(ctx context.Context, target RepoTarget, token, id string) error {
	api, origin := githubAPIBase(target)
	headers := map[string]string{"Accept": "application/vnd.github+json"}
	return c.doJSON(ctx, http.MethodPatch, fmt.Sprintf("%s/notifications/threads/%s", api, url.PathEscape(id)), origin, "Bearer", token, nil, headers, nil)
}

// --- GitLab ---

func gitlabProjectPath(target RepoTarget) string {
	return url.PathEscape(target.Owner + "/" + target.Repo)
}

func (c *Client) gitlabListMRs(ctx context.Context, target RepoTarget, token, state string) ([]PullRequest, error) {
	if state == "" || state == "open" {
		state = "opened"
	}
	origin := NormalizeHostOrigin(target.BaseURL)
	endpoint := fmt.Sprintf("%s/api/v4/projects/%s/merge_requests?state=%s&per_page=50", origin, gitlabProjectPath(target), url.QueryEscape(state))
	var raw []struct {
		IID          int    `json:"iid"`
		Title        string `json:"title"`
		Description  string `json:"description"`
		State        string `json:"state"`
		Draft        bool   `json:"draft"`
		SourceBranch string `json:"source_branch"`
		TargetBranch string `json:"target_branch"`
		SHA          string `json:"sha"`
		WebURL       string `json:"web_url"`
		CreatedAt    string `json:"created_at"`
		UpdatedAt    string `json:"updated_at"`
		Author       struct {
			Username string `json:"username"`
		} `json:"author"`
		Labels []string `json:"labels"`
	}
	if err := c.doJSON(ctx, http.MethodGet, endpoint, origin, "PRIVATE-TOKEN", token, nil, nil, &raw); err != nil {
		return nil, err
	}
	out := make([]PullRequest, 0, len(raw))
	for _, r := range raw {
		st := r.State
		if st == "opened" {
			st = "open"
		}
		out = append(out, PullRequest{
			Number:       r.IID,
			Title:        r.Title,
			Body:         r.Description,
			State:        st,
			Draft:        r.Draft,
			Author:       r.Author.Username,
			SourceBranch: r.SourceBranch,
			TargetBranch: r.TargetBranch,
			HeadSHA:      r.SHA,
			URL:          r.WebURL,
			Labels:       r.Labels,
			CreatedAt:    r.CreatedAt,
			UpdatedAt:    r.UpdatedAt,
		})
	}
	return out, nil
}

func (c *Client) gitlabMRDetail(ctx context.Context, target RepoTarget, token string, number int) (PrDetail, error) {
	origin := NormalizeHostOrigin(target.BaseURL)
	var raw struct {
		IID          int    `json:"iid"`
		Title        string `json:"title"`
		Description  string `json:"description"`
		State        string `json:"state"`
		Draft        bool   `json:"draft"`
		SourceBranch string `json:"source_branch"`
		TargetBranch string `json:"target_branch"`
		SHA          string `json:"sha"`
		WebURL       string `json:"web_url"`
		CreatedAt    string `json:"created_at"`
		UpdatedAt    string `json:"updated_at"`
		Author       struct {
			Username string `json:"username"`
		} `json:"author"`
	}
	if err := c.doJSON(ctx, http.MethodGet, fmt.Sprintf("%s/api/v4/projects/%s/merge_requests/%d", origin, gitlabProjectPath(target), number), origin, "PRIVATE-TOKEN", token, nil, nil, &raw); err != nil {
		return PrDetail{}, err
	}
	st := raw.State
	if st == "opened" {
		st = "open"
	}
	return PrDetail{
		PR: PullRequest{
			Number:       raw.IID,
			Title:        raw.Title,
			Body:         raw.Description,
			State:        st,
			Draft:        raw.Draft,
			Author:       raw.Author.Username,
			SourceBranch: raw.SourceBranch,
			TargetBranch: raw.TargetBranch,
			HeadSHA:      raw.SHA,
			URL:          raw.WebURL,
			CreatedAt:    raw.CreatedAt,
			UpdatedAt:    raw.UpdatedAt,
		},
		Mergeable: true,
	}, nil
}

func (c *Client) gitlabCreateMR(ctx context.Context, target RepoTarget, token string, req CreatePrRequest) (PullRequest, error) {
	origin := NormalizeHostOrigin(target.BaseURL)
	payload := map[string]any{"title": req.Title, "description": req.Body, "source_branch": req.SourceBranch, "target_branch": req.TargetBranch}
	var res struct {
		IID    int    `json:"iid"`
		Title  string `json:"title"`
		WebURL string `json:"web_url"`
	}
	if err := c.doJSON(ctx, http.MethodPost, fmt.Sprintf("%s/api/v4/projects/%s/merge_requests", origin, gitlabProjectPath(target)), origin, "PRIVATE-TOKEN", token, payload, nil, &res); err != nil {
		return PullRequest{}, err
	}
	return PullRequest{Number: res.IID, Title: res.Title, State: "open", URL: res.WebURL, SourceBranch: req.SourceBranch, TargetBranch: req.TargetBranch}, nil
}

func (c *Client) gitlabAddMRComment(ctx context.Context, target RepoTarget, token string, number int, body string) error {
	origin := NormalizeHostOrigin(target.BaseURL)
	return c.doJSON(ctx, http.MethodPost, fmt.Sprintf("%s/api/v4/projects/%s/merge_requests/%d/notes", origin, gitlabProjectPath(target), number), origin, "PRIVATE-TOKEN", token, map[string]string{"body": body}, nil, nil)
}

func (c *Client) gitlabReviewMR(ctx context.Context, target RepoTarget, token string, number int, req PrReviewRequest) error {
	origin := NormalizeHostOrigin(target.BaseURL)
	if req.Event == "APPROVE" {
		return c.doJSON(ctx, http.MethodPost, fmt.Sprintf("%s/api/v4/projects/%s/merge_requests/%d/approve", origin, gitlabProjectPath(target), number), origin, "PRIVATE-TOKEN", token, nil, nil, nil)
	}
	return c.gitlabAddMRComment(ctx, target, token, number, req.Body)
}

func (c *Client) gitlabMergeMR(ctx context.Context, target RepoTarget, token string, number int, req PrMergeRequest) error {
	origin := NormalizeHostOrigin(target.BaseURL)
	payload := map[string]any{"squash": req.Method == "squash"}
	return c.doJSON(ctx, http.MethodPut, fmt.Sprintf("%s/api/v4/projects/%s/merge_requests/%d/merge", origin, gitlabProjectPath(target), number), origin, "PRIVATE-TOKEN", token, payload, nil, nil)
}

func (c *Client) gitlabListPipelines(ctx context.Context, target RepoTarget, token, branch string) ([]CIRun, error) {
	origin := NormalizeHostOrigin(target.BaseURL)
	endpoint := fmt.Sprintf("%s/api/v4/projects/%s/pipelines?per_page=30", origin, gitlabProjectPath(target))
	if branch != "" {
		endpoint += "&ref=" + url.QueryEscape(branch)
	}
	var raw []struct {
		ID        int64  `json:"id"`
		Ref       string `json:"ref"`
		SHA       string `json:"sha"`
		Status    string `json:"status"`
		WebURL    string `json:"web_url"`
		CreatedAt string `json:"created_at"`
		UpdatedAt string `json:"updated_at"`
	}
	if err := c.doJSON(ctx, http.MethodGet, endpoint, origin, "PRIVATE-TOKEN", token, nil, nil, &raw); err != nil {
		return nil, err
	}
	out := make([]CIRun, 0, len(raw))
	for _, r := range raw {
		out = append(out, CIRun{ID: strconv.FormatInt(r.ID, 10), Name: "Pipeline #" + strconv.FormatInt(r.ID, 10), Branch: r.Ref, HeadSHA: r.SHA, Status: r.Status, Conclusion: r.Status, URL: r.WebURL, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt})
	}
	return out, nil
}

func (c *Client) gitlabPipelineJobs(ctx context.Context, target RepoTarget, token, runID string) ([]CIJob, error) {
	origin := NormalizeHostOrigin(target.BaseURL)
	var raw []struct {
		ID     int64  `json:"id"`
		Name   string `json:"name"`
		Status string `json:"status"`
		WebURL string `json:"web_url"`
	}
	if err := c.doJSON(ctx, http.MethodGet, fmt.Sprintf("%s/api/v4/projects/%s/pipelines/%s/jobs?per_page=100", origin, gitlabProjectPath(target), url.PathEscape(runID)), origin, "PRIVATE-TOKEN", token, nil, nil, &raw); err != nil {
		return nil, err
	}
	out := make([]CIJob, 0, len(raw))
	for _, j := range raw {
		out = append(out, CIJob{ID: strconv.FormatInt(j.ID, 10), Name: j.Name, Status: j.Status, Conclusion: j.Status, URL: j.WebURL})
	}
	return out, nil
}

func (c *Client) gitlabJobTrace(ctx context.Context, target RepoTarget, token, jobID string) (string, error) {
	origin := NormalizeHostOrigin(target.BaseURL)
	return c.doText(ctx, fmt.Sprintf("%s/api/v4/projects/%s/jobs/%s/trace", origin, gitlabProjectPath(target), url.PathEscape(jobID)), origin, "PRIVATE-TOKEN", token)
}

func (c *Client) gitlabRetryPipeline(ctx context.Context, target RepoTarget, token, runID string) error {
	origin := NormalizeHostOrigin(target.BaseURL)
	return c.doJSON(ctx, http.MethodPost, fmt.Sprintf("%s/api/v4/projects/%s/pipelines/%s/retry", origin, gitlabProjectPath(target), url.PathEscape(runID)), origin, "PRIVATE-TOKEN", token, nil, nil, nil)
}

func (c *Client) gitlabCommitStatus(ctx context.Context, target RepoTarget, token, sha string) (string, error) {
	origin := NormalizeHostOrigin(target.BaseURL)
	var raw []struct {
		Status string `json:"status"`
	}
	if err := c.doJSON(ctx, http.MethodGet, fmt.Sprintf("%s/api/v4/projects/%s/repository/commits/%s/statuses", origin, gitlabProjectPath(target), url.PathEscape(sha)), origin, "PRIVATE-TOKEN", token, nil, nil, &raw); err != nil {
		return "", err
	}
	if len(raw) == 0 {
		return "", nil
	}
	return raw[0].Status, nil
}

// --- Forgejo / Gitea ---

func (c *Client) forgejoListPRs(ctx context.Context, target RepoTarget, token, state string) ([]PullRequest, error) {
	if state == "" {
		state = "open"
	}
	origin := NormalizeHostOrigin(target.BaseURL)
	var raw []struct {
		Number    int    `json:"number"`
		Title     string `json:"title"`
		Body      string `json:"body"`
		State     string `json:"state"`
		Merged    bool   `json:"merged"`
		HTMLURL   string `json:"html_url"`
		CreatedAt string `json:"created_at"`
		UpdatedAt string `json:"updated_at"`
		User      struct {
			Login string `json:"login"`
		} `json:"user"`
		Head struct {
			Ref string `json:"ref"`
			SHA string `json:"sha"`
		} `json:"head"`
		Base struct {
			Ref string `json:"ref"`
			SHA string `json:"sha"`
		} `json:"base"`
	}
	if err := c.doJSON(ctx, http.MethodGet, fmt.Sprintf("%s/api/v1/repos/%s/%s/pulls?state=%s&limit=50", origin, target.Owner, target.Repo, url.QueryEscape(state)), origin, "token", token, nil, nil, &raw); err != nil {
		return nil, err
	}
	out := make([]PullRequest, 0, len(raw))
	for _, r := range raw {
		st := r.State
		if r.Merged {
			st = "merged"
		}
		out = append(out, PullRequest{Number: r.Number, Title: r.Title, Body: r.Body, State: st, Author: r.User.Login, SourceBranch: r.Head.Ref, TargetBranch: r.Base.Ref, HeadSHA: r.Head.SHA, BaseSHA: r.Base.SHA, URL: r.HTMLURL, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt})
	}
	return out, nil
}

func (c *Client) forgejoPRDetail(ctx context.Context, target RepoTarget, token string, number int) (PrDetail, error) {
	origin := NormalizeHostOrigin(target.BaseURL)
	var raw struct {
		Number    int    `json:"number"`
		Title     string `json:"title"`
		Body      string `json:"body"`
		State     string `json:"state"`
		Merged    bool   `json:"merged"`
		Mergeable bool   `json:"mergeable"`
		HTMLURL   string `json:"html_url"`
		User      struct {
			Login string `json:"login"`
		} `json:"user"`
		Head struct {
			Ref string `json:"ref"`
			SHA string `json:"sha"`
		} `json:"head"`
		Base struct {
			Ref string `json:"ref"`
			SHA string `json:"sha"`
		} `json:"base"`
	}
	if err := c.doJSON(ctx, http.MethodGet, fmt.Sprintf("%s/api/v1/repos/%s/%s/pulls/%d", origin, target.Owner, target.Repo, number), origin, "token", token, nil, nil, &raw); err != nil {
		return PrDetail{}, err
	}
	st := raw.State
	if raw.Merged {
		st = "merged"
	}
	return PrDetail{PR: PullRequest{Number: raw.Number, Title: raw.Title, Body: raw.Body, State: st, Author: raw.User.Login, SourceBranch: raw.Head.Ref, TargetBranch: raw.Base.Ref, HeadSHA: raw.Head.SHA, BaseSHA: raw.Base.SHA, URL: raw.HTMLURL}, Mergeable: raw.Mergeable}, nil
}

func (c *Client) forgejoCreatePR(ctx context.Context, target RepoTarget, token string, req CreatePrRequest) (PullRequest, error) {
	origin := NormalizeHostOrigin(target.BaseURL)
	payload := map[string]any{"title": req.Title, "body": req.Body, "head": req.SourceBranch, "base": req.TargetBranch}
	var res struct {
		Number  int    `json:"number"`
		Title   string `json:"title"`
		HTMLURL string `json:"html_url"`
	}
	if err := c.doJSON(ctx, http.MethodPost, fmt.Sprintf("%s/api/v1/repos/%s/%s/pulls", origin, target.Owner, target.Repo), origin, "token", token, payload, nil, &res); err != nil {
		return PullRequest{}, err
	}
	return PullRequest{Number: res.Number, Title: res.Title, State: "open", URL: res.HTMLURL, SourceBranch: req.SourceBranch, TargetBranch: req.TargetBranch}, nil
}

func (c *Client) forgejoAddComment(ctx context.Context, target RepoTarget, token string, number int, body string) error {
	origin := NormalizeHostOrigin(target.BaseURL)
	return c.doJSON(ctx, http.MethodPost, fmt.Sprintf("%s/api/v1/repos/%s/%s/issues/%d/comments", origin, target.Owner, target.Repo, number), origin, "token", token, map[string]string{"body": body}, nil, nil)
}

func (c *Client) forgejoSubmitReview(ctx context.Context, target RepoTarget, token string, number int, req PrReviewRequest) error {
	origin := NormalizeHostOrigin(target.BaseURL)
	return c.doJSON(ctx, http.MethodPost, fmt.Sprintf("%s/api/v1/repos/%s/%s/pulls/%d/reviews", origin, target.Owner, target.Repo, number), origin, "token", token, map[string]string{"event": req.Event, "body": req.Body}, nil, nil)
}

func (c *Client) forgejoMergePR(ctx context.Context, target RepoTarget, token string, number int, req PrMergeRequest) error {
	origin := NormalizeHostOrigin(target.BaseURL)
	method := req.Method
	if method == "" {
		method = "merge"
	}
	return c.doJSON(ctx, http.MethodPost, fmt.Sprintf("%s/api/v1/repos/%s/%s/pulls/%d/merge", origin, target.Owner, target.Repo, number), origin, "token", token, map[string]any{"Do": method}, nil, nil)
}

func (c *Client) forgejoListCIRuns(ctx context.Context, target RepoTarget, token, branch string) ([]CIRun, error) {
	origin := NormalizeHostOrigin(target.BaseURL)
	var raw struct {
		WorkflowRuns []struct {
			ID         int64  `json:"id"`
			Name       string `json:"name"`
			HeadBranch string `json:"head_branch"`
			HeadSHA    string `json:"head_sha"`
			Status     string `json:"status"`
			Conclusion string `json:"conclusion"`
			HTMLURL    string `json:"html_url"`
		} `json:"workflow_runs"`
	}
	if err := c.doJSON(ctx, http.MethodGet, fmt.Sprintf("%s/api/v1/repos/%s/%s/actions/runs?limit=30", origin, target.Owner, target.Repo), origin, "token", token, nil, nil, &raw); err != nil {
		return nil, err
	}
	var out []CIRun
	for _, r := range raw.WorkflowRuns {
		if branch != "" && r.HeadBranch != branch {
			continue
		}
		out = append(out, CIRun{ID: strconv.FormatInt(r.ID, 10), Name: r.Name, Branch: r.HeadBranch, HeadSHA: r.HeadSHA, Status: r.Status, Conclusion: r.Conclusion, URL: r.HTMLURL})
	}
	return out, nil
}

func (c *Client) forgejoListIssues(ctx context.Context, target RepoTarget, token, state string) ([]Issue, error) {
	if state == "" {
		state = "open"
	}
	origin := NormalizeHostOrigin(target.BaseURL)
	var raw []struct {
		Number   int    `json:"number"`
		Title    string `json:"title"`
		Body     string `json:"body"`
		State    string `json:"state"`
		Comments int    `json:"comments"`
		HTMLURL  string `json:"html_url"`
		User     struct {
			Login string `json:"login"`
		} `json:"user"`
	}
	if err := c.doJSON(ctx, http.MethodGet, fmt.Sprintf("%s/api/v1/repos/%s/%s/issues?type=issues&state=%s&limit=50", origin, target.Owner, target.Repo, url.QueryEscape(state)), origin, "token", token, nil, nil, &raw); err != nil {
		return nil, err
	}
	out := make([]Issue, 0, len(raw))
	for _, r := range raw {
		out = append(out, Issue{Number: r.Number, Title: r.Title, Body: r.Body, State: r.State, Author: r.User.Login, CommentsCount: r.Comments, URL: r.HTMLURL})
	}
	return out, nil
}

func (c *Client) forgejoIssueDetail(ctx context.Context, target RepoTarget, token string, number int) (IssueDetail, error) {
	origin := NormalizeHostOrigin(target.BaseURL)
	var raw struct {
		Number   int    `json:"number"`
		Title    string `json:"title"`
		Body     string `json:"body"`
		State    string `json:"state"`
		Comments int    `json:"comments"`
		HTMLURL  string `json:"html_url"`
		User     struct {
			Login string `json:"login"`
		} `json:"user"`
	}
	if err := c.doJSON(ctx, http.MethodGet, fmt.Sprintf("%s/api/v1/repos/%s/%s/issues/%d", origin, target.Owner, target.Repo, number), origin, "token", token, nil, nil, &raw); err != nil {
		return IssueDetail{}, err
	}
	return IssueDetail{Issue: Issue{Number: raw.Number, Title: raw.Title, Body: raw.Body, State: raw.State, Author: raw.User.Login, CommentsCount: raw.Comments, URL: raw.HTMLURL}}, nil
}

func (c *Client) forgejoListReleases(ctx context.Context, target RepoTarget, token string) ([]Release, error) {
	origin := NormalizeHostOrigin(target.BaseURL)
	var raw []struct {
		ID          int64  `json:"id"`
		TagName     string `json:"tag_name"`
		Name        string `json:"name"`
		Body        string `json:"body"`
		Draft       bool   `json:"draft"`
		Prerelease  bool   `json:"prerelease"`
		PublishedAt string `json:"published_at"`
		HTMLURL     string `json:"html_url"`
	}
	if err := c.doJSON(ctx, http.MethodGet, fmt.Sprintf("%s/api/v1/repos/%s/%s/releases?limit=30", origin, target.Owner, target.Repo), origin, "token", token, nil, nil, &raw); err != nil {
		return nil, err
	}
	out := make([]Release, 0, len(raw))
	for _, r := range raw {
		out = append(out, Release{ID: strconv.FormatInt(r.ID, 10), TagName: r.TagName, Name: r.Name, Body: r.Body, Draft: r.Draft, Prerelease: r.Prerelease, PublishedAt: r.PublishedAt, URL: r.HTMLURL})
	}
	return out, nil
}

func (c *Client) forgejoListNotifications(ctx context.Context, target RepoTarget, token string, includeRead bool) ([]Notification, error) {
	origin := NormalizeHostOrigin(target.BaseURL)
	var raw []struct {
		ID        int64  `json:"id"`
		Unread    bool   `json:"unread"`
		UpdatedAt string `json:"updated_at"`
		Subject   struct {
			Title string `json:"title"`
			Type  string `json:"type"`
			URL   string `json:"html_url"`
		} `json:"subject"`
		Repository struct {
			FullName string `json:"full_name"`
		} `json:"repository"`
	}
	if err := c.doJSON(ctx, http.MethodGet, fmt.Sprintf("%s/api/v1/notifications?all=%v&limit=50", origin, includeRead), origin, "token", token, nil, nil, &raw); err != nil {
		return nil, err
	}
	out := make([]Notification, 0, len(raw))
	for _, n := range raw {
		out = append(out, Notification{ID: strconv.FormatInt(n.ID, 10), Title: n.Subject.Title, Type: n.Subject.Type, RepoFullName: n.Repository.FullName, Unread: n.Unread, UpdatedAt: n.UpdatedAt, URL: n.Subject.URL})
	}
	return out, nil
}

func (c *Client) forgejoMarkNotificationRead(ctx context.Context, target RepoTarget, token, id string) error {
	origin := NormalizeHostOrigin(target.BaseURL)
	return c.doJSON(ctx, http.MethodPatch, fmt.Sprintf("%s/api/v1/notifications/threads/%s", origin, url.PathEscape(id)), origin, "token", token, nil, nil, nil)
}

// --- Bitbucket Data Center & Cloud ---

func (c *Client) bbsListPRs(ctx context.Context, target RepoTarget, token, state string) ([]PullRequest, error) {
	if state == "" {
		state = "OPEN"
	}
	origin := NormalizeHostOrigin(target.BaseURL)
	var raw struct {
		Values []struct {
			ID          int    `json:"id"`
			Title       string `json:"title"`
			Description string `json:"description"`
			State       string `json:"state"`
			Author      struct {
				User struct {
					Name string `json:"name"`
				} `json:"user"`
			} `json:"author"`
			FromRef struct {
				DisplayID    string `json:"displayId"`
				LatestCommit string `json:"latestCommit"`
			} `json:"fromRef"`
			ToRef struct {
				DisplayID string `json:"displayId"`
			} `json:"toRef"`
		} `json:"values"`
	}
	if err := c.doJSON(ctx, http.MethodGet, fmt.Sprintf("%s/rest/api/1.0/projects/%s/repos/%s/pull-requests?state=%s&limit=50", origin, target.Project, target.Repo, url.QueryEscape(strings.ToUpper(state))), origin, "Bearer", token, nil, nil, &raw); err != nil {
		return nil, err
	}
	out := make([]PullRequest, 0, len(raw.Values))
	for _, r := range raw.Values {
		out = append(out, PullRequest{Number: r.ID, Title: r.Title, Body: r.Description, State: strings.ToLower(r.State), Author: r.Author.User.Name, SourceBranch: r.FromRef.DisplayID, TargetBranch: r.ToRef.DisplayID, HeadSHA: r.FromRef.LatestCommit})
	}
	return out, nil
}

func (c *Client) bbsPRDetail(ctx context.Context, target RepoTarget, token string, number int) (PrDetail, error) {
	origin := NormalizeHostOrigin(target.BaseURL)
	var raw struct {
		ID          int    `json:"id"`
		Title       string `json:"title"`
		Description string `json:"description"`
		State       string `json:"state"`
		FromRef     struct {
			DisplayID    string `json:"displayId"`
			LatestCommit string `json:"latestCommit"`
		} `json:"fromRef"`
		ToRef struct {
			DisplayID string `json:"displayId"`
		} `json:"toRef"`
	}
	if err := c.doJSON(ctx, http.MethodGet, fmt.Sprintf("%s/rest/api/1.0/projects/%s/repos/%s/pull-requests/%d", origin, target.Project, target.Repo, number), origin, "Bearer", token, nil, nil, &raw); err != nil {
		return PrDetail{}, err
	}
	return PrDetail{PR: PullRequest{Number: raw.ID, Title: raw.Title, Body: raw.Description, State: strings.ToLower(raw.State), SourceBranch: raw.FromRef.DisplayID, TargetBranch: raw.ToRef.DisplayID, HeadSHA: raw.FromRef.LatestCommit}, Mergeable: true}, nil
}

func (c *Client) bbsCreatePR(ctx context.Context, target RepoTarget, token string, req CreatePrRequest) (PullRequest, error) {
	origin := NormalizeHostOrigin(target.BaseURL)
	payload := map[string]any{
		"title":       req.Title,
		"description": req.Body,
		"fromRef":     map[string]string{"id": "refs/heads/" + req.SourceBranch},
		"toRef":       map[string]string{"id": "refs/heads/" + req.TargetBranch},
	}
	var res struct {
		ID    int    `json:"id"`
		Title string `json:"title"`
	}
	if err := c.doJSON(ctx, http.MethodPost, fmt.Sprintf("%s/rest/api/1.0/projects/%s/repos/%s/pull-requests", origin, target.Project, target.Repo), origin, "Bearer", token, payload, nil, &res); err != nil {
		return PullRequest{}, err
	}
	return PullRequest{Number: res.ID, Title: res.Title, State: "open", SourceBranch: req.SourceBranch, TargetBranch: req.TargetBranch}, nil
}

func (c *Client) bbsAddComment(ctx context.Context, target RepoTarget, token string, number int, body string) error {
	origin := NormalizeHostOrigin(target.BaseURL)
	return c.doJSON(ctx, http.MethodPost, fmt.Sprintf("%s/rest/api/1.0/projects/%s/repos/%s/pull-requests/%d/comments", origin, target.Project, target.Repo, number), origin, "Bearer", token, map[string]string{"text": body}, nil, nil)
}

func (c *Client) bbsReviewPR(ctx context.Context, target RepoTarget, token string, number int, req PrReviewRequest) error {
	origin := NormalizeHostOrigin(target.BaseURL)
	if req.Event == "APPROVE" {
		return c.doJSON(ctx, http.MethodPost, fmt.Sprintf("%s/rest/api/1.0/projects/%s/repos/%s/pull-requests/%d/approve", origin, target.Project, target.Repo, number), origin, "Bearer", token, nil, nil, nil)
	}
	return c.bbsAddComment(ctx, target, token, number, req.Body)
}

func (c *Client) bbsMergePR(ctx context.Context, target RepoTarget, token string, number int, req PrMergeRequest) error {
	origin := NormalizeHostOrigin(target.BaseURL)
	return c.doJSON(ctx, http.MethodPost, fmt.Sprintf("%s/rest/api/1.0/projects/%s/repos/%s/pull-requests/%d/merge", origin, target.Project, target.Repo, number), origin, "Bearer", token, map[string]any{"version": 0}, nil, nil)
}

func (c *Client) bbsCommitStatus(ctx context.Context, target RepoTarget, token, sha string) (string, error) {
	origin := NormalizeHostOrigin(target.BaseURL)
	var raw struct {
		Values []struct {
			State string `json:"state"`
		} `json:"values"`
	}
	if err := c.doJSON(ctx, http.MethodGet, fmt.Sprintf("%s/rest/build-status/1.0/commits/%s", origin, url.PathEscape(sha)), origin, "Bearer", token, nil, nil, &raw); err != nil {
		return "", err
	}
	if len(raw.Values) == 0 {
		return "", nil
	}
	return strings.ToLower(raw.Values[0].State), nil
}

func (c *Client) bitbucketCloudListPRs(ctx context.Context, target RepoTarget, token, state string) ([]PullRequest, error) {
	if state == "" {
		state = "OPEN"
	}
	apiOrigin := "https://api.bitbucket.org"
	var raw struct {
		Values []struct {
			ID    int    `json:"id"`
			Title string `json:"title"`
			State string `json:"state"`
			Links struct {
				HTML struct {
					Href string `json:"href"`
				} `json:"html"`
			} `json:"links"`
		} `json:"values"`
	}
	if err := c.doJSON(ctx, http.MethodGet, fmt.Sprintf("%s/2.0/repositories/%s/%s/pullrequests?state=%s", apiOrigin, target.Owner, target.Repo, url.QueryEscape(strings.ToUpper(state))), apiOrigin, "Bearer", token, nil, nil, &raw); err != nil {
		return nil, err
	}
	out := make([]PullRequest, 0, len(raw.Values))
	for _, r := range raw.Values {
		out = append(out, PullRequest{Number: r.ID, Title: r.Title, State: strings.ToLower(r.State), URL: r.Links.HTML.Href})
	}
	return out, nil
}

// --- Azure DevOps ---

func (c *Client) azureListPRs(ctx context.Context, target RepoTarget, token, state string) ([]PullRequest, error) {
	if state == "" || state == "open" {
		state = "active"
	}
	origin := NormalizeHostOrigin(target.BaseURL)
	var raw struct {
		Value []struct {
			PullRequestID int    `json:"pullRequestId"`
			Title         string `json:"title"`
			Description   string `json:"description"`
			Status        string `json:"status"`
			IsDraft       bool   `json:"isDraft"`
			SourceRefName string `json:"sourceRefName"`
			TargetRefName string `json:"targetRefName"`
			CreatedBy     struct {
				DisplayName string `json:"displayName"`
			} `json:"createdBy"`
		} `json:"value"`
	}
	endpoint := fmt.Sprintf("%s/%s/%s/_apis/git/repositories/%s/pullrequests?searchCriteria.status=%s&api-version=7.1", origin, target.Owner, target.Project, target.Repo, url.QueryEscape(state))
	if err := c.doJSON(ctx, http.MethodGet, endpoint, origin, "Bearer", token, nil, nil, &raw); err != nil {
		return nil, err
	}
	out := make([]PullRequest, 0, len(raw.Value))
	for _, r := range raw.Value {
		st := r.Status
		if st == "active" {
			st = "open"
		}
		out = append(out, PullRequest{
			Number:       r.PullRequestID,
			Title:        r.Title,
			Body:         r.Description,
			State:        st,
			Draft:        r.IsDraft,
			Author:       r.CreatedBy.DisplayName,
			SourceBranch: strings.TrimPrefix(r.SourceRefName, "refs/heads/"),
			TargetBranch: strings.TrimPrefix(r.TargetRefName, "refs/heads/"),
		})
	}
	return out, nil
}

func (c *Client) azurePRDetail(ctx context.Context, target RepoTarget, token string, number int) (PrDetail, error) {
	origin := NormalizeHostOrigin(target.BaseURL)
	var raw struct {
		PullRequestID int    `json:"pullRequestId"`
		Title         string `json:"title"`
		Description   string `json:"description"`
		Status        string `json:"status"`
		IsDraft       bool   `json:"isDraft"`
		SourceRefName string `json:"sourceRefName"`
		TargetRefName string `json:"targetRefName"`
	}
	if err := c.doJSON(ctx, http.MethodGet, fmt.Sprintf("%s/%s/%s/_apis/git/repositories/%s/pullrequests/%d?api-version=7.1", origin, target.Owner, target.Project, target.Repo, number), origin, "Bearer", token, nil, nil, &raw); err != nil {
		return PrDetail{}, err
	}
	return PrDetail{PR: PullRequest{Number: raw.PullRequestID, Title: raw.Title, Body: raw.Description, State: raw.Status, Draft: raw.IsDraft, SourceBranch: strings.TrimPrefix(raw.SourceRefName, "refs/heads/"), TargetBranch: strings.TrimPrefix(raw.TargetRefName, "refs/heads/")}, Mergeable: true}, nil
}

func (c *Client) azureCreatePR(ctx context.Context, target RepoTarget, token string, req CreatePrRequest) (PullRequest, error) {
	origin := NormalizeHostOrigin(target.BaseURL)
	payload := map[string]any{"title": req.Title, "description": req.Body, "sourceRefName": "refs/heads/" + req.SourceBranch, "targetRefName": "refs/heads/" + req.TargetBranch, "isDraft": req.Draft}
	var res struct {
		PullRequestID int    `json:"pullRequestId"`
		Title         string `json:"title"`
	}
	if err := c.doJSON(ctx, http.MethodPost, fmt.Sprintf("%s/%s/%s/_apis/git/repositories/%s/pullrequests?api-version=7.1", origin, target.Owner, target.Project, target.Repo), origin, "Bearer", token, payload, nil, &res); err != nil {
		return PullRequest{}, err
	}
	return PullRequest{Number: res.PullRequestID, Title: res.Title, State: "open", SourceBranch: req.SourceBranch, TargetBranch: req.TargetBranch}, nil
}

func (c *Client) azureAddComment(ctx context.Context, target RepoTarget, token string, number int, body string) error {
	origin := NormalizeHostOrigin(target.BaseURL)
	payload := map[string]any{"comments": []map[string]any{{"content": body, "commentType": 1}}, "status": 1}
	return c.doJSON(ctx, http.MethodPost, fmt.Sprintf("%s/%s/%s/_apis/git/repositories/%s/pullrequests/%d/threads?api-version=7.1", origin, target.Owner, target.Project, target.Repo, number), origin, "Bearer", token, payload, nil, nil)
}

func (c *Client) azureReviewPR(ctx context.Context, target RepoTarget, token string, number int, req PrReviewRequest) error {
	return c.azureAddComment(ctx, target, token, number, req.Body)
}

func (c *Client) azureMergePR(ctx context.Context, target RepoTarget, token string, number int, req PrMergeRequest) error {
	origin := NormalizeHostOrigin(target.BaseURL)
	payload := map[string]any{"status": "completed", "completionOptions": map[string]any{"squashMerge": req.Method == "squash"}}
	return c.doJSON(ctx, http.MethodPatch, fmt.Sprintf("%s/%s/%s/_apis/git/repositories/%s/pullrequests/%d?api-version=7.1", origin, target.Owner, target.Project, target.Repo, number), origin, "Bearer", token, payload, nil, nil)
}

func (c *Client) azureListBuilds(ctx context.Context, target RepoTarget, token, branch string) ([]CIRun, error) {
	origin := NormalizeHostOrigin(target.BaseURL)
	endpoint := fmt.Sprintf("%s/%s/%s/_apis/build/builds?api-version=7.1", origin, target.Owner, target.Project)
	if branch != "" {
		endpoint += "&branchName=" + url.QueryEscape("refs/heads/"+branch)
	}
	var raw struct {
		Value []struct {
			ID           int    `json:"id"`
			BuildNumber  string `json:"buildNumber"`
			SourceBranch string `json:"sourceBranch"`
			Status       string `json:"status"`
			Result       string `json:"result"`
		} `json:"value"`
	}
	if err := c.doJSON(ctx, http.MethodGet, endpoint, origin, "Bearer", token, nil, nil, &raw); err != nil {
		return nil, err
	}
	out := make([]CIRun, 0, len(raw.Value))
	for _, b := range raw.Value {
		out = append(out, CIRun{ID: strconv.Itoa(b.ID), Name: b.BuildNumber, Branch: strings.TrimPrefix(b.SourceBranch, "refs/heads/"), Status: b.Status, Conclusion: b.Result})
	}
	return out, nil
}
