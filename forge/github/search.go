package github

import (
	"context"
	"strings"

	"github.com/kyleking/aragonite/cache"
	"github.com/kyleking/aragonite/forge"
	"github.com/kyleking/aragonite/vcs"
)

// SearchLimit caps how many pull requests one saved view reads. A view is a
// working set, not an archive: past this many rows the answer is to narrow the
// query rather than to scroll.
const SearchLimit = 50

// prSearchCacheKey scopes a search result by where it ran. A fleet search has
// no repository of its own, so it keys on the query alone and every repo in
// the fleet shares the one answer.
func prSearchCacheKey(scope, query string) string {
	return "pr_search\x00" + scope + "\x00" + query
}

// SearchPRsInRepo runs a saved view's query against one repository, returning
// the same shape the repo's own list does, checks included.
func SearchPRsInRepo(ctx context.Context, repoPath, remoteID, query string) ([]forge.PullRequest, error) {
	key := prSearchCacheKey(cache.RemoteScope(repoPath, remoteID), query)
	if cached, ok := PRSearchCache.Get(key, vcs.Stamp(repoPath)); ok {
		return cached, nil
	}

	env := vcs.GetGitHubEnv(repoPath)

	found, err := prListPage(ctx, repoPath, env, "--search", query, "--state", "all")
	if err != nil {
		return nil, err
	}

	PRSearchCache.Set(key, vcs.Stamp(repoPath), found)

	return found, nil
}

// FleetSearchArgs turns a saved view's query into the arguments gh search prs
// takes: the flags the caller adds, the sort the query asked for, then its
// terms, with a subject when the view named none.
//
// The terms follow a -- separator, because a negated qualifier such as
// -org:acme is otherwise read as a bundle of short flags and gh refuses the
// call. That is also why flags are passed in here rather than appended by the
// caller: anything after the separator is a term.
func FleetSearchArgs(query string, flags ...string) []string {
	terms, sortArgs := splitSortQualifier(query)

	args := make([]string, 0, len(flags)+len(sortArgs)+len(terms)+1)
	args = append(args, flags...)
	args = append(args, sortArgs...)
	args = append(args, "--")

	return append(args, withSubject(terms)...)
}

// scopingQualifiers name a subject a search is about. A query carrying none of
// them is scoped by the repository it runs in, which is exactly what a
// fleet-wide search drops.
var scopingQualifiers = []string{
	"assignee:", "author:", "commenter:", "involves:", "mentions:", "org:",
	"repo:", "review-requested:", "reviewed-by:", "team-review-requested:", "user:",
}

// withSubject keeps a widened search from matching every open pull request on
// GitHub. A view written for one repo says nothing about whose work it is, so
// widening it without a subject would answer a question nobody asked.
func withSubject(terms []string) []string {
	for _, term := range terms {
		for _, qualifier := range scopingQualifiers {
			if strings.HasPrefix(strings.TrimPrefix(term, "-"), qualifier) {
				return terms
			}
		}
	}

	return append(terms, "involves:@me")
}

// splitSortQualifier separates a sort: qualifier from the search terms. The
// search API reads it as part of the query and gh search reads it as two
// flags, so a view written for one works in the other.
//
//nolint:nonamedreturns // the two lists are told apart by name, not by order
func splitSortQualifier(query string) (terms, sortArgs []string) {
	for term := range strings.FieldsSeq(query) {
		value, isSort := strings.CutPrefix(term, "sort:")
		if !isSort {
			terms = append(terms, term)

			continue
		}

		field, order, hasOrder := strings.Cut(value, "-")
		sortArgs = append(sortArgs, "--sort", field)
		if hasOrder {
			sortArgs = append(sortArgs, "--order", order)
		}
	}

	return terms, sortArgs
}
