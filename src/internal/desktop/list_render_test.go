package desktop

import (
	"fmt"
	"os"
	"testing"

	"github.com/egoist/mygo/ui"
	"plainmark/internal/session"
)

func TestOrderedListMarkersRefitAfterEditing(t *testing.T) {
	a, _ := workspaceApp(t)
	source := "8. Archives\n9. Compression\n"
	a.setDocument("lists.md", []byte(source))
	d := a.current()
	d.Tab.Mode = session.Preview
	a.preferences.ContentFontSize = 22
	tt := ui.NewTester(a.view, 1220, 1000)
	tt.Frame()
	source += "10. Permissions\n11. Monitoring\n\n---\n\n" +
		"98) Parent\n\n    99. Nested first\n    100. Nested second\n99) Another parent\n100) Last parent"
	d.Code.Buffer.Set(source)
	tt.Frame()
	for _, item := range []struct{ marker, label string }{
		{"9.", "Compression"}, {"10.", "Permissions"}, {"11.", "Monitoring"},
		{"99.", "Nested first"}, {"100.", "Nested second"}, {"100)", "Last parent"},
	} {
		marker, markerOK := tt.Find(item.marker)
		label, labelOK := tt.Find(item.label)
		if !markerOK || !labelOK || marker.H == 0 || marker.H != label.H || marker.Y != label.Y || marker.X+marker.W >= label.X {
			t.Errorf("%s must stay beside %q: %+v, %+v", item.marker, item.label, marker, label)
		}
	}
}

func TestOrderedListMarkersStayOnOneLine(t *testing.T) {
	for _, font := range []string{"system", "humanist", "serif", "mono"} {
		for _, size := range []int{13, 16, 22, 26} {
			t.Run(fmt.Sprintf("%s-size=%d", font, size), func(t *testing.T) {
				a, err := New()
				if err != nil {
					t.Fatal(err)
				}
				a.setDocument("lists.md", []byte("8. Item eight\n9. Item nine\n10. Item ten\n\n### Next section\n\n11. Item eleven\n12. Item twelve\n13. Item thirteen\n\n### Three digits\n\n99. Item ninety-nine\n100. Item one hundred\n\n### Nested\n\n- Group\n\n  9) Nested nine\n  10) Nested ten\n"))
				a.current().Tab.Mode = session.Preview
				a.preferences.ContentFontSize = size
				a.preferences.ReadingFont = font
				tt := ui.NewTester(a.view, 1220, 1500)
				tt.Frame()
				for marker, text := range map[string]string{"10.": "Item ten", "11.": "Item eleven", "12.": "Item twelve", "100.": "Item one hundred", "10)": "Nested ten"} {
					mark, ok := tt.Find(marker)
					if !ok {
						t.Fatalf("marker %q missing", marker)
					}
					content, ok := tt.Find(text)
					if !ok {
						t.Fatalf("item %q missing", text)
					}
					if mark.H > content.H+1 {
						t.Errorf("marker %q wraps: height %.1f, item height %.1f", marker, mark.H, content.H)
					}
				}
				if dir := os.Getenv("PLAINMARK_SNAPSHOTS"); dir != "" {
					saveFrame(t, tt, dir, fmt.Sprintf("ordered-lists-%s-%d.png", font, size))
				}
			})
		}
	}
}
