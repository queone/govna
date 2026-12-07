package audit

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/queone/govna/internal/canon"
)

// TestOldLayoutPlanIsAdoptionWork checks that audit flags a plan.md that
// fails the plan.md check, emits the conform group, step, and test, and adds
// no work for a plan.md that passes.
func TestOldLayoutPlanIsAdoptionWork(t *testing.T) {
	for _, tc := range []struct {
		flavor canon.Flavor
		stack  string
		plan   string
	}{
		{canon.Code, "Go", "# widget Plan\n\n## Product Direction\n\nShip it.\n\n## Ideas To Explore\n\n- IE1: One.\n- IE2: Two.\n"},
		{canon.Doc, "", "# handbook Plan\n\n## Ideas To Explore\n\n- IE1: One.\n"},
	} {
		t.Run(string(tc.flavor), func(t *testing.T) {
			root := fixtureFor(t, tc.flavor, tc.stack)
			writeAuditFile(t, filepath.Join(root, "plan.md"), []byte(tc.plan))
			commitFixture(t, root)
			report, body := runAuditFixture(t, root, []string{"--json"})
			file := reportFile(t, report, "plan.md")
			if !file.PlanLayout || file.IdeaSpacing {
				t.Fatalf("plan.md entry=%+v, want plan_layout and no separate spacing", file)
			}
			for _, want := range []string{
				"Govna also found `plan.md` to conform to the canon plan.md layout.\n",
				"### plan.md layout to conform\n\n- `plan.md` — bring it to the layout in the cycle document's `## Notes`",
				"- Conform `plan.md` as listed under `### plan.md layout to conform`, after syncing `build.sh`.\n",
				"Verify `plan.md` keeps every word of `git show HEAD:plan.md` in order",
			} {
				if !strings.Contains(body, want) {
					t.Errorf("emitted AC omits %q:\n%s", want, body)
				}
			}
			if direction := strings.Contains(body, "`## Product Direction` moved to the end of that section in `arch.md`"); direction != (tc.flavor == canon.Code) {
				t.Errorf("direction move named=%v for %s", direction, tc.flavor)
			}
			var stdout, stderr bytes.Buffer
			if code := Run([]string{"--check"}, &stdout, &stderr, root, testProgramVersion); code != 3 || !strings.Contains(stdout.String(), "plan.md to conform to the canon layout") {
				t.Fatalf("check code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
			}
		})
	}
	t.Run("conforming", func(t *testing.T) {
		root := fixture(t)
		data, err := os.ReadFile(filepath.Join(root, "plan.md"))
		if err != nil {
			t.Fatal(err)
		}
		writeAuditFile(t, filepath.Join(root, "plan.md"), append(data, []byte("\n- IE1: One.\n  Two.\n")...))
		commitFixture(t, root)
		var stdout, stderr bytes.Buffer
		if code := Run([]string{"--check"}, &stdout, &stderr, root, testProgramVersion); code != 0 {
			t.Fatalf("conforming plan.md check code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
		}
	})
}
