package tui

import "testing"

func TestGaugeKeepsExpectedMarkerInsideFilledShare(t *testing.T) {
	theme := darkTheme()
	expected := 25.0
	c := newCanvas(20, 1)
	drawGauge(c, 0, 0, 20, 75, &expected, theme.gaugeLow, theme)

	marker := c.cells[5]
	if marker.text != "█" {
		t.Fatalf("marker cell text = %q, want █", marker.text)
	}
	if !marker.style.bold || marker.style.fg != theme.fg {
		t.Fatalf("marker cell style = %+v, want bold theme.fg", marker.style)
	}
	if c.cells[4].style == marker.style {
		t.Fatalf("marker cell is indistinguishable from the filled share")
	}
}

func TestGaugeClampsExpectedMarkerAtRightEdge(t *testing.T) {
	theme := darkTheme()
	expected := 100.0
	c := newCanvas(20, 1)
	drawGauge(c, 0, 0, 20, 10, &expected, theme.gaugeLow, theme)

	marker := c.cells[19]
	if marker.text != "▏" {
		t.Fatalf("marker cell text = %q, want ▏", marker.text)
	}
	if !marker.style.bold || marker.style.fg != theme.fg {
		t.Fatalf("marker cell style = %+v, want bold theme.fg", marker.style)
	}
}
