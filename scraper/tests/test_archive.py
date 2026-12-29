"""export and import against throwaway stores: no network.

    cd scraper && python3 -m unittest discover -s tests
"""
import contextlib
import io
import sqlite3
import tempfile
import unittest
from pathlib import Path

from ulscrape import cli
from ulscrape.net import content_hash
from ulscrape.store import Store

LAW = "https://legallaw.ul.edu.lb/Law.aspx?lawId={}&language=ar"


def page(doc_id, body="text", viewstate="a"):
    """A page as the site serves it: the ViewState differs on every fetch."""
    return (f'<html><title>Law {doc_id}</title><input id="__VIEWSTATE" value="{viewstate}" />'
            f"<p>{body} {doc_id}</p></html>").encode()


def fill(root, ids, **kw):
    store = Store(root)
    for doc_id in ids:
        raw = page(doc_id, **kw)
        store.record("law", doc_id, LAW.format(doc_id), True, raw,
                     content_hash(raw), 200, f"Law {doc_id}")
    store.commit()
    store.db.close()


def run(root, *argv):
    """Run ul-scrape; returns (exit code, stderr)."""
    err = io.StringIO()
    code = 0
    with contextlib.redirect_stderr(err):
        try:
            cli.main(["--data", str(root), "--quiet", *argv])
        except SystemExit as e:
            code = e.code
    return code, err.getvalue()


def tree(root):
    return {str(p.relative_to(root)): p.read_bytes()
            for p in sorted(Path(root).rglob("*")) if p.is_file()}


def docs(root):
    db = sqlite3.connect(Path(root) / "manifest.sqlite")
    rows = db.execute("SELECT doc_id, present, content_sha, blob_sha, first_seen,"
                      " n_versions FROM doc WHERE type='law'").fetchall()
    db.close()
    return {r[0]: r[1:] for r in rows}


class ArchiveTest(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.tmp = Path(tmp.name)
        self.store, self.archive = self.tmp / "store", self.tmp / "archive"
        fill(self.store, range(1, 41))
        self.assertEqual(run(self.store, "export", "--out", str(self.archive))[0], 0)
        self.before = tree(self.archive)

    def test_export_refuses_a_store_that_lost_its_pages(self):
        partial = self.tmp / "partial"
        fill(partial, range(1, 6))
        code, err = run(partial, "export", "--out", str(self.archive))
        self.assertEqual(code, 3)
        self.assertIn("law: 35 of 40 archived pages are not in the store", err)
        self.assertEqual(tree(self.archive), self.before)

    def test_export_refuses_a_store_without_the_type_at_all(self):
        empty = self.tmp / "empty"
        Store(empty).db.close()
        code, err = run(empty, "export", "--out", str(self.archive))
        self.assertEqual(code, 3)
        self.assertIn("law: 40 of 40", err)
        self.assertEqual(tree(self.archive), self.before)

    def test_export_removes_the_few_pages_the_site_dropped(self):
        store = Store(self.store)
        for doc_id in (7, 8):
            store.record("law", doc_id, LAW.format(doc_id), False, None, None, 200, "")
        store.commit()
        store.db.close()
        self.assertEqual(run(self.store, "export", "--out", str(self.archive))[0], 0)
        after = tree(self.archive)
        self.assertNotIn("law/0000/7.html", after)
        self.assertNotIn("law/0000/8.html", after)
        self.assertEqual(len(after), len(self.before) - 2)

    def test_max_removed_lets_a_real_mass_removal_through(self):
        partial = self.tmp / "partial"
        fill(partial, range(1, 6))
        code, _ = run(partial, "export", "--out", str(self.archive), "--max-removed", "100")
        self.assertEqual(code, 0)
        self.assertEqual(len([k for k in tree(self.archive) if k.endswith(".html")]), 5)

    def test_import_into_an_empty_store_exports_the_same_archive(self):
        rebuilt, again = self.tmp / "rebuilt", self.tmp / "again"
        code, err = run(rebuilt, "import", "--from", str(self.archive), "--complete")
        self.assertEqual(code, 0, err)
        self.assertEqual(run(rebuilt, "export", "--out", str(again))[0], 0)
        self.assertEqual(tree(again), self.before)
        # and the published archive is left exactly as it was
        self.assertEqual(run(rebuilt, "export", "--out", str(self.archive))[0], 0)
        self.assertEqual(tree(self.archive), self.before)
        db = sqlite3.connect(rebuilt / "manifest.sqlite")
        self.assertEqual(db.execute("SELECT complete, max_id FROM scan WHERE type='law'")
                         .fetchone(), (1, 40))
        db.close()

    def test_import_twice_changes_nothing(self):
        rebuilt = self.tmp / "rebuilt"
        run(rebuilt, "import", "--from", str(self.archive))
        first = docs(rebuilt)
        self.assertEqual(run(rebuilt, "import", "--from", str(self.archive))[0], 0)
        self.assertEqual(docs(rebuilt), first)

    def test_import_repairs_a_store_refilled_after_it_was_lost(self):
        # The refilled store: 1 to 5 fetched again and unchanged (new raw bytes,
        # same content), 6 changed on the site since, 7 probed and found absent,
        # 50 new. Everything else is missing.
        refilled = self.tmp / "refilled"
        fill(refilled, range(1, 6), viewstate="b")
        fill(refilled, [6], body="amended")
        fill(refilled, [50])
        store = Store(refilled)
        store.record("law", 7, LAW.format(7), False, None, None, 200, "")
        store.commit()
        store.db.close()
        archived = docs(self.store)
        newer = docs(refilled)[6]

        store = Store(refilled)  # the site moved to https since the archive was written
        store.db.execute("UPDATE doc SET url=replace(url, 'https:', 'http:')")
        store.commit()
        store.db.close()
        self.assertEqual(run(refilled, "export", "--out", str(self.archive))[0], 3)
        self.assertEqual(run(refilled, "import", "--from", str(self.archive))[0], 0)
        got = docs(refilled)
        self.assertEqual(sum(d[0] for d in got.values()), 41)
        for doc_id in (1, 5, 7, 40):  # the archive's copy, bytes and dates
            self.assertEqual(got[doc_id][:3], archived[doc_id][:3], doc_id)
        self.assertEqual(got[6][1:3], newer[1:3])  # the store's newer version stays
        self.assertEqual(got[6][4], 2)             # with the archived one as history

        self.assertEqual(run(refilled, "export", "--out", str(self.archive))[0], 0)
        after = tree(self.archive)
        changed = {k for k in self.before if after.get(k) != self.before[k]}
        self.assertEqual(changed, {"law.tsv", "law/0000/6.html"})
        self.assertEqual(set(after) - set(self.before), {"law/0000/50.html"})
        rows = lambda t: {l.split("\t")[0]: l for l in t["law.tsv"].decode().splitlines()}
        was, now = rows(self.before), rows(after)
        self.assertEqual({k for k in was if now[k] != was[k]}, {"6"})  # only its row moved

    def test_import_says_when_the_archive_checkout_is_incomplete(self):
        (self.archive / "law" / "0000" / "9.html").unlink()
        rebuilt = self.tmp / "rebuilt"
        code, _ = run(rebuilt, "import", "--from", str(self.archive), "--complete")
        self.assertIn("1 indexed pages have no file", str(code))
        db = sqlite3.connect(rebuilt / "manifest.sqlite")
        self.assertIsNone(db.execute("SELECT complete FROM scan WHERE type='law'").fetchone())
        db.close()


if __name__ == "__main__":
    unittest.main()
