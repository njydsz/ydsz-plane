package testmgmt

import "testing"

func TestIsValidResultStatus(t *testing.T) {
	valid := []string{
		ResultStatusPending,
		ResultStatusPass,
		ResultStatusFail,
		ResultStatusSkip,
		ResultStatusBlocked,
	}
	for _, s := range valid {
		if !IsValidResultStatus(s) {
			t.Errorf("expected %q to be valid", s)
		}
	}

	invalid := []string{"", "PASSED", "Pass", "pending ", "blocked\n", "unknown"}
	for _, s := range invalid {
		if IsValidResultStatus(s) {
			t.Errorf("expected %q to be invalid", s)
		}
	}
}

func TestSummarize(t *testing.T) {
	cases := []struct {
		name   string
		counts map[string]int
		want   RunSummary
	}{
		{
			name:   "empty",
			counts: map[string]int{},
			want:   RunSummary{},
		},
		{
			name: "mixed",
			counts: map[string]int{
				ResultStatusPass:    3,
				ResultStatusFail:    1,
				ResultStatusSkip:    2,
				ResultStatusBlocked: 1,
				ResultStatusPending: 4,
			},
			want: RunSummary{Total: 11, Pass: 3, Fail: 1, Skip: 2, Blocked: 1, Pending: 4},
		},
		{
			name:   "all_pending",
			counts: map[string]int{ResultStatusPending: 5},
			want:   RunSummary{Total: 5, Pending: 5},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := summarize(tc.counts)
			if got != tc.want {
				t.Fatalf("summarize(%v) = %+v, want %+v", tc.counts, got, tc.want)
			}
		})
	}
}

func TestIsValidPriority(t *testing.T) {
	for _, p := range []string{PriorityLow, PriorityMedium, PriorityHigh, PriorityUrgent} {
		if !IsValidPriority(p) {
			t.Errorf("expected priority %q to be valid", p)
		}
	}
	for _, p := range []string{"", "MEDIUM", "critical"} {
		if IsValidPriority(p) {
			t.Errorf("expected priority %q to be invalid", p)
		}
	}
}

func TestDedupeInt64s(t *testing.T) {
	got := dedupeInt64s([]int64{1, 2, 2, 0, -3, 3, 1})
	want := []int64{1, 2, 3}
	if len(got) != len(want) {
		t.Fatalf("dedupe = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("dedupe = %v, want %v", got, want)
		}
	}
}
