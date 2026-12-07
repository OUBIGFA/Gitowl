package hosting

// ProviderKind identifies a supported Git hosting platform.
type ProviderKind string

const (
	ProviderGitHub          ProviderKind = "github"
	ProviderGitLab          ProviderKind = "gitlab"
	ProviderForgejo         ProviderKind = "forgejo"
	ProviderBitbucket       ProviderKind = "bitbucket"
	ProviderBitbucketServer ProviderKind = "bitbucket-server"
	ProviderAzureDevOps     ProviderKind = "azure"
)

// HostServer stores non-secret configuration for a hosting instance.
// Tokens are never stored in HostServer; callers resolve them per normalized
// host origin from the OS credential store immediately before each request.
type HostServer struct {
	ID       string       `json:"id"`
	Kind     ProviderKind `json:"kind"`
	Label    string       `json:"label"`
	BaseURL  string       `json:"baseURL"`  // e.g. https://github.com or https://gitlab.corp.local
	Username string       `json:"username,omitempty"`
}

// RepoTarget identifies a parsed remote repository and its resolved host kind.
type RepoTarget struct {
	Kind      ProviderKind `json:"kind"`
	Host      string       `json:"host"`      // lowercase hostname[:port]
	BaseURL   string       `json:"baseURL"`   // https://host
	Owner     string       `json:"owner"`     // org/user/group path or Azure org
	Project   string       `json:"project"`   // Azure project or Bitbucket project key
	Repo      string       `json:"repo"`
	RemoteURL string       `json:"remoteURL"`
}

type PullRequest struct {
	Number             int        `json:"number"`
	Title              string     `json:"title"`
	Body               string     `json:"body"`
	State              string     `json:"state"` // open, closed, merged
	Draft              bool       `json:"draft"`
	Author             string     `json:"author"`
	SourceBranch       string     `json:"sourceBranch"`
	TargetBranch       string     `json:"targetBranch"`
	HeadSHA            string     `json:"headSHA"`
	BaseSHA            string     `json:"baseSHA,omitempty"`
	URL                string     `json:"url"`
	Additions          int        `json:"additions"`
	Deletions          int        `json:"deletions"`
	ChangedFiles       int        `json:"changedFiles"`
	ReviewDecision     string     `json:"reviewDecision,omitempty"` // APPROVED, CHANGES_REQUESTED, REVIEW_REQUIRED
	RequestedReviewers []string   `json:"requestedReviewers,omitempty"`
	Labels             []string   `json:"labels,omitempty"`
	CIStatus           string     `json:"ciStatus,omitempty"` // success, failure, pending, neutral
	CreatedAt          string     `json:"createdAt"`
	UpdatedAt          string     `json:"updatedAt"`
	AwaitingMyReview   bool       `json:"awaitingMyReview,omitempty"`
	IsMine             bool       `json:"isMine,omitempty"`
}

type PrComment struct {
	ID        string `json:"id"`
	Author    string `json:"author"`
	Body      string `json:"body"`
	Path      string `json:"path,omitempty"`
	Line      int    `json:"line,omitempty"`
	Side      string `json:"side,omitempty"` // LEFT, RIGHT
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt,omitempty"`
	State     string `json:"state,omitempty"` // review verdict when representing a review event
	CanEdit   bool   `json:"canEdit,omitempty"`
}

type PrFile struct {
	Path      string `json:"path"`
	OldPath   string `json:"oldPath,omitempty"`
	Status    string `json:"status"` // added, modified, removed, renamed
	Additions int    `json:"additions"`
	Deletions int    `json:"deletions"`
	Patch     string `json:"patch,omitempty"`
}

type PrCheck struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Status     string `json:"status"`     // queued, in_progress, completed
	Conclusion string `json:"conclusion"` // success, failure, cancelled, neutral, skipped
	URL        string `json:"url,omitempty"`
	Summary    string `json:"summary,omitempty"`
}

type PrCommit struct {
	SHA     string `json:"sha"`
	Message string `json:"message"`
	Author  string `json:"author"`
	Date    string `json:"date"`
}

type PrDetail struct {
	PR        PullRequest `json:"pr"`
	Comments  []PrComment `json:"comments"`
	Files     []PrFile    `json:"files"`
	Checks    []PrCheck   `json:"checks"`
	Commits   []PrCommit  `json:"commits"`
	Mergeable bool        `json:"mergeable"`
}

type CreatePrRequest struct {
	Title        string   `json:"title"`
	Body         string   `json:"body"`
	SourceBranch string   `json:"sourceBranch"`
	TargetBranch string   `json:"targetBranch"`
	Draft        bool     `json:"draft"`
	Reviewers    []string `json:"reviewers,omitempty"`
	Labels       []string `json:"labels,omitempty"`
}

type PrReviewRequest struct {
	Event string `json:"event"` // APPROVE, REQUEST_CHANGES, COMMENT
	Body  string `json:"body"`
}

type PrLineCommentRequest struct {
	Path     string `json:"path"`
	Line     int    `json:"line"`
	Side     string `json:"side"` // RIGHT or LEFT
	Body     string `json:"body"`
	CommitID string `json:"commitID,omitempty"`
}

type PrMergeRequest struct {
	Method        string `json:"method"` // merge, squash, rebase
	CommitTitle   string `json:"commitTitle,omitempty"`
	CommitMessage string `json:"commitMessage,omitempty"`
}

type CIStep struct {
	Number     int    `json:"number"`
	Name       string `json:"name"`
	Status     string `json:"status"`
	Conclusion string `json:"conclusion"`
}

type CIJob struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Status     string   `json:"status"`
	Conclusion string   `json:"conclusion"`
	URL        string   `json:"url,omitempty"`
	Steps      []CIStep `json:"steps,omitempty"`
}

type CIRun struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	Workflow   string  `json:"workflow,omitempty"`
	Branch     string  `json:"branch"`
	HeadSHA    string  `json:"headSHA"`
	Event      string  `json:"event,omitempty"`
	Status     string  `json:"status"`
	Conclusion string  `json:"conclusion"`
	URL        string  `json:"url,omitempty"`
	CreatedAt  string  `json:"createdAt"`
	UpdatedAt  string  `json:"updatedAt"`
	Jobs       []CIJob `json:"jobs,omitempty"`
}

type Issue struct {
	Number        int      `json:"number"`
	Title         string   `json:"title"`
	Body          string   `json:"body"`
	State         string   `json:"state"` // open, closed
	Author        string   `json:"author"`
	Labels        []string `json:"labels,omitempty"`
	Assignees     []string `json:"assignees,omitempty"`
	CommentsCount int      `json:"commentsCount"`
	URL           string   `json:"url"`
	CreatedAt     string   `json:"createdAt"`
	UpdatedAt     string   `json:"updatedAt"`
}

type IssueDetail struct {
	Issue    Issue       `json:"issue"`
	Comments []PrComment `json:"comments"`
}

type Release struct {
	ID          string `json:"id"`
	TagName     string `json:"tagName"`
	Name        string `json:"name"`
	Body        string `json:"body"`
	Draft       bool   `json:"draft"`
	Prerelease  bool   `json:"prerelease"`
	Author      string `json:"author"`
	PublishedAt string `json:"publishedAt"`
	URL         string `json:"url"`
}

type Notification struct {
	ID           string `json:"id"`
	Reason       string `json:"reason"`
	Title        string `json:"title"`
	Type         string `json:"type"` // PullRequest, Issue, Release, CheckSuite
	RepoFullName string `json:"repoFullName"`
	Unread       bool   `json:"unread"`
	UpdatedAt    string `json:"updatedAt"`
	URL          string `json:"url"`
}
