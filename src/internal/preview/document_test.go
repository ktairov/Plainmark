package preview

import (
	"github.com/egoist/mygo/ui/markdown/parser"
	"strings"
	"testing"
)

func TestMetadataAndTableConventionsPreserveSourceLines(t *testing.T) {
	src := "---\ntitle: Hidden\n---\n<!-- private\ncomment -->\n# Visible --- heading\n\n| Notes |\n| --- |\n| <ul><li>One</li><li>**Two**</li></ul> |\n\n```html\n<!-- code comment -->\n```"
	got := Clean(src)
	if strings.Contains(got, "title: Hidden") || strings.Contains(got, "private") || !strings.Contains(got, "Visible — heading") || !strings.Contains(got, "• One<br>• **Two**") || !strings.Contains(got, "<!-- code comment -->") {
		t.Fatal(got)
	}
	if strings.Count(src, "\n") != strings.Count(got, "\n") {
		t.Fatal("line mapping changed")
	}
}

func TestBreakTagsAreLiteralOutsideTables(t *testing.T) {
	source := "4. Таблица с переносами (используя <br>)\n" +
		"5. Another spelling (<BR />).\n\n" +
		"First line.  \nSecond line. Code: `<br>`. Escaped: &lt;br&gt;.\n\n" +
		"| Question |\n| --- |\n| First?<br>Second?<BR />Third? |\n\n" +
		"```html\nExample <br>\n```\n"
	want := strings.Replace(source, "(используя <br>)", "(используя &lt;br&gt;)", 1)
	want = strings.Replace(want, "(<BR />)", "(&lt;BR /&gt;)", 1)
	if got := Clean(source); got != want {
		t.Fatalf("unexpected break-tag preparation:\n%s", got)
	}
	if len(Prepare(Clean(source), "<br>", 0, nil).Matches) != 4 {
		t.Fatal("literal break tags are missing from visible-text search")
	}
}
func TestSearchVisibleTextAcrossFormattingAndLockedBlocks(t *testing.T) {
	src := Clean("# Heading\n\nSome **bold** text, [label](https://hidden.example).\n\n```encrypted\nenc:v1:secret\n```\n")
	got := Prepare(src, "bold text", 0, nil)
	if len(got.Matches) != 1 || !strings.Contains(got.Markdown, "**<mark><u>bold</u></mark>**<mark><u> text</u></mark>") {
		t.Fatalf("%+v %s", got.Matches, got.Markdown)
	}
	if len(Prepare(src, "hidden.example", 0, nil).Matches) != 0 || len(Prepare(src, "secret", 0, nil).Matches) != 0 {
		t.Fatal("searched hidden destination or ciphertext")
	}
	unlocked := map[string]string{"enc:v1:secret": "**opened** [text](https://private.example)"}
	opened := Prepare(src, "opened text", 0, unlocked)
	if len(opened.Matches) != 1 || opened.Markdown != src {
		t.Fatal("did not index formatted unlocked text without altering the outer document")
	}
	if len(Prepare(src, "private.example", 0, unlocked).Matches) != 0 {
		t.Fatal("searched a hidden destination inside unlocked Markdown")
	}
}
func TestSearchUnicodeAndActiveBlock(t *testing.T) {
	src := Clean("# Заголовок\n\nКириллица **КИРИЛЛИЦА**.\n\n- First\n- Second\n")
	got := Prepare(src, "кириллица", 1, nil)
	if len(got.Matches) != 2 {
		t.Fatal(got.Matches)
	}
	d := parser.Parse(got.Markdown)
	i := BlockAtLine(d, got.Markdown, 6)
	if i < 0 || d.Block(i).Kind != parser.Paragraph {
		t.Fatal("did not choose nested paragraph")
	}
}

func TestAutolinkSearchKeepsLinkAndMathTypography(t *testing.T) {
	src := Clean("https://example.com and $x--y$\n")
	if !strings.Contains(src, `\(x--y\)`) {
		t.Fatal("typography changed formula", src)
	}
	got := Prepare(src, "example", 0, nil)
	d := parser.Parse(got.Markdown)
	links := 0
	for i := 1; i < d.Len(); i++ {
		for _, n := range d.Inlines(i) {
			if n.Kind == parser.Link {
				links++
			}
		}
	}
	if links != 1 || len(got.Matches) != 1 {
		t.Fatal("search broke autolink", got)
	}
}

func TestCleanAppliesContextualTypographicDashes(t *testing.T) {
	tests := []struct{ source, want string }{
		{"# Реформы 1990--х годов", "# Реформы 1990-х годов"},
		{"### Как могла выглядеть «правильная» программа реформ 1990\u2011\u2011х годов", "### Как могла выглядеть «правильная» программа реформ 1990\u2011х годов"},
		{"1990-\u2011х, 1990\u2010\u2010Х и 1990\u2011х", "1990\u2011х, 1990\u2010Х и 1990\u2011х"},
		{"Keep a\u2011\u2011b and `1990\u2011\u2011х`.", "Keep a\u2011\u2011b and `1990\u2011\u2011х`."},
		{"1990--2000, **a---b** and (a -- b).", "1990–2000, **a—b** and (a – b)."},
		{"Already – and —, &ndash; and &mdash;; A -- B.", "Already – and —, &ndash; and &mdash;; A – B."},
		{"Say \\--- literally, or use --help; A --- B.", "Say \\--- literally, or use --help; A — B."},
		{"Plain ---- stays put.", "Plain ---- stays put."},
		{"First --- line\nSecond -- line\n\n---\n\nHeading\n---\n", "First — line\nSecond – line\n\n---\n\nHeading\n---\n"},
		{"| A | B |\n| --- | :---: |\n| 1--2 | First<br>Second --- conclusion |", "| A | B |\n| --- | :---: |\n| 1–2 | First<br>Second — conclusion |"},
		{"`a--b` and $a---b$ and x --- y\n\n```sh\ncommand --help\n```", "`a--b` and \\(a---b\\) and x — y\n\n```sh\ncommand --help\n```"},
		{"[a--b](https://example.test/a---b), https://example.test/a--b, <https://example.test/a---b>, a--b@example.test, a -- b.",
			"[a--b](https://example.test/a---b), https://example.test/a--b, <https://example.test/a---b>, a--b@example.test, a – b."},
		{"[a--b]\n\n[a--b]: https://example.test/a--b", "[a--b]\n\n[a--b]: https://example.test/a--b"},
	}
	for _, tt := range tests {
		if got := Clean(tt.source); got != tt.want {
			t.Errorf("Prepare(%q) = %q, want %q", tt.source, got, tt.want)
		}
	}
}

func TestPlainPreviewPreparationDoesNotCopyText(t *testing.T) {
	source := strings.Repeat("Plain paragraph without special markup.\n", 10000)
	if allocations := testing.AllocsPerRun(30, func() {
		if Clean(source) != source {
			t.Fatal("changed plain text")
		}
	}); allocations != 0 {
		t.Fatalf("plain preview preparation allocates: %.0f", allocations)
	}
}

func BenchmarkPreviewSearch2000Matches(b *testing.B) {
	source := strings.Repeat(strings.Repeat("ordinary text ", 12)+"needle\n\n", 2000)
	b.SetBytes(int64(len(source)))
	b.ReportAllocs()
	for b.Loop() {
		Prepare(source, "needle", 0, nil)
	}
}
