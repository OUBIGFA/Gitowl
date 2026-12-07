package hosting

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

var ErrUnsupportedProvider = errors.New("unsupported hosting provider for this action")

// TokenResolver resolves an access token for an exact normalized host origin
// (e.g. "https://github.com"). Returning ("", nil) runs unauthenticated where
// the host permits it.
type TokenResolver func(ctx context.Context, hostOrigin string) (token string, login string, err error)

// Client talks to GitHub/GHES, GitLab, Forgejo, Bitbucket and Azure DevOps
// using the application's shared HTTP client (respecting system proxy & cancel).
type Client struct {
	HTTP    *http.Client
	Resolve TokenResolver
}

func (c *Client) httpClient() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return http.DefaultClient
}

// doJSON executes a host-bound JSON HTTP request. A resolved token is only ever
// attached when the destination request's origin matches expectedOrigin —
// preventing cross-host credential leakage even on misconfigured URLs.
func (c *Client) doJSON(ctx context.Context, method, rawURL, expectedOrigin, authScheme, token string, reqBody any, extraHeaders map[string]string, out any) error {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return err
	}
	reqOrigin := strings.ToLower(parsed.Scheme) + "://" + strings.ToLower(parsed.Host)
	if expectedOrigin != "" && !strings.EqualFold(reqOrigin, expectedOrigin) {
		return fmt.Errorf("refused cross-host request to %s (expected %s)", reqOrigin, expectedOrigin)
	}
	var bodyReader io.Reader
	if reqBody != nil {
		data, err := json.Marshal(reqBody)
		if err != nil {
			return err
		}
		bodyReader = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, rawURL, bodyReader)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "Gitowl")
	req.Header.Set("Accept", "application/json")
	if reqBody != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" && authScheme != "" {
		if authScheme == "PRIVATE-TOKEN" {
			req.Header.Set("PRIVATE-TOKEN", token)
		} else {
			req.Header.Set("Authorization", authScheme+" "+token)
		}
	}
	for k, v := range extraHeaders {
		req.Header.Set(k, v)
	}
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg := strings.TrimSpace(string(data))
		if len(msg) > 400 {
			msg = msg[:400]
		}
		return fmt.Errorf("HTTP %d from %s: %s", resp.StatusCode, parsed.Host, msg)
	}
	if out != nil && len(bytes.TrimSpace(data)) > 0 {
		return json.Unmarshal(data, out)
	}
	return nil
}

func (c *Client) doText(ctx context.Context, rawURL, expectedOrigin, authScheme, token string) (string, error) {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return "", err
	}
	reqOrigin := strings.ToLower(parsed.Scheme) + "://" + strings.ToLower(parsed.Host)
	if expectedOrigin != "" && !strings.EqualFold(reqOrigin, expectedOrigin) {
		return "", fmt.Errorf("refused cross-host request to %s", reqOrigin)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Gitowl")
	if token != "" && authScheme != "" {
		if authScheme == "PRIVATE-TOKEN" {
			req.Header.Set("PRIVATE-TOKEN", token)
		} else {
			req.Header.Set("Authorization", authScheme+" "+token)
		}
	}
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return "", err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("HTTP %d from %s", resp.StatusCode, parsed.Host)
	}
	return string(data), nil
}

func (c *Client) tokenFor(ctx context.Context, target RepoTarget) (string, string, error) {
	if c.Resolve == nil {
		return "", "", nil
	}
	return c.Resolve(ctx, NormalizeHostOrigin(target.BaseURL))
}

func (c *Client) ListPullRequests(ctx context.Context, target RepoTarget, state string) ([]PullRequest, error) {
	token, login, err := c.tokenFor(ctx, target)
	if err != nil {
		return nil, err
	}
	var prs []PullRequest
	switch target.Kind {
	case ProviderGitHub:
		prs, err = c.githubListPRs(ctx, target, token, state)
	case ProviderGitLab:
		prs, err = c.gitlabListMRs(ctx, target, token, state)
	case ProviderForgejo:
		prs, err = c.forgejoListPRs(ctx, target, token, state)
	case ProviderBitbucketServer:
		prs, err = c.bbsListPRs(ctx, target, token, state)
	case ProviderBitbucket:
		prs, err = c.bitbucketCloudListPRs(ctx, target, token, state)
	case ProviderAzureDevOps:
		prs, err = c.azureListPRs(ctx, target, token, state)
	default:
		return nil, ErrUnsupportedProvider
	}
	if err != nil {
		return nil, err
	}
	if login != "" {
		for i := range prs {
			if strings.EqualFold(prs[i].Author, login) {
				prs[i].IsMine = true
			}
			for _, rv := range prs[i].RequestedReviewers {
				if strings.EqualFold(rv, login) {
					prs[i].AwaitingMyReview = true
					break
				}
			}
		}
	}
	return prs, nil
}

