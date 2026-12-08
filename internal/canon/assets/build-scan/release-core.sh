# --- release core (one fragment in every build script) ---
# Go's release and prep safety checks, shared by every stack. Release records
# the candidate tree before approval, refuses a later change, verifies the
# staged and committed trees, reuses an approved commit on a rerun, and tags
# only verified HEAD. Prep compares the paths and content it changed with the
# ones it planned. Each stack defines _release_stack_validate,
# _release_stack_sequence, _release_stack_after_commit, _release_stack_tag,
# _release_validate_prepared, _rel_choose_branch_push, _prep_apply_version_bump
# for its version targets, and _failure.

_git_err=''
_rel_tag_for_recovery=''
_rel_tag_annotate="${_rel_tag_annotate:-0}" # DOC sets 1 for an annotated tag
_release_core_dir=''
_release_after_commit_done=''
_prep_owned_dir=''
_prep_before_tree=''
_prep_required_paths=''

_go_quote() {
  printf '%s' "$1" | LC_ALL=C awk '
    BEGIN { for (i = 1; i < 256; i++) ord[sprintf("%c", i)] = i; printf "\"" }
    { if (NR > 1) printf "\\n"
      n = length($0)
      for (i = 1; i <= n; i++) {
        c = substr($0, i, 1); b = ord[c]
        if (c == "\\") printf "\\\\"
        else if (c == "\"") printf "\\\""
        else if (b == 7) printf "\\a"
        else if (b == 8) printf "\\b"
        else if (b == 9) printf "\\t"
        else if (b == 10) printf "\\n"
        else if (b == 11) printf "\\v"
        else if (b == 12) printf "\\f"
        else if (b == 13) printf "\\r"
        else if (b < 32 || b == 127) printf "\\x%02x", b
        else printf "%s", c
      }
    }
    END { printf "\"" }
  '
}

_run_git() {
  local name="$1"
  shift
  printf '%s %s\n' "$(yel7 'running:')" "$(grn3 "git $*")"
  local rc=0
  git "$@" || rc=$?
  if [ "$rc" -ne 0 ]; then
    _git_err="$name failed: exit status $rc"
    return 1
  fi
}

_rel_step() {
  local name="$1" completed="$2"
  shift 2
  if _run_git "$name" "$@"; then
    return 0
  fi
  _recovery_error "$name" "$_rel_tag_for_recovery" "$completed" "$_git_err" >&2
  return 1
}

_recovery_error() {
  local step="$1" tag="$2" completed="$3" giterr="$4"
  printf '%s failed: %s\n' "$step" "$giterr"
  [ -z "$completed" ] && return 0
  printf '\ncompleted before failure: %s\n' "$completed"
  case ",$completed," in
  *", git push tag,"*)
    printf '\nrecovery: tag %s was pushed but the branch push failed\n' "$tag"
    printf '  to retry: git %s\n' "${_rel_push_branch_args[*]}"
    ;;
  *", git tag,"*)
    printf '\nrecovery: tag %s exists locally but was not pushed\n' "$tag"
    printf '  to retry push: git push origin %s && git %s\n' "$tag" "${_rel_push_branch_args[*]}"
    printf '  to remove tag: git tag -d %s\n' "$tag"
    ;;
  *"git commit"*)
    printf '\nrecovery: the approved release commit exists without tag %s\n' "$tag"
    printf '  fix the reported problem, then rerun the same two-argument release command\n'
    ;;
  *"git add"*)
    printf '\nrecovery: the repository index may contain the approved candidate\n'
    printf '  inspect the index and working tree before retrying the release command\n'
    ;;
  esac
}

_rel_refuse_detached_head() {
  git symbolic-ref -q HEAD >/dev/null 2>&1 && return 0
  _failure 'release: HEAD is detached; check out the release branch and rerun the release command'
  return 1
}

_head_is_unborn() {
  local ref
  ref=$(git symbolic-ref -q HEAD 2>/dev/null) || return 1
  ! git rev-parse -q --verify "$ref" >/dev/null 2>&1
}

_empty_tree() {
  git hash-object -t tree /dev/null 2>/dev/null
}

