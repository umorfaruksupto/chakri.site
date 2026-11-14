package sources

import (
	"os"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

func TestScratchUni(t *testing.T) {
	for _, p := range strings.Split(os.Getenv("SCRATCH_HTML"), ";") {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Skip(err)
		}
		root, _ := html.Parse(strings.NewReader(string(b)))
		title, _, text := ccpPageContent(root)
		t.Logf("%s\n title=%q generic=%v reads=%v lowskill=%v len=%d\n head=%.400s", p, title, ccpGenericTitle.MatchString(title), ccpReadsLikeVacancy(text), bdLowSkillTitle(title, ""), len(text), text)
	}
}
