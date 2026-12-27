package icon

import "testing"

func TestPlainMarksNeedNoSpecialFont(t *testing.T) {
	for r, p := range plain {
		if !Is(r) || Is(p) {
			t.Errorf("%U has %U as its counterpart", r, p)
		}
	}
	for _, c := range []struct{ in, want rune }{{Passed, '✓'}, {Home, ' '}, {'a', 'a'}, {'█', '█'}, {'\U0001cd00', '\U0001cd00'}} {
		if got, _ := Plain(c.in); got != c.want {
			t.Errorf("Plain(%U) = %U", c.in, got)
		}
	}
}
