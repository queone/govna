package canon

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// PlanLineLimit is the most characters a plan.md line may hold.
const PlanLineLimit = 110

const (
	ideasHeading      = "## Ideas To Explore"
	deferredHeading   = "### Deferred"
	openHeading       = "### Open"
	directionHeading  = "## Product Direction"
	conventionsHeader = "## Conventions"
	directionStub     = "Describe the product direction."
)

var (
	planIdeaLabel   = regexp.MustCompile(`^IE[0-9]+: `)
	planPointerOnly = regexp.MustCompile(`^→ govna/ac[0-9]+-[^ ]+\.md$`)
	planListMarker  = regexp.MustCompile(`^[-*+] `)
	planListStart   = regexp.MustCompile(`^([-*+] |[0-9]+[.)] |#)`)
	planArrowEnd    = regexp.MustCompile(`→[ \t]*$`)
	planHighestLine = regexp.MustCompile(`^Highest IE number used: ([0-9]+)$`)
	planIdeaNumber  = regexp.MustCompile(`^- IE([0-9]+): `)
)

// highestLinePrefix starts the plan.md line that records the highest IE number
// any item has used, so a new item never takes an earlier item's number.
const highestLinePrefix = "Highest IE number used: "

// The text that starts each finding about the Highest IE number used line and
// about IE item numbers. ConformPlan can add a missing line; it leaves each
// other one of these findings for a person to resolve.
const (
	problemLineMissing   = "## Ideas To Explore lacks a Highest IE number used line"
	problemLineMisplaced = "Highest IE number used line sits in the wrong place"
	problemLineSecond    = "second Highest IE number used line"
	problemNumberRepeats = " repeats the number of an earlier item"
	problemNumberAbove   = " is above Highest IE number used: "
)

// planNumber reads the leading digits of an IE number. A number too large to
// hold reads as the largest one.
func planNumber(digits string) int {
	n, err := strconv.Atoi(digits)
	if err != nil {
		return math.MaxInt
	}
	return n
}

// PlanProblems returns the findings of the build scripts' plan.md check, each
// as "plan.md:<line>: <problem>; <recovery>", in the order the check prints
// them. A CODE plan.md must not hold ## Product Direction, which arch.md does.
// It leaves two kinds of finding to the build check: IE spacing, which
// SpaceIdeas owns here, and the comparison with the plan.md at HEAD.
func PlanProblems(flavor Flavor, plan []byte) []string {
	var out []string
	problem := func(line int, text string) {
		out = append(out, fmt.Sprintf("plan.md:%d: %s", line, text))
	}
	type item struct{ line, number int }
	var items []item
	used := map[int]bool{}
	ideas, seen, deferred, open := false, false, false, false
	have, misplaced, highest := false, false, 0
	ideasLine, sub := 0, ""
	lines := planLines(plan)
	fenced := fencedLines(lines)
	for i, line := range lines {
		n := i + 1
		if fenced[i] {
			continue
		}
		if chars := utf8.RuneCountInString(line); chars > PlanLineLimit && !planLineExempt(line) {
			problem(n, fmt.Sprintf("line has %d characters; wrap it at a space within %d characters", chars, PlanLineLimit))
		}
		if planArrowEnd.MatchString(line) {
			problem(n, "line ends with →; keep → and its pointer path on one line")
		}
		if m := planHighestLine.FindStringSubmatch(line); m != nil {
			switch {
			case !ideas || deferred || open:
				misplaced = true
				problem(n, problemLineMisplaced+"; move it into ## Ideas To Explore, above ### Deferred")
			case have:
				problem(n, problemLineSecond+"; keep one line above ### Deferred")
			default:
				have, highest = true, planNumber(m[1])
			}
		}
		switch {
		case strings.HasPrefix(line, "## "):
			ideas, sub = line == ideasHeading, ""
			if ideas {
				seen, ideasLine = true, n
			}
			if flavor == Code && line == directionHeading {
				problem(n, "## Product Direction belongs in arch.md; move the section body to that section, right before ## Conventions")
			}
		case strings.HasPrefix(line, "### ") && ideas:
			sub = ""
			switch line {
			case deferredHeading:
				if open {
					problem(n, "### Deferred follows ### Open; put ### Deferred first")
				}
				deferred, sub = true, "deferred"
			case openHeading:
				open, sub = true, "open"
			}
		case ideaItemStart.MatchString(line):
			if !ideas || sub == "" {
				problem(n, "IE item sits outside ### Deferred and ### Open; move it under one of them")
			}
			number := planNumber(planIdeaNumber.FindStringSubmatch(line)[1])
			if used[number] {
				problem(n, fmt.Sprintf("IE%d%s; number it one above the Highest IE number used line and raise that line", number, problemNumberRepeats))
			}
			used[number] = true
			items = append(items, item{n, number})
		}
	}
	if !seen {
		problem(1, "no ## Ideas To Explore section; add it with ### Deferred and ### Open")
	} else {
		if !deferred {
			problem(ideasLine, "## Ideas To Explore lacks ### Deferred; add it before ### Open")
		}
		if !open {
			problem(ideasLine, "## Ideas To Explore lacks ### Open; add it after ### Deferred")
		}
		if !have && !misplaced {
			problem(ideasLine, problemLineMissing+`; add "Highest IE number used: <N>" above ### Deferred, with the highest IE number ever used`)
		}
	}
	if have {
		for _, it := range items {
			if it.number > highest {
				problem(it.line, fmt.Sprintf("IE%d%s%d; raise that line to the highest IE number", it.number, problemNumberAbove, highest))
			}
		}
	}
	return out
}

