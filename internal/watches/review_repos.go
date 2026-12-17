package watches

import (
	"context"
	"fmt"
	"strings"

	"kandev-plugin-forgejo/internal/scm"
)

// WorkspaceRepository is one Kandev repository of a workspace, as the
// directory resolved it against the connected instance. ProviderRepositoryID
// is zero when Kandev recorded none for this instance.
type WorkspaceRepository struct {
	ID                   string
	ProviderRepositoryID int64
	Repo                 scm.RepoRef
}

// RepositoryDirectory is the port that lists a workspace's repositories on
// the connected instance. internal/forgejo implements it: owning the record
// shapes and the URL parsing, it returns only repositories of this instance.
type RepositoryDirectory interface {
	WorkspaceRepositories(ctx context.Context, workspaceID string) ([]WorkspaceRepository, error)
}

// WithRepositories gives the poller the repository directory. Without it a
// review task attaches only the watch's own repository.
func (p *Poller) WithRepositories(directory RepositoryDirectory) *Poller {
	p.repositories = directory
	return p
}

// workspaceRepos reads the workspace's repositories at most once per run, and
// only when a pull request is about to be filed.
type workspaceRepos struct {
	loaded   bool
	list     []WorkspaceRepository
	err      error
	reported bool
}

func (w *workspaceRepos) load(ctx context.Context, directory RepositoryDirectory, workspaceID string) error {
	if !w.loaded {
		w.loaded = true
		w.list, w.err = directory.WorkspaceRepositories(ctx, workspaceID)
	}
	return w.err
}

// find matches the pull request's base repository: by the instance's id
// first, which survives a rename Kandev's stored name has not caught up with,
// then by owner/name, which the instance compares without case.
func (w *workspaceRepos) find(repo scm.RepoRef, providerRepositoryID int64) (string, bool) {
	if providerRepositoryID > 0 {
		for _, candidate := range w.list {
			if candidate.ProviderRepositoryID == providerRepositoryID {
				return candidate.ID, true
			}
		}
	}
	for _, candidate := range w.list {
		if strings.EqualFold(candidate.Repo.FullName(), repo.FullName()) {
			return candidate.ID, true
		}
	}
	return "", false
}

// repositoryFor picks the Kandev repository a pull request's task attaches:
// the workspace repository the pull request belongs to, else the watch's own,
// else none, which the run counts. A failed lookup is reported once per run
// and never costs the task.
func (p *Poller) repositoryFor(ctx context.Context, watch Watch, candidate PullRequest, detail PullDetail, run *reviewRun, result *Result) (string, []string) {
	if p.repositories == nil {
		return watch.RepositoryID, nil
	}
	var failures []string
	if err := run.repos.load(ctx, p.repositories, watch.WorkspaceID); err != nil {
		if !run.repos.reported {
			run.repos.reported = true
			failures = append(failures, fmt.Sprintf("could not list the workspace repositories: %s", err))
		}
	} else if id, found := run.repos.find(candidate.Repo, detail.BaseRepoID); found {
		return id, nil
	}
	if watch.RepositoryID == "" {
		result.Unattached++
	}
	return watch.RepositoryID, failures
}