_capture_worktree_tree() { # $1=temporary index path $2=error prefix (optional)
  local index="$1" prefix="${2:-release}" tree
  rm -f -- "$index"
  # A repository with no commits starts from an empty temporary index.
  if ! _head_is_unborn; then
    GIT_INDEX_FILE="$index" git read-tree HEAD >/dev/null 2>&1 || {
      _failure "$prefix: initialize temporary candidate index failed"
      return 1
    }
  fi
  GIT_INDEX_FILE="$index" git add -A -- . >/dev/null 2>&1 || {
    _failure "$prefix: capture candidate files in temporary index failed"
    return 1
  }
  tree=$(GIT_INDEX_FILE="$index" git write-tree 2>/dev/null) || {
    _failure "$prefix: write candidate tree failed"
    return 1
  }
  printf '%s' "$tree"
}

_verify_release_commit() { # $1=approved tree $2=message
  local approved_tree="$1" message="$2" committed_tree
  committed_tree=$(git rev-parse 'HEAD^{tree}' 2>/dev/null) || {
    _failure 'release: resolve committed tree failed'
    return 1
  }
  [ "$committed_tree" = "$approved_tree" ] || {
    _failure 'release: new commit differs from the approved candidate tree'
    return 1
  }
  [ "$(git show -s --format=%B HEAD 2>/dev/null)" = "$message" ] || {
    _failure 'release: new commit message differs from the approved release message'
    return 1
  }
  [ -z "$(git status --porcelain --untracked-files=all 2>/dev/null)" ] || {
    _failure 'release: working tree is not clean after commit'
    return 1
  }
}

_release_core_run() { # $1=tag $2=message; needs _release_core_dir
  local tag="$1" message="$2" candidate_tree approved_head='' base_tree retry=0 status
  _rel_tag_for_recovery="$tag"

  _release_stack_validate "$tag" "$message" || return 1
  _rel_refuse_detached_head || return 1
  _rel_choose_branch_push
  _release_validate_prepared "$tag" "$message" || return 1
  candidate_tree=$(_capture_worktree_tree "$_release_core_dir/candidate.index") || return 1
  status=$(git status --porcelain --untracked-files=all 2>/dev/null) || {
    _failure 'release: inspect index and working tree failed'
    return 1
  }
  # A repository with no commits has no HEAD: the release creates the first
  # commit, so the candidate is compared with the empty tree and never retried.
  if _head_is_unborn; then
    base_tree=$(_empty_tree) || {
      _failure 'release: resolve the empty tree failed; check the Git installation and retry'
      return 1
    }
  else
    approved_head=$(git rev-parse HEAD 2>/dev/null) || {
      _failure 'release: resolve HEAD failed'
      return 1
    }
    base_tree=$(git rev-parse 'HEAD^{tree}' 2>/dev/null) || base_tree=''
  fi
  if [ -n "$approved_head" ] && [ -z "$status" ]; then
    if [ "$(git show -s --format=%B HEAD 2>/dev/null)" != "$message" ]; then
      _failure 'release: clean tree is not a retry because the full HEAD commit message differs from the release message'
      return 1
    fi
    retry=1
  elif [ "$candidate_tree" = "$base_tree" ]; then
    _failure 'release: no candidate tree changes are available to commit'
    return 1
  fi

  printf '%s %s\n' "$(yel7 'release tag:')" "$(grn3 "$tag")"
  printf '%s %s\n' "$(yel7 'release message:')" "$(grn3 "$(_go_quote "$message")")"
  printf '%s %s\n' "$(yel7 'remote:')" "$(cya4 'origin')"
  if [ "$retry" -eq 1 ]; then
    printf '%s\n' "$(yel7 "$(printf '\nRetry commit files:')")"
    git diff-tree --no-commit-id --name-status -r HEAD || return 1
  elif [ -n "$approved_head" ]; then
    printf '%s\n' "$(yel7 "$(printf '\nCandidate tree files:')")"
    git diff --name-status HEAD "$candidate_tree" || return 1
  else
    printf '%s\n' "$(yel7 "$(printf '\nCandidate tree files:')")"
    git diff --name-status "$base_tree" "$candidate_tree" || return 1
  fi

  printf '%s\n' "$(yel7 "$(printf '\nrelease sequence:')")"
  if [ "$retry" -eq 1 ]; then
    printf '%s\n' '- reuse the displayed clean HEAD commit'
  else
    printf '%s\n' '- git add -A and verify the staged tree'
    printf -- '- git commit -m %s and verify the committed tree\n' "$(_go_quote "$message")"
  fi
  _release_stack_sequence
  if [ "$_rel_tag_annotate" -eq 1 ]; then
    printf -- '- git tag -a %s -m %s\n' "$tag" "$(_go_quote "$message")"
  else
    printf '%s\n' "- git tag $tag"
  fi
  printf '%s\n' "- git push origin $tag"
  printf '%s\n' "- git ${_rel_push_branch_args[*]}"

  printf '%s' "$(yel7 'Review the file list and sequence above. Proceed with release? (y/N): ')"
  local answer=''
  if [ "$_rel_assume_yes" -eq 1 ]; then
    answer=y
    printf '%s\n' 'y (--yes)'
  else
    IFS= read -r answer || true
  fi
  case "$answer" in
  y | Y) ;;
  *)
    printf 'release aborted\n' >&2
    return 1
    ;;
  esac

  local current_tree completed=''
  if [ "$retry" -eq 1 ]; then
    [ -z "$(git status --porcelain --untracked-files=all 2>/dev/null)" ] || {
      _failure 'release: retry tree changed after approval'
      return 1
    }
    [ "$(git rev-parse HEAD 2>/dev/null)" = "$approved_head" ] || {
      _failure 'release: retry HEAD changed after approval'
      return 1
    }
    [ "$(git show -s --format=%B HEAD 2>/dev/null)" = "$message" ] || {
      _failure 'release: retry commit message changed after approval'
      return 1
    }
    _release_validate_prepared "$tag" "$message" || return 1
    completed='git commit (retry)'
  else
    current_tree=$(_capture_worktree_tree "$_release_core_dir/recheck.index") || return 1
    [ "$current_tree" = "$candidate_tree" ] || {
      _failure 'release: candidate tree changed after approval; nothing was staged'
      return 1
    }
    _rel_step 'git add' "$completed" add -A -- . || return 1
    completed='git add'
    [ "$(git write-tree 2>/dev/null)" = "$candidate_tree" ] || {
      _failure 'release: staged tree differs from the approved candidate; inspect the index before retrying'
      return 1
    }
    _rel_step 'git commit' "$completed" commit -m "$message" || return 1
    completed='git add, git commit'
    _verify_release_commit "$candidate_tree" "$message" || return 1
  fi

  _release_after_commit_done=''
  _release_stack_after_commit "$tag" || return 1
  [ -z "$_release_after_commit_done" ] || completed="$completed, $_release_after_commit_done"
  _release_stack_tag "$tag" "$message" "$completed" || return 1
  completed="$completed, git tag"
  [ "$(git rev-parse "$tag^{commit}" 2>/dev/null)" = "$(git rev-parse HEAD 2>/dev/null)" ] || {
    _failure 'release: created tag does not identify verified HEAD; push was not attempted'
    return 1
  }
  _rel_step 'git push tag' "$completed" push origin "$tag" || return 1
  completed="$completed, git push tag"
  _rel_step 'git push branch' "$completed" "${_rel_push_branch_args[@]}" || return 1
}

