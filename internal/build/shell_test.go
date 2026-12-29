package build

import (
	"testing"
	"time"

	"github.com/taktekhq/lebanese-legislation/internal/parse"
)

// Decree 823/2025 as the Centre published it: its articles, and no wording.
func TestShellKey(t *testing.T) {
	n, fr, empty := 823, "Texte", " "
	issued := time.Date(2025, 8, 5, 0, 0, 0, 0, time.UTC)
	law := &parse.Law{ID: 333778, Kind: "مرسوم", NumberInt: &n, IssuedOn: &issued}
	text := func(as ...parse.Article) *parse.LawText { return &parse.LawText{Articles: as} }

	key, ok := shellKey(lawDoc{law: law, text: text(parse.Article{Number: "1"}, parse.Article{Number: "2", TextAr: " \n", TextFr: &empty})})
	if !ok || key != "مرسوم|823|2025" {
		t.Errorf("a text with only empty articles: %q, %v", key, ok)
	}
	for name, d := range map[string]lawDoc{
		"one article has wording":    {law: law, text: text(parse.Article{Number: "1"}, parse.Article{Number: "2", TextAr: "نص"})},
		"one article has French":     {law: law, text: text(parse.Article{Number: "1", TextFr: &fr})},
		"one article is a picture":   {law: law, text: text(parse.Article{Number: "1", Images: []string{"https://example.org/1.png"}})},
		"no articles at all":         {law: law, text: text()},
		"the full text is not there": {law: law},
		"no number to match a scan":  {law: &parse.Law{ID: 1, Kind: "مرسوم", IssuedOn: &issued}, text: text(parse.Article{Number: "1"})},
		"no date to match a scan":    {law: &parse.Law{ID: 1, Kind: "مرسوم", NumberInt: &n}, text: text(parse.Article{Number: "1"})},
	} {
		if key, ok := shellKey(d); ok {
			t.Errorf("%s: set aside as %q", name, key)
		}
	}
}
