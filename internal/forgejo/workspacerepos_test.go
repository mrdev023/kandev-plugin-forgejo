package forgejo

import (
	"context"
	"errors"
	"testing"

	"kandev-plugin-forgejo/internal/scm"
	"kandev-plugin-forgejo/internal/watches"

	"github.com/kandev/kandev/pkg/pluginsdk"
	"github.com/stretchr/testify/require"
)

func newWorkspaceRepositories(t *testing.T) (*Repositories, *fakeHost, string) {
	t.Helper()
	api := newAPIServer(t)
	connection, host := newTestConnection(t, api, "token")
	return NewRepositories(connection, func() pluginsdk.Host { return host }, "forgejo"), host, api.URL()
}

// Only this instance's repositories come back, named by the host's record or
// else by the remote URL, and never with an id another provider or instance
// recorded.
func TestWorkspaceRepositoriesKeepsThisInstancesRecords(t *testing.T) {
	t.Parallel()
	repositories, host, instance := newWorkspaceRepositories(t)
	host.repos["workspace-1"] = []pluginsdk.Repository{
		{ID: "by-record", ProviderID: "forgejo", ProviderRepositoryID: "7", ProviderHost: instance, OwnerOrProject: "acme", ProviderName: "web"},
		{ID: "by-url", ProviderRepositoryID: "5", RemoteURL: instance + "/acme/api.git"},
		{ID: "by-ssh", ProviderID: "forgejo", ProviderRepositoryID: "not-a-number", RemoteURL: "git@127.0.0.1:Acme/Tools.git"},
		{ID: "github", ProviderID: "github", ProviderRepositoryID: "7", OwnerOrProject: "acme", ProviderName: "web", RemoteURL: "https://github.com/acme/web"},
		{ID: "other-host", RemoteURL: "https://elsewhere.example/acme/web.git"},
		{ID: "other-instance", ProviderID: "forgejo", ProviderRepositoryID: "9", ProviderHost: "https://elsewhere.example", OwnerOrProject: "acme", ProviderName: "web"},
		{ID: "local", SourceType: "local"},
	}
	host.repos["workspace-2"] = []pluginsdk.Repository{{ID: "elsewhere", RemoteURL: instance + "/acme/web"}}

	found, err := repositories.WorkspaceRepositories(context.Background(), "workspace-1")
	require.NoError(t, err)
	require.Equal(t, []watches.WorkspaceRepository{
		{ID: "by-record", ProviderRepositoryID: 7, Repo: scm.RepoRef{Owner: "acme", Name: "web"}},
		{ID: "by-url", Repo: scm.RepoRef{Owner: "acme", Name: "api"}},
		{ID: "by-ssh", Repo: scm.RepoRef{Owner: "Acme", Name: "Tools"}},
	}, found)
}

// A record with a bare host name, as older Kandev releases stored it, still
// belongs to this instance.
func TestWorkspaceRepositoriesAcceptsABareProviderHost(t *testing.T) {
	t.Parallel()
	repositories, host, _ := newWorkspaceRepositories(t)
	host.repos["workspace-1"] = []pluginsdk.Repository{
		{ID: "bare", ProviderID: "forgejo", ProviderRepositoryID: "3", ProviderHost: "127.0.0.1", OwnerOrProject: "acme", ProviderName: "web"},
	}
	found, err := repositories.WorkspaceRepositories(context.Background(), "workspace-1")
	require.NoError(t, err)
	require.Equal(t, []watches.WorkspaceRepository{
		{ID: "bare", ProviderRepositoryID: 3, Repo: scm.RepoRef{Owner: "acme", Name: "web"}},
	}, found)
}

func TestWorkspaceRepositoriesWalksEveryPage(t *testing.T) {
	t.Parallel()
	repositories, host, instance := newWorkspaceRepositories(t)
	host.repoPage = 2
	for _, name := range []string{"a", "b", "c", "d", "e"} {
		host.repos["workspace-1"] = append(host.repos["workspace-1"], pluginsdk.Repository{ID: name, RemoteURL: instance + "/acme/" + name})
	}
	found, err := repositories.WorkspaceRepositories(context.Background(), "workspace-1")
	require.NoError(t, err)
	require.Len(t, found, 5)
	require.Equal(t, "e", found[4].ID)
	require.Equal(t, 3, host.listCalls)
}

func TestWorkspaceRepositoriesReportsAHostFailure(t *testing.T) {
	t.Parallel()
	repositories, host, _ := newWorkspaceRepositories(t)
	host.repoErr = errors.New("host unavailable")
	_, err := repositories.WorkspaceRepositories(context.Background(), "workspace-1")
	require.ErrorContains(t, err, "host unavailable")
}