# _release_temp_root resolves a writable temporary root outside the worktree,
# including when TMPDIR is relative or points through a symbolic link.
_release_temp_root() { # $1=operation for failure context
  local operation="$1" worktree candidate resolved
  worktree=$(git rev-parse --show-toplevel 2>/dev/null) || worktree="$PWD"
  worktree=$(cd "$worktree" && pwd -P) || return 1
  for candidate in "${TMPDIR:-/tmp}" /tmp /var/tmp; do
    resolved=$(cd "$candidate" 2>/dev/null && pwd -P) || continue
    [ -w "$resolved" ] || continue
    case "$resolved/" in "$worktree/"*) continue ;; esac
    printf '%s\n' "$resolved"
    return 0
  done
  _failure "$operation: no writable temporary directory outside the worktree; set TMPDIR to an external writable directory and retry"
  return 1
}

# _release_core_main runs _release_core_run with an invocation-owned
# directory for its candidate index, removed on every handled exit.
_release_core_main() { # $1=tag $2=message
  local rc=0 temp_root
  temp_root=$(_release_temp_root release) || return 1
  _release_core_dir=$(mktemp -d "$temp_root/govna-release.XXXXXX") || {
    _failure 'release: create invocation-owned temporary directory failed'
    return 1
  }
  local TMPDIR="$temp_root"
  export TMPDIR
  trap '_release_core_cleanup' EXIT
  trap '_release_core_signal_exit 129' HUP
  trap '_release_core_signal_exit 130' INT
  trap '_release_core_signal_exit 143' TERM
  _release_core_run "$1" "$2" || rc=$?
  _release_core_cleanup
  trap - EXIT HUP INT TERM
  return "$rc"
}

