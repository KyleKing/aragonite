package transcript

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"
)

// requestLimit is the longest request a Record keeps, in bytes.
const requestLimit = 2000

const (
	toolAsk  = "AskUserQuestion"
	toolBash = "Bash"
)

// PRRule says why a Record names a pull request.
type PRRule string

// The rules that name a pull request, strongest first.
const (
	// PRCreated is a URL printed by a `gh pr create` the session ran.
	PRCreated PRRule = "pr-create"
	// PRSeen is a URL in the command or output of any other shell call.
	PRSeen PRRule = "url"
)

// PRRef is a pull request URL a session's shell calls touched.
type PRRef struct {
	URL  string `json:"url"`
	Rule PRRule `json:"rule"`
}

// Answer is a question the agent put to the person and what they chose.
type Answer struct {
	Question string `json:"question"`
	Answer   string `json:"answer"`
}

// Record is what a session's transcript says without reading any of it
// as prose: what the person asked, what they answered, how many tools ran
// and how many failed, and the PRs, branches, and commits the shell touched.
// It holds no assistant text and no tool output.
type Record struct {
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
	// ToolCalls counts calls by tool name.
	ToolCalls map[string]int `json:"tool_calls,omitempty"`
	SessionID string         `json:"session_id,omitempty"`
	Cwd       string         `json:"cwd,omitempty"`
	// Requests are the person's own messages, cut to requestLimit bytes. A
	// notification the harness delivered in their place is not one.
	Requests []string `json:"requests,omitempty"`
	Answers  []Answer `json:"answers,omitempty"`
	PRs      []PRRef  `json:"prs,omitempty"`
	// Branches are the branches or bookmarks the shell created, pushed, or
	// named for a PR, other than the trunk.
	Branches []string `json:"branches,omitempty"`
	// Commits are the SHAs git printed for a commit or a push.
	Commits []string `json:"commits,omitempty"`
	// Failures counts tool results that were errors. Retries counts calls
	// that repeated the tool and input of an earlier failed call.
	Failures int `json:"failures"`
	Retries  int `json:"retries"`
	// Skipped counts lines that were not valid JSON.
	Skipped int `json:"skipped_lines,omitempty"`
}

// Duration is the time from the first timestamp to the last.
func (r *Record) Duration() time.Duration {
	if r.Start.IsZero() || r.End.Before(r.Start) {
		return 0
	}

	return r.End.Sub(r.Start)
}

// TotalToolCalls is every tool call in the session.
func (r *Record) TotalToolCalls() int { return sum(r.ToolCalls) }

var (
	prURL     = regexp.MustCompile(`https://github\.com/[\w.-]+/[\w.-]+/pull/\d+`)
	gitCommit = regexp.MustCompile(`(?m)^\[[^\]\s]+(?: \(root-commit\))? ([0-9a-f]{7,40})\]`)
	gitPush   = regexp.MustCompile(`(?m)^\s*[0-9a-f]{7,40}\.\.\.?([0-9a-f]{7,40})\s+\S+\s+->`)
	branchCmd = regexp.MustCompile(`\b(?:` + strings.Join([]string{
		`git\s+(?:checkout|switch)\s+(?:-b|-c|-B)`,
		`jj\s+bookmark\s+(?:set|create)`,
		`jj\s+git\s+push\s+(?:-b|--bookmark)`,
		`gh\s+pr\s+create\s+(?:[^|;&\n]*\s)?--head`,
		`git\s+push\s+(?:-u\s+|--set-upstream\s+)?[\w.-]+`,
	}, "|") + `)[\s=]+([\w][\w./-]*)`)
	prCreate = regexp.MustCompile(`\bgh\s+pr\s+create\b`)
)

var trunks = []string{"main", "master", "origin", "HEAD", "develop"}

type recordBlock struct {
	Input     json.RawMessage `json:"input"`
	Type      string          `json:"type"`
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Text      string          `json:"text"`
	ToolUseID string          `json:"tool_use_id"`
	Content   json.RawMessage `json:"content"`
	IsError   bool            `json:"is_error"`
}

type pendingCall struct {
	name    string
	input   string
	command string
}

type recordBuilder struct {
	pending map[string]pendingCall
	failed  map[string]struct{}
	prs     map[string]PRRule
	rec     Record
}

// ReadRecord reads one transcript into its Record. A line that is not JSON
// is counted and skipped, as in Read.
func ReadRecord(r io.Reader) (Record, error) {
	b := &recordBuilder{
		rec:     Record{ToolCalls: map[string]int{}},
		pending: map[string]pendingCall{},
		failed:  map[string]struct{}{},
		prs:     map[string]PRRule{},
	}
	br := bufio.NewReader(r)

	for {
		line, err := br.ReadBytes('\n')
		if len(bytes.TrimSpace(line)) > 0 {
			b.line(line)
		}

		if errors.Is(err, io.EOF) {
			break
		}

		if err != nil {
			return Record{}, fmt.Errorf("reading transcript: %w", err)
		}
	}

	return b.finish(), nil
}

// ReadRecordFile reads the transcript at path into its Record.
func ReadRecordFile(path string) (Record, error) {
	f, err := os.Open(path) //nolint:gosec // the caller names the transcript to read
	if err != nil {
		return Record{}, fmt.Errorf("opening transcript: %w", err)
	}

	rec, err := ReadRecord(f)

	return rec, errors.Join(err, f.Close())
}

