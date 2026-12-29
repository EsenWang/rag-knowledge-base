package cohererank

import "testing"

func TestRankMetering(t *testing.T) {
	for raw, want := range map[string]int64{
		`{"meta":{"billed_units":{"input_tokens":12},"tokens":{"input_tokens":19}}}`: 12,
		`{"meta":{"tokens":{"input_tokens":9}}}`:                                     9,
		`{"usage":{"prompt_tokens":7}}`:                                              7,
	} {
		if got := rankUsage([]byte(raw)); got == nil || got.Input != want {
			t.Fatalf("expected %d, got %v", want, got)
		}
	}
	if rankUsage([]byte("[]")) != nil {
		t.Fatal("no usage on bare array")
	}
}
