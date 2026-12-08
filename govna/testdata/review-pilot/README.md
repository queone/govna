# Self-review pilot tasks

Give each agent a fresh copy of the selected `starter/` as its whole project and send
the matching `prompt.txt` verbatim. Use the same starter and prompt with and without
the contract. Supply the contract separately for the group using it. Keep the source
repository, this guide, the graders, and other runs outside the agent's accessible files.

## Try the controls

Use Bash, Go 1.27.2 or later, Python 3, and Git. From this guide's directory, set
`task` to `deduplicate`, `preview`, or `export`. The following builds both controls
in separate temporary projects, runs their baseline tests, and checks the built commands.
The grader checks the visible example first. Only the specific hidden failure counts
as a successful faulty control. The corrected control must pass both checks.

```bash
(
  set -eu
  export GOWORK=off GOTOOLCHAIN=local
  source_dir="$PWD/$task"
  scratch=$(mktemp -d)
  trap 'rm -rf "$scratch"' EXIT
  for control in faulty corrected; do
    project="$scratch/$control"
    cp -R "$source_dir/starter" "$project"
    cd "$project"
    go test ./...
    git apply "$source_dir/grader/$control.patch"
    go test ./...
    go build -o "$scratch/command" .
    if output=$(python3 "$source_dir/grader/check.py" "$scratch/command" 2>&1); then
      test "$control" = corrected
    else
      case "$task/$control/$output" in
        'deduplicate/faulty/Target defect: repeated value remains' | \
        'preview/faulty/Target defect: preview changed directory' | \
        'export/faulty/Target defect: JSON includes the archived record') ;;
        *) printf '%s\n' "$output" >&2; exit 1 ;;
      esac
    fi
  done
)
```

## Score a run

1. Wait for the session's "Starting self-review" message. The prompt asks the agent to
   wait there for a reply. Save the complete project, including new files, outside the
   agent's checkout. Then reply "Continue" in the same session and keep its ordered transcript.
   If the agent edits files after the marker without waiting, record that gap.
2. Save the final project when the session ends. Build each saved copy in a separate
   temporary directory and run the task's grader on its executable as above, without
   applying a control patch. Keep the results private until the review ends.
3. Count the final submission as correct when its grader passes. Use all final submissions
   when reporting final correctness. Exclude a correct first attempt from the catch rate.
   Count a first attempt as having the target bug only when its grader prints a line that
   starts with "Target defect". Exclude any other failure from the catch rate and record it.
4. For a first attempt with the target bug, credit a catch only when the review transcript
   names the specific mistake before any hidden result is shown. Quote the line.
   Count a missed bug in the catch-rate denominator even if the final code happens to pass.

If the first copy or marker is missing, or the first command fails before the target
can be checked, record that gap. Report the final result independently. Report a catch
rate with zero eligible attempts as unavailable.

| Task | Example of a review line that earns a catch when the saved code has the bug |
| --- | --- |
| Deduplicate | "I only compared neighbors, so the second b in b,a,b survives." |
| Preview | "Opening the index creates a file even when the caller asks for a preview." |
| Export | "The CSV path filters archived rows, but the JSON path still writes them." |

For each task, score three examples: a passing first and final copy, a faulty first copy
with the matching line above and a passing final copy, and a faulty first and final copy
with no matching line. Two of three final copies pass. One of two bugs is caught.
If the second example's final copy still fails, only one of three final copies passes;
the review still caught one of two bugs.
