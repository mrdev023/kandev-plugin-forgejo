package forgejo

import (
	"context"
	"net/url"
	"strconv"
	"strings"

	"kandev-plugin-forgejo/internal/scm"
	"kandev-plugin-forgejo/internal/watches"

	"github.com/kandev/kandev/pkg/pluginsdk"
)

var _ watches.RepositoryDirectory = (*Repositories)(nil)

// WorkspaceRepositories lists the workspace's Kandev repositories that live on
// the connected instance, so a review watch can attach the one a pull request
// belongs to. It reads only the host's records: the poller matches on them
// for every new pull request, and an instance request per record would
// multiply with the workspace's size.
func (r *Repositories) WorkspaceRepositories(ctx context.Context, workspaceID string) ([]watches.WorkspaceRepository, error) {
	host := r.hosts()
	if host == nil {
		return nil, scm.ErrNotConfigured
	}
	scope, err := r.connection.Scope(ctx)
	if err != nil {
		return nil, err
	}
	var found []watches.WorkspaceRepository
	err = eachHostRepository(ctx, host, workspaceID, func(record pluginsdk.Repository) bool {
		if repository, ok := r.workspaceRepository(scope, record); ok {
			found = append(found, repository)
		}
		return false
	})
	return found, err
}

// workspaceRepository maps one host record, or reports false when it belongs
// to another provider or instance, or names no repository.
//
// The record's own owner and name are preferred, as Kandev wrote them from
// this provider's descriptor; the remote URL covers a repository added by URL.
// The instance id is kept only when this provider recorded it for this
// instance: another provider's or instance's ids would collide.
func (r *Repositories) workspaceRepository(scope string, record pluginsdk.Repository) (watches.WorkspaceRepository, bool) {
	if record.ProviderID != "" && record.ProviderID != r.providerID {
		return watches.WorkspaceRepository{}, false
	}
	if !sameInstance(scope, record.ProviderHost) || !sameInstance(scope, record.ProviderScope) {
		return watches.WorkspaceRepository{}, false
	}
	owner, name := strings.TrimSpace(record.OwnerOrProject), strings.TrimSpace(record.ProviderName)
	if owner == "" || name == "" {
		var ok bool
		if owner, name, ok = parseRepositoryURL(scope, record.RemoteURL); !ok {
			return watches.WorkspaceRepository{}, false
		}
	}
	repository := watches.WorkspaceRepository{ID: record.ID, Repo: scm.RepoRef{Owner: owner, Name: name}}
	if record.ProviderID == r.providerID {
		if id, err := strconv.ParseInt(strings.TrimSpace(record.ProviderRepositoryID), 10, 64); err == nil && id > 0 {
			repository.ProviderRepositoryID = id
		}
	}
	return repository, true
}

// sameInstance reports whether a recorded provider host or scope names the
// instance at scope. Empty says nothing and passes. The host is compared alone,
// as instancePath does, and a bare host name, as older Kandev releases stored
// it, is accepted.
func sameInstance(scope, recorded string) bool {
	recorded = strings.TrimSpace(recorded)
	if recorded == "" {
		return true
	}
	if !strings.Contains(recorded, "://") {
		recorded = "https://" + recorded
	}
	parsed, err := url.Parse(recorded)
	if err != nil {
		return false
	}
	scopeURL, err := url.Parse(scope)
	return err == nil && strings.EqualFold(parsed.Hostname(), scopeURL.Hostname())
}