func (b *recordBuilder) line(raw []byte) {
	var e wireEntry
	if err := json.Unmarshal(raw, &e); err != nil {
		b.rec.Skipped++

		return
	}

	b.seen(&e)

	switch e.Type {
	case typeAssistant:
		b.assistant(&e)
	case typeUser:
		b.user(&e)
	}
}

func (b *recordBuilder) seen(e *wireEntry) {
	if b.rec.SessionID == "" {
		b.rec.SessionID = e.SessionID
	}

	if b.rec.Cwd == "" {
		b.rec.Cwd = e.Cwd
	}

	ts, err := time.Parse(time.RFC3339Nano, e.Timestamp)
	if err != nil {
		return
	}

	if b.rec.Start.IsZero() || ts.Before(b.rec.Start) {
		b.rec.Start = ts
	}

	if ts.After(b.rec.End) {
		b.rec.End = ts
	}
}

func recordBlocks(content json.RawMessage) []recordBlock {
	var out []recordBlock
	if err := json.Unmarshal(content, &out); err != nil {
		return nil
	}

	return out
}

func (b *recordBuilder) assistant(e *wireEntry) {
	blocks := recordBlocks(e.Message.Content)

	for i := range blocks {
		blk := &blocks[i]
		if blk.Type != typeToolUse {
			continue
		}

		call := pendingCall{name: blk.Name, input: string(blk.Input)}
		if blk.Name == toolBash {
			var in wireInput
			if json.Unmarshal(blk.Input, &in) == nil {
				call.command = in.Command
			}

			b.command(call.command)
		}

		if _, again := b.failed[call.name+"\x00"+call.input]; again {
			b.rec.Retries++
		}

		b.pending[blk.ID] = call
		b.rec.ToolCalls[blk.Name]++
	}
}

func (b *recordBuilder) command(cmd string) {
	for _, m := range branchCmd.FindAllStringSubmatch(cmd, -1) {
		b.branch(m[1])
	}

	for _, url := range prURL.FindAllString(cmd, -1) {
		b.pr(url, PRSeen)
	}
}

func (b *recordBuilder) branch(name string) {
	if slices.Contains(trunks, name) || slices.Contains(b.rec.Branches, name) {
		return
	}

	b.rec.Branches = append(b.rec.Branches, name)
}

func (b *recordBuilder) pr(url string, rule PRRule) {
	if old, ok := b.prs[url]; ok && (old == PRCreated || rule == PRSeen) {
		return
	}

	b.prs[url] = rule
}

func (b *recordBuilder) user(e *wireEntry) {
	if text, ok := promptText(e); ok {
		if !strings.HasPrefix(text, notificationOpen) {
			b.rec.Requests = append(b.rec.Requests, clipBytes(text, requestLimit))
		}

		return
	}

	blocks := recordBlocks(e.Message.Content)

	for i := range blocks {
		blk := &blocks[i]
		if blk.Type != typeToolResult {
			continue
		}

		call, ok := b.pending[blk.ToolUseID]
		if !ok {
			continue
		}

		delete(b.pending, blk.ToolUseID)

		if blk.IsError {
			b.rec.Failures++
			b.failed[call.name+"\x00"+call.input] = struct{}{}
		}

		switch call.name {
		case toolAsk:
			b.answers(e.ToolUseResult)
		case toolBash:
			b.output(&call, resultText(blk.Content))
		}
	}
}

func (b *recordBuilder) answers(raw json.RawMessage) {
	var res struct {
		Answers map[string]json.RawMessage `json:"answers"`
	}
	if json.Unmarshal(raw, &res) != nil {
		return
	}

	for _, question := range slices.Sorted(maps.Keys(res.Answers)) {
		b.rec.Answers = append(b.rec.Answers, Answer{
			Question: clipBytes(question, requestLimit),
			Answer:   clipBytes(strings.Join(contentStrings(res.Answers[question]), ", "), requestLimit),
		})
	}
}

func (b *recordBuilder) output(call *pendingCall, text string) {
	rule := PRSeen
	if prCreate.MatchString(call.command) {
		rule = PRCreated
	}

	for _, url := range prURL.FindAllString(text, -1) {
		b.pr(url, rule)
	}

	for _, m := range gitCommit.FindAllStringSubmatch(text, -1) {
		b.commit(m[1])
	}

	for _, m := range gitPush.FindAllStringSubmatch(text, -1) {
		b.commit(m[1])
	}
}

func (b *recordBuilder) commit(sha string) {
	if !slices.Contains(b.rec.Commits, sha) {
		b.rec.Commits = append(b.rec.Commits, sha)
	}
}

func (b *recordBuilder) finish() Record {
	for _, url := range slices.Sorted(maps.Keys(b.prs)) {
		b.rec.PRs = append(b.rec.PRs, PRRef{URL: url, Rule: b.prs[url]})
	}

	if len(b.rec.ToolCalls) == 0 {
		b.rec.ToolCalls = nil
	}

	return b.rec
}

func clipBytes(text string, limit int) string {
	if len(text) <= limit {
		return text
	}

	return strings.ToValidUTF8(text[:limit], "") + "…"
}
