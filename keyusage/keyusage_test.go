package keyusage_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/kyleking/aragonite/keyusage"
)

func keymap() keyusage.Keymap {
	return keyusage.Keymap{
		"review": {
			{Keys: []string{"j", "down"}, What: "line down"},
			{Keys: []string{"G"}, What: "bottom"},
			{Keys: []string{"m"}, What: "a state", Kids: []keyusage.Binding{
				{Keys: []string{"x"}, What: "skip"},
				{Keys: []string{"r"}, What: "ready"},
			}},
			{Keys: []string{"r"}, What: "ready verdict"},
			{Keys: []string{"F"}, What: "fixme"},
		},
		"queue": {
			{Keys: []string{"r"}, What: "reply"},
		},
	}
}

func record(t *testing.T, dir string, start time.Time, keys [][2]string) {
	t.Helper()

	now := start
	r := keyusage.Open("app", keyusage.WithDir(dir), keyusage.WithHost("h"),
		keyusage.WithClock(func() time.Time { now = now.Add(time.Minute); return now }))

	for _, k := range keys {
		r.Key(k[0], k[1])
	}

	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestRoundTrip(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	start := time.Date(2026, 10, 31, 23, 58, 0, 0, time.UTC)
	record(t, dir, start, [][2]string{
		{"review", "down"},
		{"review", "j"},
		{"review", "G"},
		{"review", "m"},
		{"review", "x"},
		{"review", "m"},
		{"review", "q"},
		{"review", "s"},
		{"review", "z"},
		{"queue", "x"},
		{"review", "s"},
		{"queue", "r"},
		{"elsewhere", "z"},
	})

	files, err := filepath.Glob(filepath.Join(dir, "*.jsonl"))
	if err != nil || len(files) != 2 {
		t.Fatalf("want a file per month, got %v (%v)", files, err)
	}

	km := keymap()

	u, err := keyusage.Load(dir, km)
	if err != nil {
		t.Fatal(err)
	}

	checkCounts(t, u)
	checkSignals(t, u, km, start)
	checkReport(t, u, km, start)
}

func checkCounts(t *testing.T, u keyusage.Usage) {
	t.Helper()

	for _, c := range []struct {
		ctx, path string
		want      int
	}{
		{"review", "j", 0},
		{"review", "G", 1},
		{"review", "m x", 1},
		{"review", "m r", 0},
		{"review", "F", 0},
		{"queue", "r", 1},
	} {
		if got := u.Stat(c.ctx, c.path).Count; got != c.want {
			t.Errorf("%s %q: got %d, want %d", c.ctx, c.path, got, c.want)
		}
	}
}

func checkSignals(t *testing.T, u keyusage.Usage, km keyusage.Keymap, start time.Time) {
	t.Helper()

	// Most frequent first, then by context and path.
	rows := u.Misses()
	misses := make([]string, 0, len(rows))
	for _, r := range rows {
		misses = append(misses, r.Ctx+":"+r.Path+"="+strconv.Itoa(r.Count))
	}

	if want := []string{"review:s=2", "queue:x=1", "review:m q=1", "review:z=1"}; !slices.Equal(misses, want) {
		t.Errorf("misses = %v, want %v", misses, want)
	}

	if u.Unmapped["elsewhere"] != 1 {
		t.Errorf("unmapped: %v", u.Unmapped)
	}

	for _, c := range []struct {
		at   time.Time
		path string
		want int
	}{
		{start, "F", 3},
		{start.AddDate(0, 0, 1), "m x", 0},
		{start.AddDate(0, 0, 8), "m x", 1},
		{start.AddDate(0, 0, 15), "m x", 2},
		{start.AddDate(0, 0, 29), "m x", 3},
	} {
		if got := u.Level("review", c.path, c.at); got != c.want {
			t.Errorf("level %q at %s: got %d, want %d", c.path, c.at, got, c.want)
		}
	}

	over := u.Overloads(km)
	if len(over) != 1 || over[0].Key != "r" || len(over[0].Uses) != 2 {
		t.Errorf("overloads: %+v", over)
	}
}

func checkReport(t *testing.T, u keyusage.Usage, km keyusage.Keymap, start time.Time) {
	t.Helper()

	var out bytes.Buffer
	if err := keyusage.Write(&out, u, km, start.AddDate(0, 0, 1)); err != nil {
		t.Fatal(err)
	}

	const want = `
never used (3)
  review  F    fixme
  review  m r  ready
  review  r    ready verdict

not used since 2026-11-01 (3)
  review  G    1  2026-10-31  bottom
  review  m x  1  2026-11-01  skip
  queue   r    1  2026-11-01  reply

pressed with nothing bound (4)
  review  s    2
  queue   x    1
  review  m q  1
  review  z    1

one key, different meanings (1)
  r  queue   1  reply
     review  0  ready verdict

contexts with no keymap (1)
  elsewhere  1
`

	if out.String() != want {
		t.Errorf("report:\n%s\nwant:\n%s", out.String(), want)
	}
}

func TestOpenOff(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv(keyusage.EnvVar("some-app"), "")

	if r := keyusage.Open("some-app"); r != nil {
		t.Fatal("no ~/Sync and no override should record nothing")
	}

	r := (*keyusage.Recorder)(nil)
	r.Key("x", "y")

	dir := t.TempDir()
	t.Setenv(keyusage.EnvVar("some-app"), dir)

	keyusage.Open("some-app").Key("ctx", "F")

	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 {
		t.Fatalf("override dir should hold one log, got %d (%v)", len(entries), err)
	}
}

func TestInvocations(t *testing.T) {
	t.Parallel()

	root := keyusage.Command{Name: "tool", Flags: []string{"--version"}, Subs: []keyusage.Command{
		{Name: "pr", Subs: []keyusage.Command{{Name: "view", Flags: []string{"--web", "--repo"}}}},
		{Name: "keys"},
	}}

	dir := t.TempDir()
	r := keyusage.Open("tool", keyusage.WithDir(dir), keyusage.WithHost("h"))

	// Only declared names are recorded, and a subcommand's name after a
	// positional argument is that argument's neighbor, not a subcommand.
	tests := []struct {
		want string
		args []string
	}{
		{args: []string{"pr", "view", "123", "--repo=secret/name", "--web"}, want: "tool pr view --repo --web"},
		{args: []string{"pr", "view", "--repo", "secret/name", "keys"}, want: "tool pr view --repo"},
		{args: []string{"--nope", "secret-path"}, want: "tool --nope"},
		{args: []string{"pr", "123", "view"}, want: "tool pr"},
		{args: []string{"keys", "-", "--", "--web"}, want: "tool keys"},
	}

	for _, tc := range tests {
		r.Invoke(root, tc.args)
	}

	if err := r.Close(); err != nil {
		t.Fatal(err)
	}

	log := filepath.Join(dir, "h-"+time.Now().Format("2006-01")+".jsonl")

	raw, err := os.ReadFile(log) //nolint:gosec // the test's temp dir
	if err != nil {
		t.Fatal(err)
	}

	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != len(tests) {
		t.Fatalf("logged %d lines for %d invocations:\n%s", len(lines), len(tests), raw)
	}

	for i, line := range lines {
		var e keyusage.Entry
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			t.Fatal(err)
		}

		if e.S != keyusage.CLI || e.E != keyusage.CLI || e.W != tests[i].want {
			t.Errorf("Invoke(%q) logged %+v, want %q", tests[i].args, e, tests[i].want)
		}
	}

	km := keyusage.Keymap{keyusage.CLI: keyusage.Commands(root)}

	u, err := keyusage.Load(dir, km)
	if err != nil {
		t.Fatal(err)
	}

	for path, want := range map[string]int{
		"tool pr view": 2, "tool pr view --repo": 2, "tool pr view --web": 1, "tool": 1, "tool keys": 1, "tool pr": 1,
	} {
		if got := u.Stat(keyusage.CLI, path).Count; got != want {
			t.Errorf("%q: got %d, want %d", path, got, want)
		}
	}

	if m := u.Misses(); len(m) != 1 || m[0].Path != "tool --nope" {
		t.Errorf("misses: %+v", m)
	}
}