// planLineExempt reports whether an over-limit line may stay as it is: the
// text after its indentation, list marker, and IE label is one word or one AC
// pointer.
func planLineExempt(line string) bool {
	rest := strings.TrimLeft(line, " \t")
	rest = planListMarker.ReplaceAllString(rest, "")
	rest = planIdeaLabel.ReplaceAllString(rest, "")
	return !strings.Contains(rest, " ") || planPointerOnly.MatchString(rest)
}

// ConformPlan brings plan, and for CODE its arch, to the canon plan.md layout
// and reports whether either changed. It moves a CODE ## Product Direction
// body to arch.md; puts IE items under ### Deferred or ### Open, keeping those
// already under one and the rest under ### Open in their order; adds a missing
// Highest IE number used line above ### Deferred, with the highest IE item
// number in the file; and wraps each over-limit line at its last allowed
// space. Every word keeps its order, and a conforming input comes back
// unchanged. DOC returns arch as given.
func ConformPlan(flavor Flavor, plan, arch []byte) ([]byte, []byte, bool) {
	eol := "\n"
	if strings.Contains(string(plan), "\r\n") {
		eol = "\r\n"
	}
	original := planLines(plan)
	lines := append([]string{}, original...)
	newArch := arch
	if flavor == Code {
		var body []string
		lines, body = cutSection(lines, directionHeading)
		if len(body) > 0 {
			newArch = placeDirection(arch, body)
		}
	}
	if layoutProblem(flavor, lines) {
		lines = regroupIdeas(lines)
	}
	lines = addHighestLine(lines)
	lines = wrapPlanLines(lines)
	if strings.Join(lines, "\n") == strings.Join(original, "\n") && string(newArch) == string(arch) {
		return plan, arch, false
	}
	return []byte(strings.Join(lines, eol) + eol), newArch, true
}

