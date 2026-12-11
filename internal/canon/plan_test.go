package canon

import (
	"strings"
	"testing"
)

// planWords returns the words of text in order, so a test can prove that
// conforming kept every word.
func planWords(text string) []string {
	return strings.Fields(text)
}

func TestConformPlanMovesDirectionGroupsIdeasAndWraps(t *testing.T) {
	long := "- IE2: " + strings.Repeat("word ", 40) + "end → govna/ac12-" + strings.Repeat("x", 30) + ".md"
	plan := "# widget Plan\n\n## Product Direction\n\nShip the widget to every team.\n\n## Ideas To Explore\n\nIdeas captured for future reference.\n\n" +
		"```\n" + strings.Repeat("c", 130) + " code\n```\n\n- IE1: First idea.\n\n" + long + "\n\n- IE3: " + strings.Repeat("y", 130) + "\n"
	arch := "# widget Architecture\n\n## Architecture Notes\n\n- note\n\n## Product Direction\n\nDescribe the product direction.\n\n## Conventions\n\n- keep\n"
	gotPlan, gotArch, changed := ConformPlan(Code, []byte(plan), []byte(arch))
	if !changed {
		t.Fatal("old-layout plan reported no change")
	}
	if problems := PlanProblems(Code, gotPlan); len(problems) != 0 {
		t.Fatalf("conformed plan still fails the check: %v\n%s", problems, gotPlan)
	}
	want := "## Product Direction\n\nShip the widget to every team.\n\n## Conventions\n"
	if !strings.Contains(string(gotArch), want) || strings.Contains(string(gotArch), directionStub) {
		t.Fatalf("arch.md did not take the direction in place of the stub:\n%s", gotArch)
	}
	if strings.Contains(string(gotPlan), directionHeading) {
		t.Fatalf("plan.md kept ## Product Direction:\n%s", gotPlan)
	}
	if strings.Join(planWords(string(gotPlan)+string(gotArch)), " ") == "" {
		t.Fatal("conformed text is empty")
	}
	before := planWords(strings.Replace(plan, "## Product Direction\n\nShip the widget to every team.\n\n", "", 1))
	const added = "Highest IE number used: 3\n\n### Deferred\n"
	if strings.Count(string(gotPlan), added) != 1 {
		t.Fatalf("conforming did not add %q once:\n%s", added, gotPlan)
	}
	after := planWords(strings.NewReplacer(added, "", "### Open\n", "").Replace(string(gotPlan)))
	if strings.Join(before, " ") != strings.Join(after, " ") {
		t.Fatalf("conforming changed the plan's words:\nbefore %q\nafter  %q", before, after)
	}
	for _, keep := range []string{"```\n" + strings.Repeat("c", 130) + " code\n```\n", "- IE3: " + strings.Repeat("y", 130) + "\n"} {
		if !strings.Contains(string(gotPlan), keep) {
			t.Fatalf("conforming changed an exempt line %q:\n%s", keep, gotPlan)
		}
	}
	if !strings.Contains(string(gotPlan), "→ govna/ac12-") {
		t.Fatalf("conforming split the pointer:\n%s", gotPlan)
	}
	if strings.Index(string(gotPlan), "### Open") > strings.Index(string(gotPlan), "- IE1:") {
		t.Fatalf("IE1 is not under ### Open:\n%s", gotPlan)
	}
	again, againArch, changed := ConformPlan(Code, gotPlan, gotArch)
	if changed || string(again) != string(gotPlan) || string(againArch) != string(gotArch) {
		t.Fatalf("a second run changed the conformed files:\n%s", again)
	}
}

