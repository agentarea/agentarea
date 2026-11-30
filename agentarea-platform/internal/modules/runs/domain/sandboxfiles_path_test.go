package domain

import "testing"

func TestCleanFilePathReadsAPathThatStaysInsideAsItsCleanForm(t *testing.T) {
	for in, want := range map[string]string{
		"inputs/skills/estimate-1/rules/../samples/bathroom.md": "inputs/skills/estimate-1/samples/bathroom.md",
		"./outputs/a.md": "outputs/a.md",
		"a//b.txt":       "a/b.txt",
	} {
		if got, refusal := CleanFilePath(in); got != want || refusal != "" {
			t.Errorf("CleanFilePath(%q) = %q, %q; want %q", in, got, refusal, want)
		}
	}
	for _, in := range []string{"../x", "a/../../x", "/etc/passwd", "", ".", `a\b`, "a/.."} {
		if got, refusal := CleanFilePath(in); refusal == "" {
			t.Errorf("CleanFilePath(%q) = %q, want a refusal", in, got)
		}
	}
}