func (c *Client) GetPullRequestDetail(ctx context.Context, target RepoTarget, number int) (PrDetail, error) {
	token, _, err := c.tokenFor(ctx, target)
	if err != nil {
		return PrDetail{}, err
	}
	switch target.Kind {
	case ProviderGitHub:
		return c.githubPRDetail(ctx, target, token, number)
	case ProviderGitLab:
		return c.gitlabMRDetail(ctx, target, token, number)
	case ProviderForgejo:
		return c.forgejoPRDetail(ctx, target, token, number)
	case ProviderBitbucketServer:
		return c.bbsPRDetail(ctx, target, token, number)
	case ProviderAzureDevOps:
		return c.azurePRDetail(ctx, target, token, number)
	default:
		return PrDetail{}, ErrUnsupportedProvider
	}
}

func (c *Client) CreatePullRequest(ctx context.Context, target RepoTarget, req CreatePrRequest) (PullRequest, error) {
	token, _, err := c.tokenFor(ctx, target)
	if err != nil {
		return PullRequest{}, err
	}
	switch target.Kind {
	case ProviderGitHub:
		return c.githubCreatePR(ctx, target, token, req)
	case ProviderGitLab:
		return c.gitlabCreateMR(ctx, target, token, req)
	case ProviderForgejo:
		return c.forgejoCreatePR(ctx, target, token, req)
	case ProviderBitbucketServer:
		return c.bbsCreatePR(ctx, target, token, req)
	case ProviderAzureDevOps:
		return c.azureCreatePR(ctx, target, token, req)
	default:
		return PullRequest{}, ErrUnsupportedProvider
	}
}

func (c *Client) AddPullRequestComment(ctx context.Context, target RepoTarget, number int, body string) error {
	token, _, err := c.tokenFor(ctx, target)
	if err != nil {
		return err
	}
	switch target.Kind {
	case ProviderGitHub:
		return c.githubAddComment(ctx, target, token, number, body)
	case ProviderGitLab:
		return c.gitlabAddMRComment(ctx, target, token, number, body)
	case ProviderForgejo:
		return c.forgejoAddComment(ctx, target, token, number, body)
	case ProviderBitbucketServer:
		return c.bbsAddComment(ctx, target, token, number, body)
	case ProviderAzureDevOps:
		return c.azureAddComment(ctx, target, token, number, body)
	default:
		return ErrUnsupportedProvider
	}
}

func (c *Client) AddPullRequestLineComment(ctx context.Context, target RepoTarget, number int, req PrLineCommentRequest) error {
	token, _, err := c.tokenFor(ctx, target)
	if err != nil {
		return err
	}
	switch target.Kind {
	case ProviderGitHub:
		return c.githubAddLineComment(ctx, target, token, number, req)
	case ProviderGitLab:
		return c.gitlabAddMRComment(ctx, target, token, number, fmt.Sprintf("`%s:%d`\n\n%s", req.Path, req.Line, req.Body))
	case ProviderForgejo:
		return c.forgejoAddComment(ctx, target, token, number, fmt.Sprintf("`%s:%d`\n\n%s", req.Path, req.Line, req.Body))
	default:
		return ErrUnsupportedProvider
	}
}

func (c *Client) SubmitPullRequestReview(ctx context.Context, target RepoTarget, number int, req PrReviewRequest) error {
	token, _, err := c.tokenFor(ctx, target)
	if err != nil {
		return err
	}
	switch target.Kind {
	case ProviderGitHub:
		return c.githubSubmitReview(ctx, target, token, number, req)
	case ProviderGitLab:
		return c.gitlabReviewMR(ctx, target, token, number, req)
	case ProviderForgejo:
		return c.forgejoSubmitReview(ctx, target, token, number, req)
	case ProviderBitbucketServer:
		return c.bbsReviewPR(ctx, target, token, number, req)
	case ProviderAzureDevOps:
		return c.azureReviewPR(ctx, target, token, number, req)
	default:
		return ErrUnsupportedProvider
	}
}

func (c *Client) MergePullRequest(ctx context.Context, target RepoTarget, number int, req PrMergeRequest) error {
	token, _, err := c.tokenFor(ctx, target)
	if err != nil {
		return err
	}
	switch target.Kind {
	case ProviderGitHub:
		return c.githubMergePR(ctx, target, token, number, req)
	case ProviderGitLab:
		return c.gitlabMergeMR(ctx, target, token, number, req)
	case ProviderForgejo:
		return c.forgejoMergePR(ctx, target, token, number, req)
	case ProviderBitbucketServer:
		return c.bbsMergePR(ctx, target, token, number, req)
	case ProviderAzureDevOps:
		return c.azureMergePR(ctx, target, token, number, req)
	default:
		return ErrUnsupportedProvider
	}
}

