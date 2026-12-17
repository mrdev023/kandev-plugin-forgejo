package watches

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
)

// The case the watch form produces: no repository on the watch, no repository
// filter, several repositories in the workspace. Each task gets the repository
// its pull request belongs to.
func TestReviewWatchAttachesThePullRequestsOwnRepository(t *testing.T) {
	t.Parallel()
	rig := newReviewRig(t)
	rig.watch.RepositoryID = ""
	rig.repos.add("ws-1", "repo-web", "acme/web", 0)
	rig.repos.add("ws-1", "repo-api", "acme/api", 0)
	rig.repos.add("ws-other", "repo-elsewhere", "acme/api", 0)
	rig.reviews.add("acme/web", 7, openPR("Web change"))
	api := openPR("API change")
	api.HeadBranch = "fix/api"
	rig.reviews.add("acme/api", 8, api)

	result := rig.run(t)
	require.Equal(t, 2, result.Created)
	require.Zero(t, result.Unattached)
	attached := map[string]string{}
	for _, created := range rig.host.created {
		require.Len(t, created.Repositories, 1, created.Title)
		attached[created.Title] = created.Repositories[0].RepositoryID
	}
	require.Equal(t, map[string]string{"PR #7: Web change": "repo-web", "PR #8: API change": "repo-api"}, attached)

	api8 := rig.host.created[1].Repositories[0]
	require.Equal(t, "fix/api", *api8.CheckoutBranch)
	require.Equal(t, int64(8), *api8.PullRequestNumber)
	require.Equal(t, "main", *api8.BaseBranch)
	// The workspace list is read once per run, not once per pull request.
	require.Equal(t, 1, rig.repos.calls)
}

// The instance's repository id survives a rename that a stale owner/name in
// Kandev's record does not, so it is matched first.
func TestReviewWatchMatchesTheProviderRepositoryIDBeforeTheName(t *testing.T) {
	t.Parallel()
	rig := newReviewRig(t)
	rig.watch.RepositoryID = ""
	rig.repos.add("ws-1", "repo-by-name", "acme/web", 0)
	rig.repos.add("ws-1", "repo-renamed", "acme/old-web", 42)
	detail := openPR("Renamed")
	detail.BaseRepoID = 42
	rig.reviews.add("acme/web", 7, detail)

	rig.run(t)
	require.Equal(t, "repo-renamed", rig.host.created[0].Repositories[0].RepositoryID)
}

func TestReviewWatchMatchesTheNameIgnoringCase(t *testing.T) {
	t.Parallel()
	rig := newReviewRig(t)
	rig.watch.RepositoryID = ""
	rig.repos.add("ws-1", "repo-web", "Acme/Web", 0)
	rig.reviews.add("acme/web", 7, openPR("Case"))

	rig.run(t)
	require.Equal(t, "repo-web", rig.host.created[0].Repositories[0].RepositoryID)
}

func TestReviewWatchFallsBackToItsOwnRepositoryWhenNoneMatches(t *testing.T) {
	t.Parallel()
	rig := newReviewRig(t)
	rig.repos.add("ws-1", "repo-api", "acme/api", 0)
	rig.reviews.add("acme/web", 7, openPR("Web change"))

	result := rig.run(t)
	require.Zero(t, result.Unattached)
	require.Equal(t, "repo-1", rig.host.created[0].Repositories[0].RepositoryID)
}

func TestReviewWatchFilesWithoutARepositoryWhenNoneMatchesAndCountsIt(t *testing.T) {
	t.Parallel()
	rig := newReviewRig(t)
	rig.watch.RepositoryID = ""
	rig.repos.add("ws-1", "repo-api", "acme/api", 0)
	rig.reviews.add("acme/web", 7, openPR("Web change"))

	result := rig.run(t)
	require.Equal(t, 1, result.Created)
	require.Equal(t, 1, result.Unattached)
	require.Empty(t, rig.host.created[0].Repositories)
	require.Empty(t, result.Errors)
}

func TestForkPullRequestAttachesItsRepositoryWithoutACheckout(t *testing.T) {
	t.Parallel()
	rig := newReviewRig(t)
	rig.watch.RepositoryID = ""
	rig.repos.add("ws-1", "repo-web", "acme/web", 0)
	rig.reviews.add("acme/web", 3, forkPR("From a fork"))

	require.Equal(t, 1, rig.run(t).Created)
	attached := rig.host.created[0].Repositories[0]
	require.Equal(t, "repo-web", attached.RepositoryID)
	require.Nil(t, attached.CheckoutBranch)
	require.Nil(t, attached.PullRequestNumber)
}

// A failed lookup must not cost the task: the card is filed with the watch's
// own repository, if any, and the failure is reported once per run.
func TestReviewWatchLookupFailureStillFilesTheTask(t *testing.T) {
	t.Parallel()
	rig := newReviewRig(t)
	rig.watch.RepositoryID = ""
	rig.repos.err = errors.New("host unavailable")
	rig.reviews.add("acme/web", 7, openPR("One"))
	rig.reviews.add("acme/web", 8, openPR("Two"))

	result := rig.run(t)
	require.Equal(t, 2, result.Created)
	require.Equal(t, 2, result.Unattached)
	require.Len(t, result.Errors, 1)
	require.Contains(t, result.Errors[0], "host unavailable")
	require.Equal(t, 1, rig.repos.calls)
}

func TestReviewWatchWithoutADirectoryUsesItsOwnRepository(t *testing.T) {
	t.Parallel()
	rig := newReviewRig(t)
	rig.poller.repositories = nil
	rig.reviews.add("acme/web", 7, openPR("Web change"))

	rig.run(t)
	require.Equal(t, "repo-1", rig.host.created[0].Repositories[0].RepositoryID)
}