_release_core_cleanup() {
  [ -z "$_release_core_dir" ] || [ ! -d "$_release_core_dir" ] || rm -rf -- "$_release_core_dir"
  _release_core_dir=''
}

_release_core_signal_exit() { # $1=conventional signal exit status
  trap - EXIT HUP INT TERM
  _release_core_cleanup
  exit "$1"
}

_cleanup_prep_owned() {
  local path="$_prep_owned_dir"
  _prep_owned_dir=''
  [ -z "$path" ] || [ ! -d "$path" ] || rm -rf -- "$path"
}

_prep_signal_exit() { # $1=conventional signal exit status
  local status="$1"
  trap - EXIT HUP INT TERM
  if ! _cleanup_prep_owned; then :; fi
  exit "$status"
}

# _prep_owned_open creates the invocation-owned prep directory and removes it
# on every handled exit; _prep_owned_close removes it and clears the traps.
_prep_owned_open() {
  local temp_root
  temp_root=$(_release_temp_root prep) || return 1
  _prep_owned_dir=$(mktemp -d "$temp_root/govna-prep.XXXXXX") || {
    printf 'prep: create invocation-owned temporary directory failed\n' >&2
    return 1
  }
  export TMPDIR="$temp_root"
  trap '_cleanup_prep_owned' EXIT
  trap '_prep_signal_exit 129' HUP
  trap '_prep_signal_exit 130' INT
  trap '_prep_signal_exit 143' TERM
}

_prep_owned_close() {
  _cleanup_prep_owned
  trap - EXIT HUP INT TERM
}