func (c *Client) ListCIRuns(ctx context.Context, target RepoTarget, branch string) ([]CIRun, error) {
	token, _, err := c.tokenFor(ctx, target)
	if err != nil {
		return nil, err
	}
	switch target.Kind {
	case ProviderGitHub:
		return c.githubListCIRuns(ctx, target, token, branch)
	case ProviderGitLab:
		return c.gitlabListPipelines(ctx, target, token, branch)
	case ProviderForgejo:
		return c.forgejoListCIRuns(ctx, target, token, branch)
	case ProviderAzureDevOps:
		return c.azureListBuilds(ctx, target, token, branch)
	default:
		return nil, ErrUnsupportedProvider
	}
}

func (c *Client) GetCIRunJobs(ctx context.Context, target RepoTarget, runID string) ([]CIJob, error) {
	token, _, err := c.tokenFor(ctx, target)
	if err != nil {
		return nil, err
	}
	switch target.Kind {
	case ProviderGitHub:
		return c.githubCIRunJobs(ctx, target, token, runID)
	case ProviderGitLab:
		return c.gitlabPipelineJobs(ctx, target, token, runID)
	default:
		return nil, ErrUnsupportedProvider
	}
}

func (c *Client) GetCIJobLog(ctx context.Context, target RepoTarget, jobID string) (string, error) {
	token, _, err := c.tokenFor(ctx, target)
	if err != nil {
		return "", err
	}
	switch target.Kind {
	case ProviderGitHub:
		return c.githubCIJobLog(ctx, target, token, jobID)
	case ProviderGitLab:
		return c.gitlabJobTrace(ctx, target, token, jobID)
	default:
		return "", ErrUnsupportedProvider
	}
}

func (c *Client) RerunFailedCI(ctx context.Context, target RepoTarget, runID string) error {
	token, _, err := c.tokenFor(ctx, target)
	if err != nil {
		return err
	}
	switch target.Kind {
	case ProviderGitHub:
		return c.githubRerunFailed(ctx, target, token, runID)
	case ProviderGitLab:
		return c.gitlabRetryPipeline(ctx, target, token, runID)
	default:
		return ErrUnsupportedProvider
	}
}

func (c *Client) CommitCIStatus(ctx context.Context, target RepoTarget, sha string) (string, error) {
	token, _, err := c.tokenFor(ctx, target)
	if err != nil {
		return "", err
	}
	switch target.Kind {
	case ProviderGitHub:
		return c.githubCommitStatus(ctx, target, token, sha)
	case ProviderGitLab:
		return c.gitlabCommitStatus(ctx, target, token, sha)
	case ProviderBitbucketServer:
		return c.bbsCommitStatus(ctx, target, token, sha)
	default:
		return "", nil
	}
}

func (c *Client) ListIssues(ctx context.Context, target RepoTarget, state string) ([]Issue, error) {
	token, _, err := c.tokenFor(ctx, target)
	if err != nil {
		return nil, err
	}
	switch target.Kind {
	case ProviderGitHub:
		return c.githubListIssues(ctx, target, token, state)
	case ProviderForgejo:
		return c.forgejoListIssues(ctx, target, token, state)
	default:
		return nil, ErrUnsupportedProvider
	}
}

func (c *Client) GetIssueDetail(ctx context.Context, target RepoTarget, number int) (IssueDetail, error) {
	token, _, err := c.tokenFor(ctx, target)
	if err != nil {
		return IssueDetail{}, err
	}
	switch target.Kind {
	case ProviderGitHub:
		return c.githubIssueDetail(ctx, target, token, number)
	case ProviderForgejo:
		return c.forgejoIssueDetail(ctx, target, token, number)
	default:
		return IssueDetail{}, ErrUnsupportedProvider
	}
}

func (c *Client) ListReleases(ctx context.Context, target RepoTarget) ([]Release, error) {
	token, _, err := c.tokenFor(ctx, target)
	if err != nil {
		return nil, err
	}
	switch target.Kind {
	case ProviderGitHub:
		return c.githubListReleases(ctx, target, token)
	case ProviderForgejo:
		return c.forgejoListReleases(ctx, target, token)
	default:
		return nil, ErrUnsupportedProvider
	}
}

func (c *Client) ListNotifications(ctx context.Context, target RepoTarget, includeRead bool) ([]Notification, error) {
	token, _, err := c.tokenFor(ctx, target)
	if err != nil {
		return nil, err
	}
	switch target.Kind {
	case ProviderGitHub:
		return c.githubListNotifications(ctx, target, token, includeRead)
	case ProviderForgejo:
		return c.forgejoListNotifications(ctx, target, token, includeRead)
	default:
		return nil, ErrUnsupportedProvider
	}
}

func (c *Client) MarkNotificationRead(ctx context.Context, target RepoTarget, id string) error {
	token, _, err := c.tokenFor(ctx, target)
	if err != nil {
		return err
	}
	switch target.Kind {
	case ProviderGitHub:
		return c.githubMarkNotificationRead(ctx, target, token, id)
	case ProviderForgejo:
		return c.forgejoMarkNotificationRead(ctx, target, token, id)
	default:
		return ErrUnsupportedProvider
	}
}
