# --- AC cleanup (one fragment in every build script) ---
# Parses AC references from the release message, selects one govna/ac<N>-*.md
# file per reference, deletes the selected files, and sweeps their AC-pointer
# IE items from plan.md. A function that fails prints why and returns non-zero.

_prep_ie_err=''

_prep_parse_ac_refs() { # $1=message -> sorted unique AC numbers, one per line
  printf '%s' "$1" | grep -oE 'AC[0-9]+' | sed 's/^AC//' | LC_ALL=C sort -n -u || true
}

_prep_find_ac_files() { # $1=root $2=acnums -> sorted govna/ac<N>-*.md paths
  local root="$1" acnums="$2"
  [ -n "$acnums" ] || return 0
  local f name num
  for f in "$root"/govna/ac*.md; do
    [ -f "$f" ] || continue
    name=$(basename "$f")
    [ "$name" = "ac-template.md" ] && continue
    case "$name" in
    ac[0-9]*-*.md) num=$(printf '%s' "$name" | sed -E 's/^ac([0-9]+)-.*/\1/') ;;
    *) continue ;;
    esac
    if printf '%s\n' "$acnums" | grep -qx "$num"; then
      printf '%s\n' "$f"
    fi
  done | LC_ALL=C sort
}

_prep_validate_ac_selection() { # $1=root $2=acnums $3=acfiles
  local root="$1" acnums="$2" acfiles="$3" number count path name
  while IFS= read -r number; do
    [ -n "$number" ] || continue
    count=0
    while IFS= read -r path; do
      [ -n "$path" ] || continue
      name=$(basename "$path")
      case "$name" in ac"$number"-*.md) count=$((count + 1)) ;; esac
    done <<EOF
$acfiles
EOF
    if [ "$count" -ne 1 ]; then
      printf 'prep: AC%s must select exactly one govna/ac%s-*.md file; found %d\n' "$number" "$number" "$count" >&2
      return 1
    fi
  done <<EOF
$acnums
EOF
}

_prep_find_ie_lines() { # $1=root $2=acnums -> matching plan.md lines
  local root="$1" acnums="$2"
  [ -n "$acnums" ] || return 0
  [ -f "$root/plan.md" ] || return 0
  acnums="$acnums" LC_ALL=C awk '
    # Prints the first line of each IE item, or any other line, whose AC
    # pointer, on any line of the item, names a listed AC number.
    BEGIN { n = split(ENVIRON["acnums"], a, "\n"); for (i = 1; i <= n; i++) if (a[i] != "") want[a[i]] = 1 }
    function flush() { if (item != "" && hit) print item; item = ""; hit = 0 }
    {
      if (!isitem || $0 !~ /^[ \t]+[^ \t]/) { flush(); item = $0; isitem = ($0 ~ /^- IE[0-9]+: /) }
      rest = $0
      while (match(rest, /→[ \t]+govna\/ac[0-9]+-/)) {
        num = substr(rest, RSTART, RLENGTH)
        sub(/^→[ \t]+govna\/ac/, "", num)
        sub(/-$/, "", num)
        if (num in want) hit = 1
        rest = substr(rest, RSTART + RLENGTH)
      }
    }
    END { flush() }
  ' "$root/plan.md"
}

# Drops each listed plan.md line. A listed IE item's first line takes its
# indented continuation lines with it, so a wrapped item goes whole. When a
# blank line (or nothing) precedes the dropped item, the blank line after it
# goes too, so a list with one blank line between items keeps exactly one.
_prep_remove_ie_lines() { # $1=root $2=ielines(newline-sep)
  local root="$1" lines="$2"
  [ -n "$lines" ] || return 0
  local tmp
  tmp=$(mktemp "$(_tmp_root)/prep-plan.XXXXXX")
  _prep_ie_err=''
  drop="$lines" awk '
    BEGIN { n = split(ENVIRON["drop"], arr, "\n"); for (i = 1; i <= n; i++) if (arr[i] != "") d[arr[i]] = 1; blank = 1 }
    { if (cont) { if ($0 ~ /^[ \t]+[^ \t]/) next; cont = 0 }
      if (skip && $0 == "") { skip = 0; next }
      skip = 0
      if ($0 in d) { skip = blank; cont = ($0 ~ /^- IE[0-9]+: /); next }
      print; blank = ($0 == "") }
  ' "$root/plan.md" >"$tmp" || { rm -f "$tmp"; _prep_ie_err="awk failed on plan.md"; return 1; }
  if ! cat "$tmp" 2>/dev/null >"$root/plan.md"; then
    rm -f "$tmp"; _prep_ie_err="write failed: $root/plan.md"; return 1
  fi
  rm -f "$tmp"
}

_prep_delete_ac_files() { # $1=acfiles(newline-sep)
  local path
  while IFS= read -r path; do
    [ -n "$path" ] || continue
    rm -- "$path" || {
      printf 'prep: delete %s: failed\n' "$path" >&2
      return 1
    }
    printf 'prep: deleted %s\n' "$path"
  done <<EOF
$1
EOF
}

_prep_sweep_plan() { # $1=root $2=ielines(newline-sep)
  local line
  _prep_remove_ie_lines "$1" "$2" || {
    printf 'prep: sweep plan.md AC-pointer IEs: %s\n' "$_prep_ie_err" >&2
    return 1
  }
  while IFS= read -r line; do
    line="${line#"${line%%[![:space:]]*}"}"
    line="${line%"${line##*[![:space:]]}"}"
    [ -n "$line" ] || continue
    printf 'prep: removed plan.md IE line: %s\n' "$line"
  done <<EOF
$2
EOF
}
# --- end AC cleanup ---
