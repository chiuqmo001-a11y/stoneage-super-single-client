package battle

import "testing"

func TestCustomRingMagicMultiplier(t *testing.T) {
	tests := []struct {
		id   int
		want int
	}{
		{301, 300},
		{306, 300},
		{307, 300},
		{312, 300},
		{313, 300},
		{318, 300},
		{319, 300},
		{324, 300},
		{325, 500},
		{300, 0},
		{326, 0},
	}
	for _, tt := range tests {
		if got := customRingMagicMultiplier(tt.id); got != tt.want {
			t.Errorf("customRingMagicMultiplier(%d) = %d, want %d", tt.id, got, tt.want)
		}
	}
}
