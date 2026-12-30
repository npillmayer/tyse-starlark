package tysestar

import (
	"slices"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/tyse-api/compose"
)

// Only the script changes: 80 px fits a third of 300 px but not a quarter.
func TestLabelledPolicyOwnership(t *testing.T) {
	quarter := strings.Replace(labelledScript, "3 * natural", "4 * natural", 1)
	c := labelledCase{offer: 300, gap: 12, label: labelledWidths(40, 80), description: labelledWidths(90, 260)}
	for _, tc := range []struct {
		name, src string
		bounds    layout.IntrinsicWidths
		tracks    [2]float32
		height    float32
	}{
		{"third", labelledScript, labelledWidths(182, 352), [2]float32{80, 208}, 10},
		{"quarter", quarter, labelledWidths(90, 260), [2]float32{300, 300}, 32},
	} {
		t.Run(tc.name, func(t *testing.T) {
			exec, pair, p := c.bind(t, formatterModule(t, tc.src))
			p.checkIntrinsic(t, exec, pair, c.offer, tc.bounds)
			box, err := exec.Compose(t.Context(), pair, layout.ContainerRequest{Width: c.offer})
			want := []labelledCall{{p.inputs[0], tc.tracks[0]}, {p.inputs[1], tc.tracks[1]}}
			if info, ok := box.Info(); err != nil || !ok || info.Height != tc.height || !slices.Equal(p.laidOut, want) {
				t.Fatalf("box %+v, layouts %v, %v; want height %g, layouts %v", info, p.laidOut, err, tc.height, want)
			}
		})
	}
}

func TestLabelledAlternatingOffers(t *testing.T) {
	service := gentiumService(t)
	label := prepareParagraph(t, service, "Requires", 700)
	body := prepareParagraph(t, service, fixtureDescription, 400)
	cfg := compose.ExecutionConfig{Services: []*compose.LayoutService{service}}
	exec, pair := bindFormatter(t, formatterModule(t, labelledScript), cfg, label, body)
	measure := func(width float32, want layout.IntrinsicWidths) {
		t.Helper()
		got, err := exec.Intrinsic(t.Context(), pair, layout.ContainerRequest{Width: width})
		if err != nil || got != want {
			t.Fatalf("measure %g: %+v, %v; want %+v", width, got, err, want)
		}
	}
	layoutAt := func(width float32, lines [2]int) compose.Box {
		t.Helper()
		box, err := exec.Compose(t.Context(), pair, layout.ContainerRequest{Width: width})
		if err != nil {
			t.Fatal(err)
		}
		checkLabelledParagraphs(t, box, lines)
		return box
	}
	// Compose first, then deliberately offer the opposite arrangement at each measurement.
	row := layoutAt(360, [2]int{1, 3})
	measure(360, labelledWidths(200.76953125, 770.623046875))
	stack := layoutAt(220, [2]int{1, 4})
	measure(220, labelledWidths(112.12890625, 681.982421875))
	checkLabelledBox(t, layoutAt(360, [2]int{1, 3}), row)
	checkLabelledBox(t, layoutAt(220, [2]int{1, 4}), stack)
}

func TestLabelledIndependentExecutions(t *testing.T) {
	mod := formatterModule(t, labelledScript)
	// The larger gap leaves less than the 112 px description minimum.
	for _, tc := range []struct {
		name                 string
		gap, minimum, height float32
	}{
		{"row", 12, 200, 10}, {"stack", 60, 112, 80},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			factory, err := mod.TwoBlockFormatter()
			if err != nil {
				t.Fatal(err)
			}
			pair, err := compose.NewContainer("labelled", fixedItems(t)...)
			if err != nil {
				t.Fatal(err)
			}
			binding := compose.FormatterBinding{Container: pair, Callback: factory(tc.gap)}
			exec := testExecution(t, compose.ExecutionConfig{Formatters: []compose.FormatterBinding{binding}})
			req := layout.ContainerRequest{Width: 240}
			for range 4 {
				widths, err := exec.Intrinsic(t.Context(), pair, req)
				if err != nil || widths != labelledWidths(tc.minimum, tc.minimum) {
					t.Fatalf("gap %g: widths %+v, %v", tc.gap, widths, err)
				}
				box, err := exec.Compose(t.Context(), pair, req)
				if info, ok := box.Info(); err != nil || !ok || info.Height != tc.height {
					t.Fatalf("gap %g: box %+v, %v", tc.gap, info, err)
				}
			}
		})
	}
}