// planLines splits text into lines without their line endings.
func planLines(text []byte) []string {
	s := strings.ReplaceAll(string(text), "\r\n", "\n")
	s = strings.TrimSuffix(s, "\n")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

// fenceLine reads a fence line: a run of three or more backticks or tildes
// after optional indentation. It returns the mark, the run length, and whether
// text follows the run. A backtick run's text may hold no backtick.
func fenceLine(line string) (byte, int, bool, bool) {
	s := strings.TrimLeft(line, " \t")
	if s == "" || (s[0] != '`' && s[0] != '~') {
		return 0, 0, false, false
	}
	n := 0
	for n < len(s) && s[n] == s[0] {
		n++
	}
	rest := strings.TrimRight(s[n:], " \t")
	if n < 3 || (s[0] == '`' && strings.Contains(rest, "`")) {
		return 0, 0, false, false
	}
	return s[0], n, rest != "", true
}

// fencedLines marks each fence line and each line inside fenced code, so a
// heading-shaped line in a code block never starts or ends a section. Only a
// bare run of the opening mark, as long or longer, closes a block, so a
// four-backtick block can show a three-backtick one.
func fencedLines(lines []string) []bool {
	out := make([]bool, len(lines))
	var open byte
	count := 0
	for i, line := range lines {
		mark, n, info, ok := fenceLine(line)
		switch {
		case ok && open == 0:
			open, count = mark, n
		case ok && mark == open && n >= count && !info:
			open = 0
		}
		out[i] = ok || open != 0
	}
	return out
}

// sectionEnd returns the index of the first top-level or ## heading after
// start outside fenced code, or len(lines).
func sectionEnd(lines []string, start int) int {
	fenced := fencedLines(lines)
	for i := start + 1; i < len(lines); i++ {
		if fenced[i] {
			continue
		}
		if strings.HasPrefix(lines[i], "## ") || strings.HasPrefix(lines[i], "# ") {
			return i
		}
	}
	return len(lines)
}

// cutSection removes the first section with heading from lines and returns
// the rest and the section body without its outer blank lines.
func cutSection(lines []string, heading string) ([]string, []string) {
	fenced := fencedLines(lines)
	for i, line := range lines {
		if line != heading || fenced[i] {
			continue
		}
		end := sectionEnd(lines, i)
		body := trimBlank(lines[i+1 : end])
		rest := append(append([]string{}, lines[:i]...), lines[end:]...)
		return collapseBlank(rest), body
	}
	return lines, nil
}

// placeDirection adds body to arch's ## Product Direction section: in place
// of the stub line when that is the section's only body, after the existing
// body otherwise, or in a new section right before ## Conventions or at the
// end.
func placeDirection(arch []byte, body []string) []byte {
	lines := planLines(arch)
	fenced := fencedLines(lines)
	for i, line := range lines {
		if line != directionHeading || fenced[i] {
			continue
		}
		end := sectionEnd(lines, i)
		existing := trimBlank(lines[i+1 : end])
		content := append([]string{}, body...)
		if len(existing) > 0 && !(len(existing) == 1 && existing[0] == directionStub) {
			content = append(append(append([]string{}, existing...), ""), body...)
		}
		section := append(append([]string{directionHeading, ""}, content...), "")
		out := append(append(append([]string{}, lines[:i]...), section...), lines[end:]...)
		return []byte(strings.Join(collapseBlank(out), "\n") + "\n")
	}
	section := append(append([]string{directionHeading, ""}, body...), "")
	at := len(lines)
	for i, line := range lines {
		if line == conventionsHeader && !fenced[i] {
			at = i
			break
		}
	}
	head := append([]string{}, lines[:at]...)
	if len(head) > 0 && head[len(head)-1] != "" {
		head = append(head, "")
	}
	out := append(append(head, section...), lines[at:]...)
	return []byte(strings.Join(collapseBlank(trimBlank(out)), "\n") + "\n")
}

// layoutProblem reports whether lines break a section-layout rule, as opposed
// to a line-width rule or a rule about the Highest IE number used line and IE
// item numbers.
func layoutProblem(flavor Flavor, lines []string) bool {
	for _, p := range PlanProblems(flavor, []byte(strings.Join(lines, "\n")+"\n")) {
		if !strings.Contains(p, " characters; wrap it") && !strings.Contains(p, "line ends with →") && !numberProblem(p) {
			return true
		}
	}
	return false
}

// numberProblem reports whether finding p is about the Highest IE number used
// line or an IE item number.
func numberProblem(p string) bool {
	for _, text := range []string{problemLineMissing, problemLineMisplaced, problemLineSecond, problemNumberRepeats, problemNumberAbove} {
		if strings.Contains(p, text) {
			return true
		}
	}
	return false
}

// addHighestLine adds a missing Highest IE number used line above ### Deferred,
// with the highest IE item number in lines, or 0 with no item. It returns
// lines as given when they hold that line anywhere outside fenced code, or
// when ## Ideas To Explore holds no ### Deferred.
func addHighestLine(lines []string) []string {
	fenced := fencedLines(lines)
	highest, at, ideas := 0, -1, false
	for i, line := range lines {
		if fenced[i] {
			continue
		}
		switch {
		case planHighestLine.MatchString(line):
			return lines
		case strings.HasPrefix(line, "## "):
			ideas = line == ideasHeading
		case ideas && line == deferredHeading && at < 0:
			at = i
		}
		if m := planIdeaNumber.FindStringSubmatch(line); m != nil {
			highest = max(highest, planNumber(m[1]))
		}
	}
	if at < 0 {
		return lines
	}
	out := append([]string{}, lines[:at]...)
	if len(out) > 0 && out[len(out)-1] != "" {
		out = append(out, "")
	}
	out = append(out, highestLinePrefix+strconv.Itoa(highest), "")
	return append(out, lines[at:]...)
}

// regroupIdeas rebuilds ## Ideas To Explore with ### Deferred, then ### Open.
// Items under ### Deferred stay deferred; every other IE item, wherever it
// sits, goes under ### Open in document order. Every other line stays.
func regroupIdeas(lines []string) []string {
	var deferred, open [][]string
	var rest []string
	ideas, sub := false, ""
	fenced := fencedLines(lines)
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		if fenced[i] {
			rest = append(rest, line)
			continue
		}
		switch {
		case strings.HasPrefix(line, "## ") || strings.HasPrefix(line, "# "):
			ideas, sub = line == ideasHeading, ""
		case ideas && (line == deferredHeading || line == openHeading):
			sub = line
			continue
		case ideas && strings.HasPrefix(line, "### "):
			sub = ""
		case ideaItemStart.MatchString(line):
			item := []string{line}
			for i+1 < len(lines) && lines[i+1] != "" && (lines[i+1][0] == ' ' || lines[i+1][0] == '\t') {
				i++
				item = append(item, lines[i])
			}
			if ideas && sub == deferredHeading {
				deferred = append(deferred, item)
			} else {
				open = append(open, item)
			}
			continue
		}
		rest = append(rest, line)
	}
	block := []string{deferredHeading, ""}
	block = appendItems(block, deferred)
	block = append(block, openHeading, "")
	block = appendItems(block, open)
	restFenced := fencedLines(rest)
	for i, line := range rest {
		if line != ideasHeading || restFenced[i] {
			continue
		}
		end := sectionEnd(rest, i)
		section := trimBlank(rest[i:end])
		out := append(append([]string{}, rest[:i]...), section...)
		out = append(append(out, ""), block...)
		if end < len(rest) {
			out = append(out, rest[end:]...)
		}
		return collapseBlank(trimBlank(out))
	}
	out := append(trimBlank(rest), "", ideasHeading, "")
	return collapseBlank(trimBlank(append(out, block...)))
}

