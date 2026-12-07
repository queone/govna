# --- CHANGELOG checks (one fragment in every build script) ---
# Checks CHANGELOG.md for the canonical heading and two-column table, finds an
# existing release row by its first cell, inserts the release row right after
# `| Unreleased | |`, and checks that row at release. Each function sets
# _prep_cl_err when it fails; the caller prints it.

_prep_cl_err=''

_tmp_root() { # print ${TMPDIR:-/tmp} without trailing slashes; empty when TMPDIR=/
  local root="${TMPDIR:-/tmp}"
  while [ "${root%/}" != "$root" ]; do
    root="${root%/}"
  done
  printf '%s\n' "$root"
}

_validate_changelog_shape() { # $1=path
  local path="$1"
  LC_ALL=C awk '
    NR == 1 && $0 != "# Changelog" { bad=1 }
    NR == 2 && $0 != "" { bad=1 }
    NR == 3 && $0 != "| Version | Summary |" { bad=1 }
    NR == 4 && $0 != "|---------|---------|" { bad=1 }
    NR == 5 && $0 != "| Unreleased | |" { bad=1 }
    NR >= 5 && $0 !~ /^\| [^|]+ \|(\\\||[^|])*\|$/ { bad=1 }
    END { if (NR < 5 || bad) exit 1 }
  ' "$path" || {
    _prep_cl_err="$path does not use the canonical changelog heading and two-column table shape"
    return 1
  }
}

# _validate_changelog_release_row passes the row through the environment, so a
# backslash in the message compares literally, as the insert writes it.
_validate_changelog_release_row() { # $1=path $2=version $3=message
  local path="$1" row="| $2 | $3 |"
  _validate_changelog_shape "$path" || return 1
  row="$row" LC_ALL=C awk '
    BEGIN { row = ENVIRON["row"] }
    $0 == row { count++; if (NR == 6) immediate=1 }
    END { if (count != 1 || !immediate) exit 1 }
  ' "$path" || {
    _prep_cl_err="$path must contain one exact release row immediately after Unreleased"
    return 1
  }
}

# _changelog_prep_check fails before any prep write when path is missing,
# breaks the shape, or has a row whose first cell is the version.
_changelog_prep_check() { # $1=path $2=vstripped
  local path="$1" version="$2" count
  _prep_cl_err=''
  if [ ! -f "$path" ]; then
    _prep_cl_err='no canonical CHANGELOG.md target was found'
    return 1
  fi
  _validate_changelog_shape "$path" || return 1
  count=$(LC_ALL=C awk -F'|' -v version="$version" '
    { value=$2; gsub(/^[[:space:]]+|[[:space:]]+$/, "", value); if (value == version) count++ }
    END { print count+0 }' "$path")
  if [ "$count" -ne 0 ]; then
    _prep_cl_err="$path already has a row for $version (prep is not idempotent on CHANGELOG)"
    return 1
  fi
}

_prep_apply_changelog_insert() { # $1=path $2=vstripped $3=message
  local path="$1" v="$2" msg="$3"
  _validate_changelog_shape "$path" || return 1
  local tmp row
  tmp=$(mktemp "$(_tmp_root)/prep-cl.XXXXXX")
  row="| $v | $msg |"
  if ! row="$row" awk '
    BEGIN { row = ENVIRON["row"] }
    { print }
    !done && /^\| Unreleased \|/ { print row; done = 1 }
  ' "$path" >"$tmp"; then
    rm -f "$tmp"; _prep_cl_err="awk failed on $path"; return 1
  fi
  if ! cat "$tmp" 2>/dev/null >"$path"; then rm -f "$tmp"; _prep_cl_err="write failed: $path"; return 1; fi
  rm -f "$tmp"
}
# --- end CHANGELOG checks ---
