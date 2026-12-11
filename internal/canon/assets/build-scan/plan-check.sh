# --- plan.md check (one fragment in every build script) ---
# Checks plan.md against the cycle document's `## Notes`: each line holds at
# most 110 characters unless it sits in a fenced code block or the text after
# its indentation, list marker, and IE label is one word or one AC pointer; no
# line ends with the pointer arrow; `## Ideas To Explore` holds `### Deferred`,
# then `### Open`, and every IE item sits under one of them.{{PLAN_CHECK_DIRECTION_NOTE}}
# Characters are the bytes outside 0x80 to 0xBF, so stock awk counts UTF-8.
# `## Ideas To Explore` also holds one `Highest IE number used: <N>` line above
# `### Deferred`: no IE item has a number above it, no two items share a
# number, and adjacent items have exactly one blank line between them. Against
# the plan.md at HEAD, the line's number never drops, and a new item's number
# is above the line at HEAD. No line in fenced code is an IE item or the line.

# _plan_scan prints one "plan.md:<line>: <problem>; <recovery>" line per finding
# and fails only when plan.md cannot be read. It skips the comparison with HEAD
# when git cannot read plan.md there or that file holds no line.
_plan_scan() {
  [ -f plan.md ] || return 0
  local head_plan
  head_plan=$(GIT_NO_LAZY_FETCH=1 git show HEAD:./plan.md 2>/dev/null) || head_plan=''
  printf '%s\n' "$head_plan" | LC_ALL=C awk -v direction={{PLAN_CHECK_DIRECTION}} '
    function problem(line, text) { printf "plan.md:%d: %s\n", line, text }
    # ienumber reads the number of an IE item line.
    function ienumber(line,   s) {
      s = line
      sub(/^- IE/, "", s)
      sub(/:.*$/, "", s)
      return s + 0
    }
    # fenceline reads a fence line: a run of 3 or more backticks or tildes.
    # Only a bare run of the same mark, as long or longer, closes the block.
    function fenceline(line,   s, n, rest) {
      s = line
      sub(/^[ \t]*/, "", s)
      fc = substr(s, 1, 1)
      if (fc != "`" && fc != "~") return 0
      n = 0
      while (substr(s, n + 1, 1) == fc) n++
      if (n < 3) return 0
      rest = substr(s, n + 1)
      sub(/[ \t]+$/, "", rest)
      if (fc == "`" && index(rest, "`")) return 0
      fn = n
      finfo = (rest != "")
      return 1
    }
    { sub(/\r$/, "") }
    # The first input is the plan.md at HEAD. Note its line and its item numbers.
    pass == "head" {
      if (fenceline($0)) {
        if (fchar == "") { fchar = fc; fcount = fn }
        else if (fc == fchar && fn >= fcount && !finfo) fchar = ""
        next
      }
      if (fchar != "") next
      if ($0 ~ /^## /) hideas = ($0 == "## Ideas To Explore")
      else if (hideas && ($0 == "### Deferred" || $0 == "### Open")) hbelow = 1
      else if ($0 ~ /^Highest IE number used: [0-9]+$/ && hideas && !hbelow && !hhave) { hhave = 1; hnum = substr($0, 25) + 0 }
      else if ($0 ~ /^- IE[0-9]+: /) hitem[ienumber($0)] = 1
      next
    }
    FNR == 1 { fchar = "" }
    fenceline($0) {
      if (fchar == "") { fchar = fc; fcount = fn }
      else if (fc == fchar && fn >= fcount && !finfo) fchar = ""
      after = 0
      initem = 0
      next
    }
    fchar != "" { next }
    {
      rest = $0
      chars = length($0) - gsub(/[\200-\277]/, "", rest)
      if (chars > 110) {
        rest = $0
        sub(/^[ \t]*/, "", rest)
        sub(/^[-*+] /, "", rest)
        sub(/^IE[0-9]+: /, "", rest)
        if (index(rest, " ") && rest !~ /^→ govna\/ac[0-9]+-[^ ]+\.md$/)
          problem(FNR, "line has " chars " characters; wrap it at a space within 110 characters")
      }
      if ($0 ~ /→[ \t]*$/) problem(FNR, "line ends with →; keep → and its pointer path on one line")
    }
    # Spacing: an item is its first line plus the indented lines that continue
    # it, and two items are adjacent when only blank lines separate them.
    {
      if ($0 ~ /^- IE[0-9]+: /) {
        if (after && blanks != 1)
          problem(FNR, "IE item follows the item above with " blanks " blank lines; keep exactly one blank line between adjacent IE items")
        after = 1
        initem = 1
        blanks = 0
      } else if ($0 == "") {
        if (after) blanks++
        initem = 0
      } else if (!(initem && $0 ~ /^[ \t]/)) {
        after = 0
        initem = 0
      }
    }
    /^Highest IE number used: [0-9]+$/ {
      if (!ideas || deferred || open) {
        misplaced = 1
        problem(FNR, "Highest IE number used line sits in the wrong place; move it into ## Ideas To Explore, above ### Deferred")
      } else if (have)
        problem(FNR, "second Highest IE number used line; keep one line above ### Deferred")
      else {
        have = 1
        highest = substr($0, 25) + 0
        highline = FNR
      }
    }
    /^## / {
      ideas = ($0 == "## Ideas To Explore")
      sub_ = ""
      if (ideas) { seen = 1; ideasline = FNR }
      if (direction && $0 == "## Product Direction")
        problem(FNR, "## Product Direction belongs in arch.md; move the section body to that section, right before ## Conventions")
      next
    }
    /^### / && ideas {
      sub_ = ""
      if ($0 == "### Deferred") {
        if (open) problem(FNR, "### Deferred follows ### Open; put ### Deferred first")
        deferred = 1
        sub_ = "deferred"
      } else if ($0 == "### Open") {
        open = 1
        sub_ = "open"
      }
      next
    }
    /^- IE[0-9]+: / {
      if (!ideas || sub_ == "") problem(FNR, "IE item sits outside ### Deferred and ### Open; move it under one of them")
      k = ienumber($0)
      if (k in used)
        problem(FNR, "IE" k " repeats the number of an earlier item; number it one above the Highest IE number used line and raise that line")
      used[k] = 1
      items++
      itemnum[items] = k
      itemline[items] = FNR
    }
    END {
      if (!seen) problem(1, "no ## Ideas To Explore section; add it with ### Deferred and ### Open")
      else {
        if (!deferred) problem(ideasline, "## Ideas To Explore lacks ### Deferred; add it before ### Open")
        if (!open) problem(ideasline, "## Ideas To Explore lacks ### Open; add it after ### Deferred")
        if (!have && !misplaced)
          problem(ideasline, "## Ideas To Explore lacks a Highest IE number used line; add \"Highest IE number used: <N>\" above ### Deferred, with the highest IE number ever used")
      }
      if (have) {
        for (i = 1; i <= items; i++)
          if (itemnum[i] > highest)
            problem(itemline[i], "IE" itemnum[i] " is above Highest IE number used: " highest "; raise that line to the highest IE number")
      }
      if (hhave) {
        if (have && highest < hnum)
          problem(highline, "Highest IE number used dropped from " hnum " to " highest "; restore " hnum " or a higher number")
        for (i = 1; i <= items; i++)
          if (!(itemnum[i] in hitem) && itemnum[i] <= hnum)
            problem(itemline[i], "IE" itemnum[i] " is a new item, but the committed Highest IE number used is " hnum "; number it one above the line and raise the line")
      }
    }
  ' pass=head - pass=cur plan.md
}

# _plan_check runs the plan.md check as one build or prep step and fails on a
# finding.
_plan_check() {
  local findings count
  printf '\n%s\n' "$(yel7 '==> Check plan.md line width and layout')"
  if [ ! -f plan.md ]; then
    printf '    %s\n' 'No plan.md; nothing to check.'
    return 0
  fi
  findings=$(_plan_scan) || {
    printf 'plan.md check: reading plan.md failed; make plan.md readable and retry\n' >&2
    return 1
  }
  if [ -n "$findings" ]; then
    printf '%s\n' "$findings" | sed 's/^/    /'
    count=$(printf '%s\n' "$findings" | LC_ALL=C wc -l | tr -d ' ')
    printf 'plan.md check found %s issue(s)\n' "$count" >&2
    return 1
  fi
  printf '    %s\n' 'plan.md lines fit and its IE items sit under ### Deferred or ### Open.'
}
# --- end plan.md check ---
