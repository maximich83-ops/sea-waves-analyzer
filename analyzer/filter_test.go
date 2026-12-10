package analyzer

import (
	"reflect"
	"testing"
)

func TestGreaterThan(t *testing.T) {
	heights := []float64{7.8, 1.1, 8.2, 3.2, 7.9, 0.2, 8.1, 1.1, 3.4, 10.6}
	tests := []struct {
		name  string
		limit float64
		want  []float64
	}{
		{"several above", 8, []float64{8.2, 8.1, 10.6}},
		{"equal value is not above", 10.6, []float64{}},
		{"all above", 0, heights},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := GreaterThan(heights, tt.limit); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("GreaterThan(%v) = %v, want %v", tt.limit, got, tt.want)
			}
		})
	}
}