// appendItems appends each item followed by one blank line.
func appendItems(block []string, items [][]string) []string {
	for _, item := range items {
		block = append(append(block, item...), "")
	}
	return block
}

// wrapPlanLines wraps every over-limit line outside fenced code that is not
// exempt, a heading, or a table row.
func wrapPlanLines(lines []string) []string {
	var out []string
	fenced := fencedLines(lines)
	for i, line := range lines {
		if fenced[i] || strings.HasPrefix(line, "#") || strings.HasPrefix(strings.TrimLeft(line, " \t"), "|") {
			out = append(out, line)
			continue
		}
		out = append(out, wrapPlanLine(line)...)
	}
	return out
}

// wrapPlanLine breaks line at the last space that keeps each piece within
// PlanLineLimit. It never breaks inside the indentation, list marker, or IE
// label, before the first word, between → and its path, or where the next
// piece would start a list item, heading, or code fence. A list item continues
// two spaces deeper than its marker.
func wrapPlanLine(line string) []string {
	trimmed := strings.TrimLeft(line, " \t")
	indent := line[:len(line)-len(trimmed)]
	cont := indent
	start := len(indent)
	if m := planListMarker.FindString(trimmed); m != "" {
		cont = indent + "  "
		start += len(m)
		start += len(planIdeaLabel.FindString(trimmed[len(m):]))
	}
	var out []string
	cur := line
	for utf8.RuneCountInString(cur) > PlanLineLimit && !planLineExempt(cur) {
		at := -1
		for i := start + 1; i < len(cur); i++ {
			if cur[i] != ' ' || utf8.RuneCountInString(cur[:i]) > PlanLineLimit {
				continue
			}
			if strings.TrimSpace(cur[start:i]) == "" || strings.HasSuffix(cur[:i], "→") {
				continue
			}
			next := cur[i+1:]
			if next == "" || next[0] == ' ' || planListStart.MatchString(next) || startsFence(next) {
				continue
			}
			at = i
		}
		if at < 0 {
			// No space fits: the leading word alone passes the limit, so break
			// at the first allowed space after it, leaving that word on an
			// exempt line of its own.
			at = firstBreak(cur, start)
		}
		if at < 0 {
			break
		}
		out = append(out, cur[:at])
		cur = cont + cur[at+1:]
		start = len(cont)
	}
	return append(out, cur)
}

// startsFence reports whether a wrapped piece that begins with next would
// open fenced code: its first word, or all of it, reads as a fence line.
func startsFence(next string) bool {
	word, _, _ := strings.Cut(next, " ")
	if _, _, _, ok := fenceLine(word); ok {
		return true
	}
	_, _, _, ok := fenceLine(next)
	return ok
}

// firstBreak returns the first space after start where wrapPlanLine may
// break, ignoring the limit, or -1.
func firstBreak(cur string, start int) int {
	for i := start + 1; i < len(cur); i++ {
		if cur[i] != ' ' || strings.TrimSpace(cur[start:i]) == "" || strings.HasSuffix(cur[:i], "→") {
			continue
		}
		if next := cur[i+1:]; next != "" && next[0] != ' ' && !planListStart.MatchString(next) && !startsFence(next) {
			return i
		}
	}
	return -1
}

// trimBlank drops leading and trailing blank lines.
func trimBlank(lines []string) []string {
	for len(lines) > 0 && strings.TrimSpace(lines[0]) == "" {
		lines = lines[1:]
	}
	for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// collapseBlank reduces each run of blank lines outside fenced code to one.
func collapseBlank(lines []string) []string {
	var out []string
	fenced := fencedLines(lines)
	for i, line := range lines {
		if !fenced[i] && line == "" && len(out) > 0 && out[len(out)-1] == "" {
			continue
		}
		out = append(out, line)
	}
	return out
}
