package mathrender

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

func TestBaselineAndBoundedCache(t *testing.T) {
	r, err := New()
	if err != nil {
		t.Fatal(err)
	}
	f, err := r.Render(`\frac{x_i}{2}`, 18, false)
	if err != nil {
		t.Fatal(err)
	}
	if f.Width <= 0 || f.Height <= 0 || f.Depth <= 0 {
		t.Fatalf("invalid inline metrics: %+v", f)
	}
	w, h := f.SVG.Size()
	if abs(w-f.Width) > .01 || abs(h-f.Height-f.Depth) > .01 {
		t.Fatal("SVG does not match baseline metrics")
	}
	again, err := r.Render(`\frac{x_i}{2}`, 18, false)
	if err != nil {
		t.Fatal(err)
	}
	if again.SVG != f.SVG {
		t.Fatal("cache did not reuse geometry")
	}
	r.capacity = 2
	for _, src := range []string{"a", "b", "c"} {
		if _, err = r.Render(src, 18, false); err != nil {
			t.Fatal(err)
		}
	}
	if len(r.cache) != 2 || r.order.Len() != 2 {
		t.Fatal("cache is not bounded")
	}
}

func TestFormulaScrollbarClearsInk(t *testing.T) {
	r, err := New()
	if err != nil {
		t.Fatal(err)
	}
	const tex = `S = a+b+c+d+e+f+g+h+i+j+k+l+m+n+o+p`
	f, err := r.Render(tex, 24, true)
	if err != nil {
		t.Fatal(err)
	}
	var opts markdown.Options
	r.Configure(&opts, ui.Hex("#000000"), 24)
	tt := ui.NewTester(func(c *ui.Context) {
		theme := *c.Theme()
		theme.Scrollbar = ui.Hex("#ff00ff")
		c.SetTheme(&theme)
		ui.Column(c).Fill().Background(ui.Hex("#ffffff")).Children(func() {
			opts.Math(c, tex)
		})
	}, 150, 100)
	tt.Move(10, 4)
	img := tt.Image()
	firstThumbY := -1
	for y := 0; y < img.Bounds().Dy() && firstThumbY < 0; y++ {
		for x := 0; x < img.Bounds().Dx(); x++ {
			p := img.RGBAAt(x, y)
			if p.R > 200 && p.G < 100 && p.B > 200 {
				firstThumbY = y
				break
			}
		}
	}
	if firstThumbY < 0 || float32(firstThumbY) < f.Height+f.Depth {
		t.Fatalf("scroll thumb starts at %d, want it below the %.1f-pixel formula", firstThumbY, f.Height+f.Depth)
	}
}

func abs(f float32) float32 {
	if f < 0 {
		return -f
	}
	return f
}

func TestContinuedFractionsAndCaseRowSpacing(t *testing.T) {
	r, err := New()
	if err != nil {
		t.Fatal(err)
	}
	for _, display := range []bool{false, true} {
		f, err := r.Render(`\sqrt{2}=1+\cfrac{1}{2+\cfrac{1}{2+\cfrac{1}{2+\cdots}}}`, 18, display)
		if err != nil || f.SVG == nil {
			t.Fatalf("Continued fraction did not render (display %v): %v", display, err)
		}
	}
	base, err := r.Render(`F(x)=\begin{cases}0 & x<0 \\ 1 & x\ge0\end{cases}`, 18, true)
	if err != nil {
		t.Fatal(err)
	}
	spaced, err := r.Render(`F(x)=\begin{cases}0 & x<0 \\[6pt] 1 & x\ge0\end{cases}`, 18, true)
	if err != nil {
		t.Fatal(err)
	}
	// A taller brace can be slightly wider, but the length must not become text.
	if abs(base.Width-spaced.Width) > 2 || abs((spaced.Height+spaced.Depth)-(base.Height+base.Depth)-6) > 0.1 {
		t.Fatalf("Expected six extra points of vertical spacing: base %v, spaced %v", base, spaced)
	}
}

func TestTallBracesAreContinuous(t *testing.T) {
	r, err := New()
	if err != nil {
		t.Fatal(err)
	}
	for _, tex := range []string{
		`\left\{\phantom{\rule{1pt}{110pt}}\right.`,
		`\left.\phantom{\rule{1pt}{110pt}}\right\}`,
	} {
		f, err := r.Render(tex, 24, true)
		if err != nil {
			t.Fatal(err)
		}
		tt := ui.NewTester(func(c *ui.Context) {
			ui.Column(c).Fill().Background(ui.Hex("#ffffff")).Children(func() {
				ui.Icon(c, f.SVG).Size(f.Width, f.Height+f.Depth).TextColor(ui.Hex("#000000"))
			})
		}, int(f.Width)+2, int(f.Height+f.Depth)+2)
		img := tt.Image()
		first, last, inkRows := -1, -1, 0
		for y := 0; y < img.Bounds().Dy(); y++ {
			for x := 0; x < img.Bounds().Dx(); x++ {
				if img.RGBAAt(x, y).R < 192 {
					if first < 0 {
						first = y
					}
					last, inkRows = y, inkRows+1
					break
				}
			}
		}
		if inkRows < 110 || inkRows != last-first+1 {
			t.Errorf("%s: brace has %d painted rows between %d and %d", tex, inkRows, first, last)
		}
	}
}