func TestConformPlanKeepsDeferredItemsAndPlacesDirection(t *testing.T) {
	// IE2 sits before ### Deferred, so it is loose and moves under ### Open.
	plan := "# w Plan\n\n## Ideas To Explore\n\n- IE2: Loose idea.\n\n### Deferred\n\n- IE1: Later, because X.\n\n## Product Direction\n\nGrow.\n"
	cases := []struct {
		name, arch, want string
	}{
		{"no section", "# w Architecture\n\n## Notes\n\n- n\n\n## Conventions\n\n- c\n", "- n\n\n## Product Direction\n\nGrow.\n\n## Conventions\n"},
		{"stub only", "# w Architecture\n\n## Product Direction\n\nDescribe the product direction.\n\n## Conventions\n", "## Product Direction\n\nGrow.\n\n## Conventions\n"},
		{"own text", "# w Architecture\n\n## Product Direction\n\nStay small.\n\n## Conventions\n", "## Product Direction\n\nStay small.\n\nGrow.\n\n## Conventions\n"},
		{"no conventions", "# w Architecture\n\n## Notes\n\n- n\n", "- n\n\n## Product Direction\n\nGrow.\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gotPlan, gotArch, _ := ConformPlan(Code, []byte(plan), []byte(tc.arch))
			if !strings.Contains(string(gotArch), tc.want) {
				t.Fatalf("arch.md=\n%s\nwant it to contain\n%s", gotArch, tc.want)
			}
			wantPlan := "# w Plan\n\n## Ideas To Explore\n\nHighest IE number used: 2\n\n### Deferred\n\n- IE1: Later, because X.\n\n### Open\n\n- IE2: Loose idea.\n"
			if string(gotPlan) != wantPlan {
				t.Fatalf("plan.md=\n%s\nwant\n%s", gotPlan, wantPlan)
			}
		})
	}
}

func TestConformPlanLeavesDocDirectionAndConformingPlans(t *testing.T) {
	doc := "# h Plan\n\n## Content Direction\n\nEdit well.\n\n## Ideas To Explore\n\n- IE1: One.\n"
	gotPlan, gotArch, changed := ConformPlan(Doc, []byte(doc), nil)
	if !changed || gotArch != nil || !strings.Contains(string(gotPlan), "## Content Direction\n\nEdit well.\n") {
		t.Fatalf("DOC conform changed=%v arch=%q plan=\n%s", changed, gotArch, gotPlan)
	}
	if problems := PlanProblems(Doc, gotPlan); len(problems) != 0 {
		t.Fatalf("conformed DOC plan fails: %v", problems)
	}
	if !strings.Contains(string(gotPlan), "## Ideas To Explore\n\nHighest IE number used: 1\n\n### Deferred\n") {
		t.Fatalf("DOC conform did not add the Highest IE number used line above ### Deferred:\n%s", gotPlan)
	}
	conforming := "# w Plan\n\n## Ideas To Explore\n\nHighest IE number used: 1\n\n### Deferred\n\n### Open\n\n- IE1: One.\n  Two.\n"
	arch := []byte("# w Architecture\n")
	gotPlan, gotArch, changed = ConformPlan(Code, []byte(conforming), arch)
	if changed || string(gotPlan) != conforming || string(gotArch) != string(arch) {
		t.Fatalf("conforming plan changed:\n%s", gotPlan)
	}
}

