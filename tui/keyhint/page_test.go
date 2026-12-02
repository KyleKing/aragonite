package keyhint_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/kyleking/aragonite/tui/keyhint"
)

// A column's prose belongs under the descriptions it annotates: at the
// margin it is indistinguishable from a heading, which is the ugliness the
// indent exists to keep out.
func TestColumnWritesProseUnderTheDescriptions(t *testing.T) {
	t.Parallel()

	got := keyhint.Column(plain, []keyhint.Hint{
		{What: "moving", Head: true},
		{Key: "shift+tab", What: "and back"},
		{What: "the same key takes a reaction back"},
	}, 60)

	prose := strings.Index(got[2], "the same")
	what := strings.Index(got[1], "and back")
	if prose != what {
		t.Errorf("the prose sits at column %d and the descriptions at %d:\n%s",
			prose, what, strings.Join(got, "\n"))
	}
}

// At walks into the page a prefix key opens. A leaf opens nothing, and a key
// the page does not have opens nothing either: both leave the path dead rather
// than answering some other page.
func TestAt_WalksAPathIntoNestedPages(t *testing.T) {
	t.Parallel()

	folds := []keyhint.Hint{{Key: "a", What: "all"}, {Key: "i", What: "invert"}}
	name := []keyhint.Hint{{Key: "n", What: "name"}}
	root := []keyhint.Hint{
		{Key: "j", What: "down"},
		{Key: "e", What: "empty", Kids: []keyhint.Hint{}},
		{Key: "z", What: "folds", Kids: folds},
		{Key: "g", What: "go", Kids: []keyhint.Hint{{Key: "f", What: "file", Kids: name}}},
		// A leaf sharing a later prefix's key does not hide the prefix.
		{Key: "m", What: "mark"},
		{Key: "m", What: "marks", Kids: folds[:1]},
	}

	tests := []struct {
		name string
		path []string
		want []keyhint.Hint
		ok   bool
	}{
		{name: "no path is the root", path: nil, want: root, ok: true},
		{name: "one level", path: []string{"z"}, want: folds, ok: true},
		{name: "two levels", path: []string{"g", "f"}, want: name, ok: true},
		{name: "a prefix after a leaf of the same key", path: []string{"m"}, want: folds[:1], ok: true},
		{name: "a leaf", path: []string{"j"}},
		{name: "an empty page is a leaf", path: []string{"e"}},
		{name: "a missing key", path: []string{"x"}},
		{name: "past a leaf", path: []string{"z", "a", "a"}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, ok := keyhint.At(root, tc.path)
			if ok != tc.ok || !reflect.DeepEqual(got, tc.want) {
				t.Errorf("At(%v) = %v, %v, want %v, %v", tc.path, got, ok, tc.want, tc.ok)
			}
		})
	}
}
