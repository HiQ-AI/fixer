package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/HiQ-AI/fixer/internal/core"
)

var githubRefPattern = regexp.MustCompile(`(?:https://github\.com/([A-Za-z0-9-]+)/([A-Za-z0-9_.-]+)/(?:issues|pull)/|(?:([A-Za-z0-9-]+)/)?([A-Za-z0-9_.-]+)[ \t]*#)([1-9][0-9]*)\b`)

const githubStatusQuery = `query($owner:String!,$repo:String!,$number:Int!){
  repository(owner:$owner,name:$repo){
    issueOrPullRequest(number:$number){
      __typename
      ... on Issue {url state}
      ... on PullRequest {url state reviewDecision mergeStateStatus commits(last:1){nodes{commit{statusCheckRollup{state}}}}}
    }
  }
}`

type showTask struct {
	core.TaskDetail
	GitHub []githubStatus `json:"github,omitempty"`
}

type githubStatus struct {
	Ref    string `json:"ref"`
	URL    string `json:"url,omitempty"`
	Kind   string `json:"kind,omitempty"`
	State  string `json:"state,omitempty"`
	Review string `json:"review,omitempty"`
	Checks string `json:"checks,omitempty"`
	Merge  string `json:"merge,omitempty"`
	Error  string `json:"error,omitempty"`
}

type githubRef struct {
	owner, repo string
	number      int32
}

func (r githubRef) label() string {
	return fmt.Sprintf("%s/%s#%d", r.owner, r.repo, r.number)
}

func taskGitHubRefs(t core.TaskDetail, defaultOwner string) []githubRef {
	texts := []string{t.Title, t.WaitingFor, t.Result}
	for _, c := range t.Criteria {
		texts = append(texts, c.Text)
	}
	for _, record := range t.Records {
		texts = append(texts, record.Content)
	}
	seen := map[githubRef]bool{}
	var refs []githubRef
	for _, text := range texts {
		for _, m := range githubRefPattern.FindAllStringSubmatch(text, -1) {
			owner, repo := m[1], m[2]
			if repo == "" {
				owner, repo = m[3], m[4]
				if owner == "" {
					switch strings.ToLower(repo) {
					case "pr", "issue", "issues", "pull":
						continue
					}
					owner = defaultOwner
				}
			}
			n, err := strconv.ParseInt(m[5], 10, 32)
			if owner == "" || err != nil {
				continue
			}
			ref := githubRef{strings.ToLower(owner), strings.ToLower(repo), int32(n)}
			if !seen[ref] {
				seen[ref] = true
				refs = append(refs, ref)
			}
		}
	}
	return refs
}

func withGitHubStatus(ctx context.Context, details []core.TaskDetail, defaultOwner string) []showTask {
	tasks := make([]showTask, len(details))
	refs := make([][]githubRef, len(details))
	statuses := map[githubRef]*githubStatus{}
	for i, task := range details {
		tasks[i].TaskDetail = task
		refs[i] = taskGitHubRefs(task, defaultOwner)
		for _, ref := range refs[i] {
			if statuses[ref] == nil {
				statuses[ref] = &githubStatus{Ref: ref.label()}
			}
		}
	}
	if len(statuses) == 0 {
		return tasks
	}
	gh, err := exec.LookPath("gh")
	if err != nil {
		for _, status := range statuses {
			status.Error = "未找到 gh；安装 GitHub CLI 后运行 gh auth login"
		}
	} else {
		ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		var wg sync.WaitGroup
		workers := make(chan struct{}, 6)
		for ref, status := range statuses {
			workers <- struct{}{}
			wg.Go(func() {
				defer func() { <-workers }()
				readGitHubStatus(ctx, gh, ref, status)
			})
		}
		wg.Wait()
	}
	for i, taskRefs := range refs {
		for _, ref := range taskRefs {
			tasks[i].GitHub = append(tasks[i].GitHub, *statuses[ref])
		}
	}
	return tasks
}

func readGitHubStatus(ctx context.Context, gh string, ref githubRef, status *githubStatus) {
	out, err := exec.CommandContext(ctx, gh, "api", "graphql", "--hostname", "github.com",
		"-f", "query="+githubStatusQuery, "-f", "owner="+ref.owner, "-f", "repo="+ref.repo,
		"-F", fmt.Sprintf("number=%d", ref.number)).Output()
	if err != nil {
		if ctx.Err() != nil {
			status.Error = "GitHub 查询超时或取消；重试 fixer show"
		} else {
			status.Error = "GitHub 查询失败；运行 gh auth status --hostname github.com 并确认能访问该仓库"
		}
		return
	}
	var response struct {
		Data struct {
			Repository struct {
				Item struct {
					Kind    string `json:"__typename"`
					URL     string
					State   string
					Review  string `json:"reviewDecision"`
					Merge   string `json:"mergeStateStatus"`
					Commits struct {
						Nodes []struct {
							Commit struct {
								Checks struct{ State string } `json:"statusCheckRollup"`
							}
						}
					}
				} `json:"issueOrPullRequest"`
			}
		}
	}
	if err := json.Unmarshal(out, &response); err != nil {
		status.Error = "无法读取 GitHub 返回的状态"
		return
	}
	item := response.Data.Repository.Item
	if item.Kind == "" {
		status.Error = "GitHub 找不到该 issue 或 PR；核对仓库和编号"
		return
	}
	status.URL, status.State = item.URL, item.State
	status.Kind = "issue"
	if item.Kind == "PullRequest" {
		status.Kind, status.Review, status.Merge = "pr", item.Review, item.Merge
		if item.State != "OPEN" {
			status.Merge = item.State
		}
		if len(item.Commits.Nodes) > 0 {
			status.Checks = item.Commits.Nodes[0].Commit.Checks.State
		}
	}
}

func printGitHub(w io.Writer, statuses []githubStatus) {
	if len(statuses) == 0 {
		return
	}
	fmt.Fprintln(w, "\nGitHub")
	for _, s := range statuses {
		switch {
		case s.Error != "":
			fmt.Fprintf(w, " %s｜%s\n", s.Ref, s.Error)
		case s.Kind == "pr":
			fmt.Fprintf(w, " PR %s [%s]｜评审 %s｜检查 %s｜合并 %s｜%s\n", s.Ref, s.State, orDash(s.Review), orDash(s.Checks), orDash(s.Merge), s.URL)
		default:
			fmt.Fprintf(w, " Issue %s [%s]｜%s\n", s.Ref, s.State, s.URL)
		}
	}
}