func TestPlanProblemsNameEachDefect(t *testing.T) {
	const top, tail = "# w Plan\n\n## Ideas To Explore\n\n", "### Deferred\n\n### Open\n\n"
	const line = "Highest IE number used: 2\n\n"
	head := top + line + tail
	cases := []struct {
		name, plan, want string
	}{
		{"long prose", head + strings.Repeat("a ", 55) + "b\n", "plan.md:11: line has 111 characters"},
		{"long multibyte prose", head + strings.Repeat("é ", 55) + "é\n", "plan.md:11: line has 111 characters"},
		{"loose item", "# w Plan\n\n## Ideas To Explore\n\n- IE1: x\n\n### Deferred\n\n### Open\n", "plan.md:5: IE item sits outside"},
		{"missing open", "# w Plan\n\n## Ideas To Explore\n\n### Deferred\n", "plan.md:3: ## Ideas To Explore lacks ### Open"},
		{"open first", "# w Plan\n\n## Ideas To Explore\n\n### Open\n\n### Deferred\n", "plan.md:7: ### Deferred follows ### Open"},
		{"direction", head + "## Product Direction\n\nx\n", "plan.md:11: ## Product Direction belongs in arch.md"},
		{"split pointer", head + "- IE1: x →\n  govna/ac1-a.md\n", "plan.md:11: line ends with →"},
		{"no line", top + tail, "plan.md:3: ## Ideas To Explore lacks a Highest IE number used line; add \"Highest IE number used: <N>\" above ### Deferred"},
		{"second line", top + line + line + tail, "plan.md:7: second Highest IE number used line; keep one line above ### Deferred"},
		{"line under a heading", top + "### Deferred\n\n" + line + "### Open\n", "plan.md:7: Highest IE number used line sits in the wrong place; move it into ## Ideas To Explore, above ### Deferred"},
		{"line outside the section", "# w Plan\n\n" + line + "## Ideas To Explore\n\n" + tail, "plan.md:3: Highest IE number used line sits in the wrong place"},
		{"item above the line", head + "- IE3: x\n", "plan.md:11: IE3 is above Highest IE number used: 2; raise that line to the highest IE number"},
		{"repeated number", head + "- IE2: x\n\n- IE1: y\n\n- IE2: z\n", "plan.md:15: IE2 repeats the number of an earlier item; number it one above the Highest IE number used line and raise that line"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := strings.Join(PlanProblems(Code, []byte(tc.plan)), "\n")
			if !strings.Contains(got, tc.want) {
				t.Fatalf("problems=%q want %q", got, tc.want)
			}
		})
	}
	pass := head + "- IE1: " + strings.Repeat("z", 130) + "\n\n- IE2: x\n  → govna/ac1-" + strings.Repeat("p", 130) + ".md\n\n```\n" +
		strings.Repeat("q ", 56) + "\n```\n\n" + strings.Repeat("é", 110) + "\n\n" +
		strings.Repeat("a ", 54) + "ab\n\n" + strings.Repeat("é ", 54) + "éé\n"
	if got := PlanProblems(Code, []byte(pass)); len(got) != 0 {
		t.Fatalf("exempt lines failed: %v", got)
	}
	if got := PlanProblems(Doc, []byte("# h Plan\n\n## Content Direction\n\n## Ideas To Explore\n\nHighest IE number used: 0\n\n### Deferred\n\n### Open\n")); len(got) != 0 {
		t.Fatalf("DOC direction failed: %v", got)
	}
	// A misplaced line is one finding: the check does not also call it missing.
	if got := PlanProblems(Code, []byte(top+"### Deferred\n\n"+line+"### Open\n")); len(got) != 1 {
		t.Fatalf("misplaced line gave %d findings, want 1: %v", len(got), got)
	}
	// Fenced code holds no IE item and no line; spacing is left to SpaceIdeas.
	fenced := head + "```\n- IE9: x\n- IE9: y\nHighest IE number used: 1\n```\n\n- IE1: a\n- IE2: b\n"
	if got := PlanProblems(Code, []byte(fenced)); len(got) != 0 {
		t.Fatalf("fenced IE-shaped lines or compact items failed: %v", got)
	}
}

// TestConformPlanAddsTheHighestLine checks that conforming adds a missing
// Highest IE number used line above ### Deferred, with the highest IE item
// number in the file or 0 with no item, and leaves a plan.md that holds the
// line, or a finding only a person can resolve, as the check will report it.
func TestConformPlanAddsTheHighestLine(t *testing.T) {
	const top, tail = "# w Plan\n\n## Ideas To Explore\n\nIdeas.\n\n", "### Deferred\n\n- IE7: Later.\n\n### Open\n\n- IE3: Soon.\n"
	arch := []byte("# w Architecture\n")
	cases := []struct {
		name, plan, want string
	}{
		{"items under both headings", top + tail, top + "Highest IE number used: 7\n\n" + tail},
		{"no item", top + "### Deferred\n\n### Open\n", top + "Highest IE number used: 0\n\n### Deferred\n\n### Open\n"},
		{"old layout", "# w Plan\n\n## Ideas To Explore\n\n- IE4: One.\n- IE12: Two.\n",
			"# w Plan\n\n## Ideas To Explore\n\nHighest IE number used: 12\n\n### Deferred\n\n### Open\n\n- IE4: One.\n\n- IE12: Two.\n"},
		{"fenced number", top + "```\n- IE99: sample\n```\n\n" + tail, top + "```\n- IE99: sample\n```\n\nHighest IE number used: 7\n\n" + tail},
		{"no blank line above the heading", "# w Plan\n\n## Ideas To Explore\n### Deferred\n\n### Open\n\n- IE1: One.\n",
			"# w Plan\n\n## Ideas To Explore\n\nHighest IE number used: 1\n\n### Deferred\n\n### Open\n\n- IE1: One.\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, _, changed := ConformPlan(Code, []byte(tc.plan), arch)
			if !changed || string(got) != tc.want {
				t.Fatalf("changed=%v plan.md=\n%s\nwant\n%s", changed, got, tc.want)
			}
			spaced, _ := SpaceIdeas(got)
			if problems := PlanProblems(Code, spaced); len(problems) != 0 {
				t.Fatalf("conformed plan fails: %v\n%s", problems, spaced)
			}
			if again, _, changed := ConformPlan(Code, spaced, arch); changed || string(again) != string(spaced) {
				t.Fatalf("a second run changed the conformed plan:\n%s", again)
			}
		})
	}
	kept := []struct {
		name, plan, finding string
	}{
		{"line below an item number", top + "Highest IE number used: 5\n\n" + tail, "IE7 is above Highest IE number used: 5"},
		{"line under a heading", top + "### Deferred\n\nHighest IE number used: 7\n\n- IE7: Later.\n\n### Open\n", "Highest IE number used line sits in the wrong place"},
	}
	for _, tc := range kept {
		t.Run(tc.name, func(t *testing.T) {
			got, _, changed := ConformPlan(Code, []byte(tc.plan), arch)
			if changed || string(got) != tc.plan {
				t.Fatalf("conforming changed a plan.md that holds the line:\n%s", got)
			}
			if problems := strings.Join(PlanProblems(Code, got), "\n"); !strings.Contains(problems, tc.finding) {
				t.Fatalf("problems=%q want %q", problems, tc.finding)
			}
		})
	}
	// A repeated number stays for a person: conforming adds the line, and the
	// check still names the later item, so apply stops before it writes.
	repeated := top + "### Deferred\n\n### Open\n\n- IE3: One.\n\n- IE3: Two.\n"
	got, _, _ := ConformPlan(Code, []byte(repeated), arch)
	problems := PlanProblems(Code, got)
	if len(problems) != 1 || !strings.Contains(problems[0], "plan.md:15: IE3 repeats the number of an earlier item") {
		t.Fatalf("problems after conforming a repeated number: %v\n%s", problems, got)
	}
}

