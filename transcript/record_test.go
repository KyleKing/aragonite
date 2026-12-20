package transcript_test

import (
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kyleking/aragonite/transcript"
)

func TestReadRecordFile_DerivesTheSessionFacts(t *testing.T) {
	t.Parallel()

	got, err := transcript.ReadRecordFile(filepath.Join("testdata", "record.jsonl"))
	require.NoError(t, err)

	assert.Equal(t, "aaaaaaaa-0000-0000-0000-000000000001", got.SessionID)
	assert.Equal(t, "/work/project", got.Cwd)
	assert.Equal(t, []string{"Fix the flaky retry loop and open a PR.", "Thanks, merge it."}, got.Requests)
	assert.Equal(t, []transcript.Answer{
		{Question: "Add a test?", Answer: "yes, table-driven"},
		{Question: "Which branch name?", Answer: "fix/retry-loop"},
	}, got.Answers)
	assert.Equal(t, map[string]int{"AskUserQuestion": 1, "Bash": 7, "Read": 1}, got.ToolCalls)
	assert.Equal(t, 1, got.Failures)
	assert.Equal(t, 1, got.Retries)
	assert.Equal(t, []string{"fix/retry-loop"}, got.Branches)
	assert.Equal(t, []string{"abc1234", "def5678"}, got.Commits)
	assert.Equal(t, []transcript.PRRef{
		{URL: "https://github.com/example/project/pull/12", Rule: transcript.PRCreated},
		{URL: "https://github.com/example/project/pull/9", Rule: transcript.PRSeen},
	}, got.PRs)
	assert.Equal(t, 1, got.Skipped)
	assert.Equal(t, 22*time.Second, got.Duration())

	blob, err := json.Marshal(got)
	require.NoError(t, err)
	assert.NotContains(t, string(blob), "SECRET-TOKEN")
}
