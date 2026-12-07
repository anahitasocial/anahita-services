package focal

import "testing"

func TestAPointIsKeptAndReadBack(t *testing.T) {
	cases := map[string]Point{
		"":           {},
		"0.5,-0.25":  {X: 0.5, Y: -0.25},
		"-1,1":       {X: -1, Y: 1},
		"1,0":        {X: 1},
		" 0.3 , 0.1": {X: 0.3, Y: 0.1},
		"2,0":        {},
		"a,b":        {},
		"0.5":        {},
		"NaN,0":      {},
	}
	for kept, want := range cases {
		if got := Parse(kept); got != want {
			t.Errorf("Parse(%q) = %v, want %v", kept, got, want)
		}
	}

	for _, p := range []Point{{}, {X: 0.5, Y: -0.25}, {X: -1, Y: 1}} {
		if got := Parse(p.String()); got != p {
			t.Errorf("Parse(%q) = %v, want %v", p.String(), got, p)
		}
	}
}

func TestAPairIsChecked(t *testing.T) {
	if p, ok := FromPair(nil); !ok || !p.Middle() {
		t.Errorf("nothing sent should be the middle")
	}
	if p, ok := FromPair([]float64{0.123, -0.987}); !ok || p != (Point{X: 0.12, Y: -0.99}) {
		t.Errorf("FromPair rounds to two decimals, got %v", p)
	}
	for _, bad := range [][]float64{{0.5}, {0, 0, 0}, {1.01, 0}, {0, -1.5}} {
		if _, ok := FromPair(bad); ok {
			t.Errorf("FromPair(%v) should be refused", bad)
		}
	}
	if (Point{}).Pair() != nil {
		t.Errorf("the middle is sent as nothing")
	}
	if got := (Point{X: 0.5, Y: 0.5}).Pair(); len(got) != 2 || got[0] != 0.5 {
		t.Errorf("Pair() = %v", got)
	}
}