// TestPlanLayoutRenders checks that the CODE plan.md stub has no product
// direction, the Highest IE number used line above ### Deferred, and both IE
// headings, that CODE arch.md holds the direction right
// before ## Conventions, and that DOC plan.md keeps its content direction.
func TestPlanLayoutRenders(t *testing.T) {
	render := func(config Config, path string) string {
		t.Helper()
		files, err := Render(config)
		if err != nil {
			t.Fatal(err)
		}
		for _, file := range files {
			if file.Path == path {
				return string(file.Content)
			}
		}
		t.Fatalf("render omits %s", path)
		return ""
	}
	headings := "\nHighest IE number used: 0\n\n### Deferred\n\n### Open\n"
	for _, stack := range Stacks() {
		config := Config{Flavor: Code, RepoName: "widget", Stack: stack, ModulePath: "example.com/widget"}
		plan := render(config, "plan.md")
		if strings.Contains(plan, directionHeading) || !strings.Contains(plan, headings) || len(PlanProblems(Code, []byte(plan))) != 0 {
			t.Errorf("%s plan.md stub:\n%s", stack, plan)
		}
		if arch := render(config, "arch.md"); !strings.Contains(arch, "\n## Product Direction\n\n"+directionStub+"\n\n## Conventions\n") {
			t.Errorf("%s arch.md lacks ## Product Direction right before ## Conventions:\n%s", stack, arch)
		}
	}
	doc := render(Config{Flavor: Doc, RepoName: "handbook"}, "plan.md")
	if !strings.Contains(doc, "\n## Content Direction\n") || !strings.Contains(doc, headings) || len(PlanProblems(Doc, []byte(doc))) != 0 {
		t.Errorf("DOC plan.md stub:\n%s", doc)
	}
}

