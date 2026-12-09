package gost

import "testing"

func TestShouldLog(t *testing.T) {
	tr := &Tracer{slowMs: 100, logErrors: true}
	cases := []struct {
		name   string
		status string
		dur    float64
		want   bool
	}{
		{"fast ok", StatusOK, 10, false},
		{"slow ok", StatusOK, 200, true},
		{"exactly threshold", StatusOK, 100, true},
		{"fast error", StatusError, 5, true},
		{"slow error", StatusError, 200, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := tr.shouldLog(c.status, c.dur); got != c.want {
				t.Errorf("got %v, want %v", got, c.want)
			}
		})
	}

	off := &Tracer{slowMs: 100, logErrors: false}
	if off.shouldLog(StatusError, 5) {
		t.Error("errors must not be logged when LogErrors=false and duration is low")
	}
}
