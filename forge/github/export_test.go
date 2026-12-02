package github

// WithGHRunner exposes withGHRunner to black-box tests for stubbing gh CLI calls.
var WithGHRunner = withGHRunner

// GHRunner exposes the ghRunner function type to black-box tests.
type GHRunner = ghRunner

// ParseChecks exposes the unexported parseChecks helper to black-box tests.
var ParseChecks = parseChecks

// StatusCheck exposes the unexported statusCheck type to black-box tests.
type StatusCheck = statusCheck

// PRListPages exposes how many `gh pr list` pages one repo's list costs, so a
// black-box test can assert the invocation count without hardcoding it.
const PRListPages = prListPages

// CachedMergedPRHeads exposes cachedMergedPRHeads to black-box tests.
var CachedMergedPRHeads = cachedMergedPRHeads

// DefaultBranchCICacheKey exposes defaultBranchCICacheKey to black-box tests.
var DefaultBranchCICacheKey = defaultBranchCICacheKey

// LatestPerWorkflow exposes latestPerWorkflow to black-box tests.
var LatestPerWorkflow = latestPerWorkflow

// MergedPRHeadsCacheKey exposes mergedPRHeadsCacheKey to black-box tests.
var MergedPRHeadsCacheKey = mergedPRHeadsCacheKey