// openFiles is every path this process holds open under dir, read from
// /proc, or false where the platform has no /proc to read.
func openFiles(t *testing.T, dir string) ([]string, bool) {
	t.Helper()

	fds, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		return nil, false
	}

	var held []string

	for _, fd := range fds {
		if target, err := os.Readlink("/proc/self/fd/" + fd.Name()); err == nil && strings.HasPrefix(target, dir) {
			held = append(held, target)
		}
	}

	return held, true
}

// A recorder names its file for the host and month, closes the old month's
// file when the month turns, and closes cleanly whether or not it wrote.
func TestRecorder_RollsAndClosesItsFiles(t *testing.T) {
	t.Parallel()

	if err := keyusage.Open("app", keyusage.WithDir(t.TempDir())).Close(); err != nil {
		t.Errorf("closing a recorder that never wrote: %v", err)
	}

	dir := t.TempDir()
	now := time.Date(2026, 10, 31, 23, 59, 0, 0, time.UTC)
	r := keyusage.Open("app", keyusage.WithDir(dir), keyusage.WithClock(func() time.Time { return now }))

	r.Key("review", "G")

	now = now.Add(2 * time.Minute)
	r.Key("review", "G")

	host, err := os.Hostname()
	if err != nil || host == "" {
		host = "unknown"
	}

	host, _, _ = strings.Cut(host, ".")
	october, november := filepath.Join(dir, host+"-2026-10.jsonl"), filepath.Join(dir, host+"-2026-11.jsonl")

	if held, ok := openFiles(t, dir); ok && !slices.Equal(held, []string{november}) {
		t.Errorf("open files after the month turned = %v, want only %s", held, november)
	}

	if err := r.Close(); err != nil {
		t.Fatal(err)
	}

	if err := r.Close(); err != nil {
		t.Errorf("a second Close: %v", err)
	}

	if held, ok := openFiles(t, dir); ok && len(held) != 0 {
		t.Errorf("files still open after Close: %v", held)
	}

	for _, path := range []string{october, november} {
		raw, err := os.ReadFile(path) //nolint:gosec // the test's temp dir
		if err != nil || strings.Count(string(raw), "\n") != 1 {
			t.Errorf("%s holds %q (%v), want one line", path, raw, err)
		}
	}
}
