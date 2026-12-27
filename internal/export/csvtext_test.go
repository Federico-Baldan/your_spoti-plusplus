package export

import "testing"

// Spreadsheets take a line feed and, in some locales, the full width forms of
// the signs as the start of a formula too (OWASP CSV injection).
func TestCSVTextMarksEveryStartOfAFormula(t *testing.T) {
	for _, s := range []string{"=1", "+1", "-1", "@a", "\ta", "\ra", "\na", "＝1", "＋1", "－1", "＠a"} {
		if got := CSVText(s); got != "'"+s {
			t.Errorf("CSVText(%q) = %q", s, got)
		}
	}
	for _, s := range []string{"", "a=1", "Ärger", "（Live）", "'=1"} {
		if got := CSVText(s); got != s {
			t.Errorf("CSVText(%q) = %q, want it unchanged", s, got)
		}
	}
}