_prep_trim_line() { # $1=line -> the line without leading and trailing space
  local s="$1"
  s="${s#"${s%%[![:space:]]*}"}"
  s="${s%"${s##*[![:space:]]}"}"
  printf '%s' "$s"
}

_prep_expected_paths() { # root vtargets ctargets acfiles ielines
  local root="$1" vtargets="$2" ctargets="$3" acfiles="$4" ielines="$5" path kind tab
  tab=$(printf '\t')
  {
    while IFS="$tab" read -r path kind; do
      [ -n "$path" ] && printf '%s\n' "${path#"$root"/}"
    done <<EOF
$vtargets
EOF
    while IFS= read -r path; do
      [ -n "$path" ] && printf '%s\n' "${path#"$root"/}"
    done <<EOF
$ctargets
EOF
    while IFS= read -r path; do
      [ -n "$path" ] && printf '%s\n' "${path#"$root"/}"
    done <<EOF
$acfiles
EOF
    [ -z "$ielines" ] || printf '%s\n' 'plan.md'
  } | LC_ALL=C sort -u
}

_prep_prepare_expected_files() { # root vtargets ctargets version message ielines
  local root="$1" vtargets="$2" ctargets="$3" version="$4" message="$5" ielines="$6"
  local expected_root="$_prep_owned_dir/expected" path kind relative tab
  tab=$(printf '\t')
  while IFS="$tab" read -r path kind; do
    [ -n "$path" ] || continue
    relative="${path#"$root"/}"
    mkdir -p "$expected_root/$(dirname "$relative")" || return 1
    cp "$path" "$expected_root/$relative" || return 1
    _prep_apply_version_bump "$expected_root/$relative" "$kind" "$version" || return 1
  done <<EOF
$vtargets
EOF
  while IFS= read -r path; do
    [ -n "$path" ] || continue
    relative="${path#"$root"/}"
    mkdir -p "$expected_root/$(dirname "$relative")" || return 1
    cp "$path" "$expected_root/$relative" || return 1
    _prep_apply_changelog_insert "$expected_root/$relative" "$version" "$message" || return 1
  done <<EOF
$ctargets
EOF
  if [ -n "$ielines" ]; then
    mkdir -p "$expected_root" || return 1
    cp "$root/plan.md" "$expected_root/plan.md" || return 1
    _prep_remove_ie_lines "$expected_root" "$ielines" || return 1
  fi
}

_prep_verify_expected_files() { # root vtargets ctargets ielines
  local root="$1" vtargets="$2" ctargets="$3" ielines="$4"
  local expected_root="$_prep_owned_dir/expected" path kind relative tab
  tab=$(printf '\t')
  while IFS="$tab" read -r path kind; do
    [ -n "$path" ] || continue
    relative="${path#"$root"/}"
    cmp -s "$expected_root/$relative" "$path" || {
      printf 'prep: %s differs from its planned version transformation\n' "$relative" >&2
      return 1
    }
  done <<EOF
$vtargets
EOF
  while IFS= read -r path; do
    [ -n "$path" ] || continue
    relative="${path#"$root"/}"
    cmp -s "$expected_root/$relative" "$path" || {
      printf 'prep: %s differs from its planned changelog transformation\n' "$relative" >&2
      return 1
    }
  done <<EOF
$ctargets
EOF
  if [ -n "$ielines" ] && ! cmp -s "$expected_root/plan.md" "$root/plan.md"; then
    printf 'prep: plan.md differs from its planned pointer removals\n' >&2
    return 1
  fi
}

_prep_verify_shared_result() { # root ctargets version message acfiles ielines
  local root="$1" ctargets="$2" version="$3" message="$4" acfiles="$5" ielines="$6"
  local path line
  while IFS= read -r path; do
    [ -n "$path" ] || continue
    _validate_changelog_release_row "$path" "$version" "$message" || {
      printf 'prep: %s\n' "$_prep_cl_err" >&2
      return 1
    }
  done <<EOF
$ctargets
EOF
  while IFS= read -r path; do
    [ -n "$path" ] || continue
    if [ -e "$path" ] || [ -L "$path" ]; then
      printf 'prep: planned AC deletion remains: %s\n' "$path" >&2
      return 1
    fi
  done <<EOF
$acfiles
EOF
  while IFS= read -r line; do
    [ -n "$line" ] || continue
    if [ -f "$root/plan.md" ] && grep -Fqx -- "$line" "$root/plan.md"; then
      printf 'prep: planned plan.md pointer remains: %s\n' "$(_prep_trim_line "$line")" >&2
      return 1
    fi
  done <<EOF
$ielines
EOF
}

# _prep_plan_begin captures the tree before prep's first build or write and
# prepares the expected content of every planned file. A planned file whose
# expected content equals its current content need not change.
_prep_plan_begin() { # root vtargets ctargets version message acfiles ielines
  local root="$1" vtargets="$2" ctargets="$3" version="$4" message="$5" acfiles="$6" ielines="$7"
  local planned path
  _prep_before_tree=$(_capture_worktree_tree "$_prep_owned_dir/before.index" prep) || return 1
  _prep_prepare_expected_files "$root" "$vtargets" "$ctargets" "$version" "$message" "$ielines" || return 1
  planned=$(_prep_expected_paths "$root" "$vtargets" "$ctargets" "$acfiles" "$ielines")
  _prep_required_paths=$(
    while IFS= read -r path; do
      [ -n "$path" ] || continue
      if [ -f "$_prep_owned_dir/expected/$path" ] && cmp -s "$_prep_owned_dir/expected/$path" "$root/$path"; then
        continue
      fi
      printf '%s\n' "$path"
    done <<EOF
$planned
EOF
  )
}

# _prep_check_planned_paths fails unless the changed paths are the required
# ones plus any path that matches a pattern in optional.
_prep_check_planned_paths() { # before after required optional(newline-separated patterns)
  local before="$1" after="$2" required="$3" optional="$4" actual path pattern allowed bad=0
  actual=$(git diff --name-only "$before" "$after" 2>/dev/null) || {
    printf 'prep: compare planned and resulting trees failed\n' >&2
    return 1
  }
  while IFS= read -r path; do
    [ -n "$path" ] || continue
    printf '%s\n' "$actual" | grep -Fqx -- "$path" || bad=1
  done <<EOF
$required
EOF
  while IFS= read -r path; do
    [ -n "$path" ] || continue
    printf '%s\n' "$required" | grep -Fqx -- "$path" && continue
    allowed=0
    while IFS= read -r pattern; do
      [ -n "$pattern" ] || continue
      # shellcheck disable=SC2053 # pattern is a glob on purpose
      [[ "$path" == $pattern ]] && allowed=1
    done <<EOF
$optional
EOF
    [ "$allowed" -eq 1 ] || bad=1
  done <<EOF
$actual
EOF
  if [ "$bad" -ne 0 ]; then
    printf 'prep: resulting paths differ from the planned transformations\nplanned:\n%s\nresult:\n%s\n' \
      "$required" "$actual" >&2
    return 1
  fi
}

# _prep_plan_verify captures the tree after prep's last write and any
# post-change build, then checks the changed paths and every planned file.
_prep_plan_verify() { # root vtargets ctargets version message acfiles ielines optional
  local root="$1" vtargets="$2" ctargets="$3" version="$4" message="$5" acfiles="$6" ielines="$7" optional="$8"
  local after
  after=$(_capture_worktree_tree "$_prep_owned_dir/after.index" prep) || return 1
  _prep_check_planned_paths "$_prep_before_tree" "$after" "$_prep_required_paths" "$optional" || return 1
  _prep_verify_expected_files "$root" "$vtargets" "$ctargets" "$ielines" || return 1
  _prep_verify_shared_result "$root" "$ctargets" "$version" "$message" "$acfiles" "$ielines"
}

# _prep_release_class prints the release class of a version: dated release for
# a dated vYY.MM.DDa version; otherwise MAJOR, MINOR, or PATCH by the first
# part that differs from the tag git describe reports, or first release when
# that tag is missing or is not strict vX.Y.Z without leading zeros.
_prep_release_class() { # $1=version
  local latest old new part a b
  if printf '%s' "$1" | LC_ALL=C grep -Eq '^v[0-9]{2}\.(0[1-9]|1[0-2])\.(0[1-9]|[12][0-9]|3[01])[a-z]$'; then
    printf 'dated release'
    return 0
  fi
  latest=$(git describe --tags --abbrev=0 2>/dev/null) || latest=''
  local strict='^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$'
  if ! printf '%s' "$latest" | LC_ALL=C grep -Eq "$strict" ||
    ! printf '%s' "$1" | LC_ALL=C grep -Eq "$strict"; then
    printf 'first release'
    return 0
  fi
  old="${latest#v}."
  new="${1#v}."
  for part in MAJOR MINOR PATCH; do
    # Compare digit strings, which strict SemVer keeps free of leading zeros,
    # so no part can overflow.
    a="${old%%.*}" b="${new%%.*}"
    if [ "$a" != "$b" ]; then
      printf '%s' "$part"
      return 0
    fi
    old="${old#*.}"
    new="${new#*.}"
  done
  printf 'PATCH'
}

# _prep_emit_package_report prints the lean Package report after a prep that
# wrote files. The agent replaces the literal <reason> with the version reason.
_prep_emit_package_report() { # $1=version $2=message
  printf '\nPackage complete: %s, %s because <reason>.\n\n' "$1" "$(_prep_release_class "$1")"
  printf 'Run below to release:\n./build.sh %s %s\n' "$1" "$(_shell_quote "$2")"
}

fit_usage() {
  printf '%s\n' 'Usage: fit "release message"'
  printf '  %-16s %s\n' '-h, -?, --help' 'show this help'
  printf '\n%s\n' 'Check a provisional release message against every release-message rule
and write nothing: non-empty, 80 bytes or fewer, one line, and no |.'
}

# fit_main checks one provisional release message against every message rule
# that release enforces. It reads and writes no file.
fit_main() { # $1=message
  if [ "$#" -eq 1 ]; then
    case "$1" in -h | -\? | --help) fit_usage; return 0 ;; esac
  fi
  if [ "$#" -ne 1 ]; then
    printf 'usage: fit "release message"\n' >&2
    return 2
  fi
  local message="$1" mlen
  case "$message" in
  -*)
    printf 'fit: unsupported option %s; pass one release message or -h, -?, --help\n' "$(_go_quote "$message")" >&2
    return 2
    ;;
  esac
  if [ -z "$message" ]; then
    printf 'fit: message must be non-empty\n' >&2
    return 1
  fi
  mlen=$(_byte_len "$message")
  if [ "$mlen" -gt 80 ]; then
    printf 'fit: message must be 80 bytes or fewer (got %d)\n' "$mlen" >&2
    return 1
  fi
  case "$message" in
  *'|'*)
    printf 'fit: message must fit one Markdown table cell and cannot contain |\n' >&2
    return 1
    ;;
  *$'\n'* | *$'\r'*)
    printf 'fit: message must be one line\n' >&2
    return 1
    ;;
  esac
  printf 'fit: message fits (%d of 80 bytes)\n' "$mlen"
}
# --- end release core ---
