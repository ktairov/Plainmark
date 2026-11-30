package desktop

import (
	"os"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"plainmark/internal/session"
)

const tableExample = "| Семейство | Производитель | Применение | Пример |\n| --- | --- | --- | --- |\n" +
	"| **Микроконтроллеры общего назначения** | Texas Instruments | Встраиваемые устройства и датчики | Контроллер домашней автоматики |\n"

func TestPreviewTableFitsAndRefitsItsViewport(t *testing.T) {
	a, _ := workspaceApp(t)
	a.setDocument("table.md", []byte(tableExample))
	d := a.current()
	a.preferences.ContentFontSize = 20
	width := float32(600)
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Width(width).Height(700).Children(func() { a.preview(c, d) })
	}, 920, 750)
	check := func() ui.Rect {
		t.Helper()
		tt.Frame()
		tt.Frame()
		first, ok := tt.Find("Семейство")
		if !ok || first.H <= 0 {
			t.Fatalf("first column missing: %+v", first)
		}
		last, ok := tt.Find("Пример")
		if !ok || last.H <= 0 || last.X+last.W > width-60 {
			t.Fatalf("last column clipped: %+v, width=%v", last, width)
		}
		body, ok := tt.Find("Встраиваемые устройства и датчики")
		if !ok || body.H <= 33 {
			t.Fatalf("long cell did not wrap: %+v", body)
		}
		tt.Scroll(first.X+4, first.Y+4, 1000, 0)
		if after, _ := tt.Find("Семейство"); after.X != first.X {
			t.Fatalf("fitted table scrolls horizontally: %+v -> %+v", first, after)
		}
		return last
	}
	narrow := check()
	width = 800
	if wide := check(); wide.X <= narrow.X {
		t.Fatalf("columns did not grow with viewport: %+v -> %+v", narrow, wide)
	}
	width = 350
	tt.Frame()
	tt.Frame()
	first, _ := tt.Find("Семейство")
	tt.Scroll(first.X+4, first.Y+4, 1000, 0)
	if after, _ := tt.Find("Семейство"); after.X >= first.X {
		t.Fatal("table that cannot fit lost horizontal scrolling")
	}
	if d.Code.Buffer.String() != tableExample {
		t.Fatal("table rendering changed source")
	}
}

func TestPreviewTableRefitsWhenRowsAreAdded(t *testing.T) {
	a, _ := workspaceApp(t)
	source := "| Семейство | Производитель | Особенности |\n| --- | --- | --- |\n" +
		"| AVR | Microchip | " + strings.Repeat("Описание устройства и его особенностей. ", 4) + " |\n"
	a.setDocument("table.md", []byte(source))
	d := a.current()
	a.preferences.ContentFontSize = 20
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Width(600).Height(700).Children(func() { a.preview(c, d) })
	}, 920, 750)
	tt.Frame()
	source += "| **NXP LPC и i.MX RT** | Nordic Semiconductor | Ещё описание |\n"
	d.Code.Buffer.Set(source)
	tt.Frame()
	tt.Frame()
	header, ok := tt.Find("Семейство")
	if !ok || header.H == 0 {
		t.Fatal("updated table missing")
	}
	tt.Scroll(header.X+4, header.Y+4, 1000, 0)
	if after, _ := tt.Find("Семейство"); after.X != header.X {
		t.Fatal("new rows left old, scrollable column widths")
	}
}

