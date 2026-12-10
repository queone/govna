# --- plan.md check (one fragment in every build script) ---
# Checks plan.md against the cycle document's `## Notes`: each line holds at
# most 110 characters unless it sits in a fenced code block or the text after
# its indentation, list marker, and IE label is one word or one AC pointer; no
# line ends with the pointer arrow; `## Ideas To Explore` holds `### Deferred`,
# then `### Open`, and every IE item sits under one of them.{{PLAN_CHECK_DIRECTION_NOTE}}
# Characters are the bytes outside 0x80 to 0xBF, so stock awk counts UTF-8.

# _plan_scan prints one "plan.md:<line>: <problem>; <recovery>" line per finding
# and fails only when plan.md cannot be read.
_plan_scan() {
  [ -f plan.md ] || return 0
  LC_ALL=C awk -v direction={{PLAN_CHECK_DIRECTION}} '
    function problem(line, text) { printf "plan.md:%d: %s\n", line, text }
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
    fenceline($0) {
      if (fchar == "") { fchar = fc; fcount = fn }
      else if (fc == fchar && fn >= fcount && !finfo) fchar = ""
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
          problem(NR, "line has " chars " characters; wrap it at a space within 110 characters")
      }
      if ($0 ~ /→[ \t]*$/) problem(NR, "line ends with →; keep → and its pointer path on one line")
    }
    /^## / {
      ideas = ($0 == "## Ideas To Explore")
      sub_ = ""
      if (ideas) { seen = 1; ideasline = NR }
      if (direction && $0 == "## Product Direction")
        problem(NR, "## Product Direction belongs in arch.md; move the section body to that section, right before ## Conventions")
      next
    }
    /^### / && ideas {
      sub_ = ""
      if ($0 == "### Deferred") {
        if (open) problem(NR, "### Deferred follows ### Open; put ### Deferred first")
        deferred = 1
        sub_ = "deferred"
      } else if ($0 == "### Open") {
        open = 1
        sub_ = "open"
      }
      next
    }
    /^- IE[0-9]+: / {
      if (!ideas || sub_ == "") problem(NR, "IE item sits outside ### Deferred and ### Open; move it under one of them")
    }
    END {
      if (!seen) problem(1, "no ## Ideas To Explore section; add it with ### Deferred and ### Open")
      else {
        if (!deferred) problem(ideasline, "## Ideas To Explore lacks ### Deferred; add it before ### Open")
        if (!open) problem(ideasline, "## Ideas To Explore lacks ### Open; add it after ### Deferred")
      }
    }
  ' plan.md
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
