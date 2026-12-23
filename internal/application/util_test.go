package application

import "testing"

func TestSplitList(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want []string
	}{
		{"英文逗号", "HR,SALES", []string{"HR", "SALES"}},
		{"中文逗号", "HR，SALES", []string{"HR", "SALES"}},
		{"分号兼容", "HR;SALES", []string{"HR", "SALES"}},
		{"中文分号", "HR；SALES", []string{"HR", "SALES"}},
		{"换行分隔", "HR\nSALES\n", []string{"HR", "SALES"}},
		{"JSON 数组", `["HR","SALES"]`, []string{"HR", "SALES"}},
		{"空串", "  ", nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := SplitList(c.in)
			if len(got) != len(c.want) {
				t.Fatalf("SplitList(%q)=%v，期望 %v", c.in, got, c.want)
			}
			for i := range got {
				if got[i] != c.want[i] {
					t.Fatalf("SplitList(%q)=%v，期望 %v", c.in, got, c.want)
				}
			}
		})
	}
}

func TestMatchToken(t *testing.T) {
	for _, tc := range []struct {
		list, tok string
		want      bool
	}{
		{"HR;SALES", "sales", true},
		{"HR;SALES", "HR", true},
		{"HR;SALES", "FIN", false},
		{"^TMP_.*;AUDIT", "TMP_2026", true},
		{"^TMP_.*;AUDIT", "AUDIT", true},
		{"^TMP_.*", "USERS", false},
		{"HR，SALES", "SALES", true},
		{`["HR","SALES"]`, "HR", true},
	} {
		if got := MatchToken(tc.list, tc.tok); got != tc.want {
			t.Fatalf("MatchToken(%q,%q)=%v，期望 %v", tc.list, tc.tok, got, tc.want)
		}
	}
}