// TestConformPlanIgnoresFencedHeadings checks that a heading-shaped line in a
// fenced block neither starts nor ends a section, in plan.md or in arch.md.
func TestConformPlanIgnoresFencedHeadings(t *testing.T) {
	fenced := "````\n```\n## Product Direction\n## Conventions\n````\n"
	plan := "# w Plan\n\n## Product Direction\n\nGrow.\n\n" + fenced + "\n## Ideas To Explore\n\n" + fenced + "\n- IE1: One.\n"
	arch := "# w Architecture\n\n## Notes\n\n" + fenced + "\n## Conventions\n\n- c\n"
	gotPlan, gotArch, _ := ConformPlan(Code, []byte(plan), []byte(arch))
	if want := "## Notes\n\n" + fenced + "\n## Product Direction\n\nGrow.\n\n" + fenced + "\n## Conventions\n"; !strings.Contains(string(gotArch), want) {
		t.Fatalf("arch.md=\n%s\nwant it to contain\n%s", gotArch, want)
	}
	if want := "## Ideas To Explore\n\n" + fenced + "\nHighest IE number used: 1\n\n### Deferred\n\n### Open\n\n- IE1: One.\n"; !strings.HasSuffix(string(gotPlan), want) {
		t.Fatalf("plan.md=\n%s\nwant it to end with\n%s", gotPlan, want)
	}
	if problems := PlanProblems(Code, gotPlan); len(problems) != 0 {
		t.Fatalf("conformed plan fails: %v\n%s", problems, gotPlan)
	}
}

// TestConformPlanNeverWrapsIntoACodeFence checks that wrapping never starts a
// line with a run of three backticks or tildes, which would turn the items
// after it into fenced code that the plan check skips.
func TestConformPlanNeverWrapsIntoACodeFence(t *testing.T) {
	for _, run := range []string{"~~~", "```", "~~~~ info"} {
		t.Run(run, func(t *testing.T) {
			long := "- IE1: " + strings.Repeat("word ", 20) + "ab " + run
			plan := "# w Plan\n\n## Ideas To Explore\n\nHighest IE number used: 2\n\n### Deferred\n\n### Open\n\n" + long + "\n\n- IE2: " + strings.Repeat("a ", 55) + "b\n"
			got, _, changed := ConformPlan(Code, []byte(plan), []byte("# w Architecture\n"))
			if !changed {
				t.Fatalf("over-long line was not wrapped:\n%s", got)
			}
			for line := range strings.SplitSeq(string(got), "\n") {
				if _, _, _, ok := fenceLine(line); ok {
					t.Fatalf("wrapping started a code fence with %q:\n%s", line, got)
				}
			}
			if problems := PlanProblems(Code, got); len(problems) != 0 {
				t.Fatalf("conformed plan fails: %v\n%s", problems, got)
			}
			if strings.Join(planWords(plan), " ") != strings.Join(planWords(string(got)), " ") {
				t.Fatalf("wrapping changed the words:\n%s", got)
			}
		})
	}
}

// TestConformPlanWrapsAfterAnOversizedWord checks that a leading word longer
// than the limit gets an exempt line of its own and the prose after it wraps.
func TestConformPlanWrapsAfterAnOversizedWord(t *testing.T) {
	url := "https://example.com/" + strings.Repeat("u", 110)
	plan := "# w Plan\n\n## Ideas To Explore\n\nHighest IE number used: 1\n\n### Deferred\n\n### Open\n\n- IE1: " + url + " " + strings.Repeat("prose ", 30) + "end.\n"
	got, _, changed := ConformPlan(Code, []byte(plan), []byte("# w Architecture\n"))
	if !changed || !strings.Contains(string(got), "- IE1: "+url+"\n  prose ") {
		t.Fatalf("oversized word did not get its own line:\n%s", got)
	}
	if problems := PlanProblems(Code, got); len(problems) != 0 {
		t.Fatalf("conformed plan fails: %v\n%s", problems, got)
	}
	if strings.Join(planWords(plan), " ") != strings.Join(planWords(string(got)), " ") {
		t.Fatalf("wrapping changed the words:\n%s", got)
	}
}

// TestPlanProblemsMatchFencesByMarkAndLength checks that only a bare run of
// the opening mark, as long or longer, closes a fenced block.
func TestPlanProblemsMatchFencesByMarkAndLength(t *testing.T) {
	head := "# w Plan\n\n## Ideas To Explore\n\nHighest IE number used: 0\n\n### Deferred\n\n### Open\n\n"
	long := strings.Repeat("a ", 55) + "b\n"
	for _, inside := range []string{"````\n```\n" + long + "````\n", "~~~\n```\n" + long + "~~~\n", "```\n``` info\n" + long + "```\n"} {
		if got := PlanProblems(Code, []byte(head+inside)); len(got) != 0 {
			t.Errorf("fenced long line failed: %v\n%s", got, inside)
		}
	}
	if got := PlanProblems(Code, []byte(head+"````\n```\n````\n"+long)); len(got) != 1 {
		t.Errorf("long line after a closed nested block: %v", got)
	}
}