func TestPreviewTableRefitsForWindowAndSplit(t *testing.T) {
	a, _ := workspaceApp(t)
	a.setDocument("table.md", []byte(tableExample))
	d := a.current()
	d.Tab.Mode = session.Preview
	a.sidebarVisible = false
	a.preferences.ContentFontSize = 20
	tt := ui.NewTester(a.view, 1220, 850)
	check := func() {
		t.Helper()
		tt.Frame()
		tt.Frame()
		first, ok := tt.Find("Семейство")
		if !ok || first.H <= 0 {
			t.Fatal("first column missing")
		}
		last, ok := tt.Find("Пример")
		if !ok || last.H <= 0 || last.W <= 0 {
			t.Fatalf("last column missing: %+v", last)
		}
		tt.Scroll(first.X+4, first.Y+4, 1000, 0)
		if after, _ := tt.Find("Семейство"); after.X != first.X {
			t.Fatal("fitted table scrolls after mode/size change")
		}
	}
	check()
	tt.SetSize(940, 760)
	check()
	tt.SetSize(1220, 850)
	d.Tab.Mode = session.Split
	check()
	a.ratio = 40
	check()
	if dir := os.Getenv("PLAINMARK_SNAPSHOTS"); dir != "" {
		saveFrame(t, tt, dir, "table-split-fitted.png")
	}
}

func TestPreviewTableSearchBreaksAndLinks(t *testing.T) {
	a, _ := workspaceApp(t)
	source := "Mention <br> literally.\n\n| Item | Notes |\n| --- | --- |\n| [Child](folder/child.md) | First needle<br>Second needle |\n"
	a.setDocument("a.md", []byte(source))
	d := a.current()
	d.Tab.Mode = session.Preview
	d.FindOpen, d.Query = true, "needle"
	tt := ui.NewTester(a.view, 1100, 700)
	tt.Frame()
	if len(d.Matches) != 2 || !tt.HasText("Mention <br> literally.") {
		t.Fatalf("search or literal break rendering failed: %v %q", d.Matches, tt.Texts())
	}
	cell, ok := tt.Find("First needle\nSecond needle")
	if !ok || cell.H < 40 {
		t.Fatalf("table break did not create a new line: %+v", cell)
	}
	if err := tt.Click("Next"); err != nil || d.Match != 1 {
		t.Fatalf("table search navigation: %v, match=%d", err, d.Match)
	}
	if dir := os.Getenv("PLAINMARK_SNAPSHOTS"); dir != "" {
		saveFrame(t, tt, dir, "table-search-breaks.png")
	}
	if err := tt.Click("Child"); err != nil {
		t.Fatal(err)
	}
	if a.current().Tab.Note.Path != "folder/child.md" {
		t.Fatal("fitted table lost relative-link handler")
	}
}

func TestPreviewTablePreservesDocumentReferences(t *testing.T) {
	a, _ := workspaceApp(t)
	a.setDocument("a.md", []byte("| Item | Notes |\n| --- | --- |\n| [Child][target] | Note[^1] |\n\n[target]: folder/child.md\n\n[^1]: Footnote outside table\n"))
	d := a.current()
	d.Tab.Mode = session.Preview
	tt := ui.NewTester(a.view, 1100, 700)
	tt.Frame()
	if !tt.HasText("Footnote outside table") {
		t.Fatal("document-wide footnote lost")
	}
	if err := tt.Click("Child"); err != nil {
		t.Fatal(err)
	}
	if a.current().Tab.Note.Path != "folder/child.md" {
		t.Fatal("reference link lost document-wide definition")
	}
}

func TestFittedTableCopiesMarkdown(t *testing.T) {
	a, _ := workspaceApp(t)
	a.setDocument("table.md", []byte("| Column A | Column B |\n| --- | --- |\n| **Bold body** | Last cell |\n"))
	d := a.current()
	d.Tab.Mode = session.Preview
	tt := ui.NewTester(a.view, 1100, 700)
	tt.Frame()
	first, _ := tt.Find("Column A")
	last, _ := tt.Find("Last cell")
	tt.Press(first.X+1, first.Y+first.H/2)
	tt.Move(last.X+last.W-1, last.Y+last.H/2)
	tt.Release(last.X+last.W-1, last.Y+last.H/2)
	tt.Key(ui.Cmd|ui.Shift, ui.KeyC)
	if copied := tt.Clipboard(); !strings.Contains(copied, "**Bold body**") || !strings.Contains(copied, "|") {
		t.Fatalf("table Markdown/formatting lost when copying: %q", copied)
	}
}
