package modelout

import (
	"context"
	"strconv"
	"strings"
	"unicode"

	"github.com/jackc/pgx/v5"

	"github.com/taktekhq/lebanese-legislation/db"
)

// TitlesEn loads db/titles_en.tsv into legislation_title_en: an unofficial
// English rendering of each text's subject line (law id, title, model). A
// row for a text not in laws, an empty title, or a title that still holds
// Arabic letters is noted and left out; em and en dashes become plain
// hyphens, the house style.
//
// A title written for a scanned text goes to the Centre's text once the
// Centre has published it (legislation_alias), unless that text has a title
// of its own: by 29 Dec 2026 the Centre had published 969 texts we first read
// from the Gazette, and their English titles would have gone with the scans.
func TitlesEn(ctx context.Context, conn *pgx.Conn, laws map[int]bool, note func(string, ...any)) error {
	alias := map[int]int{}
	arows, err := conn.Query(ctx, `SELECT id, law_id FROM legislation_alias`)
	if err != nil {
		return err
	}
	for arows.Next() {
		var id, law int
		if err := arows.Scan(&id, &law); err != nil {
			arows.Close()
			return err
		}
		alias[id] = law
	}
	if err := arows.Err(); err != nil {
		return err
	}
	return copyRows(ctx, conn, "legislation_title_en", []string{"law_id", "title_en", "model"},
		titleRows(db.TitlesEn, laws, alias, note))
}

// titleRows is legislation_title_en's rows from the file: each text's own
// title first, then the titles that follow an alias to a text without one.
func titleRows(tsv string, laws map[int]bool, alias map[int]int, note func(string, ...any)) [][]any {
	var rows, carried [][]any
	seen := map[int]bool{}
	for i, ln := range strings.Split(tsv, "\n") {
		if i == 0 || strings.TrimSpace(ln) == "" {
			continue
		}
		f := strings.Split(ln, "\t")
		id, err := strconv.Atoi(f[0])
		if len(f) != 3 || err != nil {
			note("titles_en.tsv line %d unreadable", i+1)
			continue
		}
		title := cleanTitleEn(f[1])
		if to, ok := alias[id]; ok && title != "" && !laws[id] && laws[to] {
			carried = append(carried, []any{to, title, strings.TrimSpace(f[2])})
			continue
		}
		if title == "" || seen[id] || !laws[id] {
			note("titles_en.tsv line %d (text %d) skipped: empty, repeated or no such text", i+1, id)
			continue
		}
		seen[id] = true
		rows = append(rows, []any{id, title, strings.TrimSpace(f[2])})
	}
	for _, r := range carried {
		if id := r[0].(int); !seen[id] {
			seen[id] = true
			rows = append(rows, r)
		}
	}
	return rows
}

// cleanTitleEn tidies a model's English title: dashes in the house style,
// one line, no Arabic letters. It returns "" for a title it will not show.
func cleanTitleEn(s string) string {
	s = strings.NewReplacer("—", " - ", "–", "-", "\t", " ", "\n", " ", "\r", " ").Replace(s)
	s = strings.Join(strings.Fields(s), " ")
	for _, c := range s {
		if unicode.Is(unicode.Arabic, c) {
			return ""
		}
	}
	return s
}
