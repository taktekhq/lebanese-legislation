package modelout

import (
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/taktekhq/lebanese-legislation/db"
)

func TestCleanTitleEn(t *testing.T) {
	for in, want := range map[string]string{
		"Amending the decision — on fees": "Amending the decision - on fees",
		"  Two   spaces\tand a tab ":      "Two spaces and a tab",
		"Court decisions":                 "Court decisions",
		"Decision on القرار":              "",
		"":                                "",
	} {
		if got := cleanTitleEn(in); got != want {
			t.Errorf("cleanTitleEn(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestTitlesEnFile checks the shipped file is the shape the loader reads: a
// header, then law id, title, model; ids once each. Titles with Arabic letters
// or dashes are cleaned or dropped by the loader, not rejected here.
func TestTitlesEnFile(t *testing.T) {
	lines := strings.Split(strings.TrimRight(db.TitlesEn, "\n"), "\n")
	if lines[0] != "law_id\ttitle_en\tmodel" {
		t.Fatalf("header: %q", lines[0])
	}
	seen := map[string]bool{}
	for i, ln := range lines[1:] {
		f := strings.Split(ln, "\t")
		if len(f) != 3 {
			t.Fatalf("line %d: %d columns", i+2, len(f))
		}
		if _, err := strconv.Atoi(f[0]); err != nil || seen[f[0]] {
			t.Fatalf("line %d: bad or repeated id %q", i+2, f[0])
		}
		seen[f[0]] = true
		if f[1] == "" || f[2] == "" {
			t.Fatalf("line %d: empty field", i+2)
		}
	}
}

// A scanned text the Centre has since published: its English title goes to
// the Centre's text, unless that text has a title of its own.
func TestTitleRowsFollowAnAlias(t *testing.T) {
	const tsv = "law_id\ttitle_en\tmodel\n" +
		"2000000007\tOn the scan the Centre has since published\tsonnet\n" + // before its target's own row
		"100\tOn something else\tsonnet\n" +
		"300\tThe Centre's own title\tsonnet\n" +
		"2000000001\tOn the reform of banks\tsonnet\n" +
		"2000000002\tStill only a scan\tsonnet\n" +
		"2000000009\tA scan of a text that is gone\tsonnet\n"
	laws := map[int]bool{100: true, 200: true, 300: true, 2000000002: true}
	alias := map[int]int{2000000001: 200, 2000000007: 300, 2000000009: 999}
	var notes []string
	rows := titleRows(tsv, laws, alias, func(f string, a ...any) { notes = append(notes, fmt.Sprintf(f, a...)) })
	got := map[int]string{}
	for _, r := range rows {
		if _, dup := got[r[0].(int)]; dup {
			t.Errorf("text %d has two titles", r[0])
		}
		got[r[0].(int)] = r[1].(string)
	}
	want := map[int]string{100: "On something else", 200: "On the reform of banks",
		300: "The Centre's own title", 2000000002: "Still only a scan"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("titles %v, want %v", got, want)
	}
	if len(notes) != 1 || !strings.Contains(notes[0], "2000000009") {
		t.Errorf("notes %v, want one for the text that is gone", notes)
	}
}
