#!/usr/bin/env bash
# Lints what runs with no compiler that reads it, in the repository of the current directory: each shell script, whatever its
# name, the workflows, the composite actions, and the reasons of what turns a rule of these linters off. It rewrites nothing.
# A link is read as the file that it leads to, under the name of the link. Not read: a script inside another one, as what a
# heredoc writes; one that neither its name, nor its first line, nor a link with such a name tells; and the steps with no `shell`
# of a job on Windows, where it is PowerShell.
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"
unset SHELLCHECK_OPTS "${!ZIZMOR_@}" # the same commit has the same answer on every machine

aside="$(mktemp -d)"
trap 'rm -rf "$aside"' EXIT
status=0
scripts=() yaml=() automation=() settings=()
refuse() {
  echo "$1" >&2
  status=1
}

# is_of_another_language <command>: whether the program that it names is known to read another language than that of a shell
is_of_another_language() {
  local words name
  read -ra words <<<"$1"
  name="${words[0]-}"
  if [[ ${name##*/} == env ]]; then
    name="${words[1]-}"
    [[ $name != -S ]] || name="${words[2]-}"
    name="${name#-S}"
  fi
  case "${name##*/}" in
    python* | pypy* | perl* | ruby* | node | nodejs | deno | bun | php* | lua* | tclsh* | expect | Rscript) ;;
    awk | gawk | mawk | sed | jq | make | gmake) ;;
    \[*) ;; # an attribute of Rust, as #![allow(...)]
    *) return 1 ;;
  esac
}

# What git has, and what it would take now.
while IFS= read -r -d '' file; do
  [[ -f $file ]] || continue
  file="./$file"
  case "$file" in
    *.[sS][hH] | *.bash | *.bats | *.dash | *.ksh | *.zsh | *.csh | *.tcsh | *.fish | */.envrc) scripts+=("$file") ;;
    *.yml | *.yaml) yaml+=("$file") ;;
    */.shellcheckrc | */shellcheckrc) refuse "$file: it is not read here: turn a rule off in the script that needs it, with the reason" ;;
    *)
      first=""
      IFS= read -r first 2>/dev/null <"$file" || true
      first="${first%$'\r'}"
      # One that names a program which is not known goes to shellcheck, which refuses by name what it does not read.
      if [[ $first == '#!'* ]] && ! is_of_another_language "${first#??}"; then
        scripts+=("$file")
      fi
      ;;
  esac
  case "$file" in
    */.github/*.yml | */.github/*.yaml | */action.yml | */action.yaml) automation+=("$file") ;;
  esac
  case "${file##*/}" in
    zizmor.yml | zizmor.yaml | actionlint.yml | actionlint.yaml) settings+=("$file") ;;
  esac
done < <(git ls-files -z --cached --others --exclude-standard --deduplicate)
while IFS= read -r file; do
  refuse "$file: git ignores it, so it turns rules off on this machine alone"
done < <(git ls-files --others --ignored --exclude-standard -- {,.github/}zizmor.y{,a}ml .github/actionlint.y{,a}ml)

# actionlint has the code of a step read only when its shell has one of these names, and says nothing of any other. Only a space
# ends the name for it, so the shell is compared as it is written, with a tab as "\t".
for file in "${automation[@]}"; do
  yq 'explode(.) | (.defaults.run.shell, .jobs[].defaults.run.shell, .jobs[].steps[].shell, .runs.steps[].shell)
    | select(. != null) | (line | tostring) + " " + (tostring | @json)' "$file" >"$aside/shells" || refuse "$file: it cannot be read"
  while read -r line shell; do
    shell="${shell#\"}" shell="${shell%\"}"
    case "$shell" in
      bash | sh | "bash "* | "sh "*) ;;
      *) is_of_another_language "$shell" || refuse "$file:$line: no linter reads a step with this shell, only with \`bash\` or \`sh\` with no path: $shell" ;;
    esac
  done <"$aside/shells"
done

lint_scripts() {
  # `style` is the lowest severity: every finding fails.
  [ "${#scripts[@]}" -eq 0 ] || shellcheck --norc --severity=style "${scripts[@]}"
}

# lint_workflows <the shellcheck that reads their steps>
lint_workflows() {
  local file failed=0
  if [ -d .github/workflows ]; then
    actionlint -shellcheck "$1" || failed=1
  fi
  # actionlint reads no steps of an action, so it is given each composite one as a workflow that is called with its inputs.
  for file in "${automation[@]}"; do
    [[ ${file##*/} == action.y*ml && $(yq '.runs.using' "$file") == composite ]] || continue
    yq '{
      "on": {"workflow_call": {"inputs": ((.inputs // {}) | map_values({"type": "string"}))}},
      "jobs": {"action": {"runs-on": "ubuntu-latest", "steps": .runs.steps}}
    }' "$file" | actionlint -shellcheck "$1" -stdin-filename "$file, with other numbers of lines" - || failed=1
  done
  return "$failed"
}

lint_automation() {
  # Offline, so that the same commit has the same answer on every day. What it cannot read is a failure too.
  [ "${#automation[@]}" -eq 0 ] || zizmor --offline --no-progress --strict-collection .
}

# What turns a rule off has its reason on the same line, in a comment, or in one alone on the line above. Which comments turn
# one off is not guessed: each linter that finds nothing is run again on a copy where it does not know its own name in a
# comment that has no reason, and what it finds then was hidden with none. A comment that hides nothing needs no reason.
mkdir "$aside/copy" "$aside/copy/.git" # without which a linter looks for its settings above
# The awk of macOS stops at a byte of no character, which a script may have, unless it reads in the language C.
cat >"$aside/without-reasons.awk" <<'AWK'
function is_reason(text) {
  gsub(/[A-Z]+[0-9]+/, "", text) # the code of a rule is no word
  return text !~ name && text ~ /[[:alpha:]]+[^[:alpha:]]+[[:alpha:]]+/
}
{
  comment = index($0, "#")
  named = comment ? index(substr($0, comment), name) : 0
  if (!named) {
    above = $0 ~ /^[ \t]*#([^!]|$)/ && is_reason($0)
    print
    next
  }
  before = substr($0, 1, comment + named - 2)
  rest = substr($0, comment + named - 1 + length(name))
  reason = rest
  if (name == "zizmor") sub(/^[^]]*\]/, "", reason); else if (!sub(/^[^#]*#/, "", reason)) reason = ""
  if (!above && !is_reason(reason)) {
    gsub(name, unknown, rest)
    print before unknown rest
  } else print
  above = 0
}
AWK
cat >"$aside/shellcheck" <<SH
#!/bin/sh
# For actionlint, which gives it each step by the standard input.
LC_ALL=C awk -v name=shellcheck -v unknown=shellchecq -f '$aside/without-reasons.awk' | shellcheck "\$@"
SH
chmod +x "$aside/shellcheck"

# copy_without_reasons <name of the linter> <the same length> <file>...
copy_without_reasons() {
  local file
  for file in "${@:3}"; do
    mkdir -p "$aside/copy/${file%/*}"
    LC_ALL=C awk -v name="$1" -v unknown="$2" -f "$aside/without-reasons.awk" "$file" >"$aside/copy/$file"
  done
}

# hides_nothing <directory> <command>...: tells what it finds there as turned off with no reason
hides_nothing() {
  (cd "$1" && "${@:2}") >"$aside/found" 2>&1 || refuse "a rule is turned off with no reason beside what does it, which hides:
$(cat "$aside/found")"
}

copy_without_reasons shellcheck shellchecq "${scripts[@]}"
if lint_scripts; then
  hides_nothing "$aside/copy" lint_scripts
else
  status=1
fi
if lint_workflows shellcheck; then
  hides_nothing . lint_workflows "$aside/shellcheck"
else
  status=1
fi
copy_without_reasons zizmor zizmoq "${yaml[@]}"
if lint_automation; then
  hides_nothing "$aside/copy" lint_automation
else
  status=1
fi

# Each value of the settings of a linter changes what is refused, and a key alone is only the way to one. So each has a reason.
for file in "${settings[@]}"; do
  yq '.. | select(kind != "map" and kind != "seq") | line' "$file" >"$aside/values" || refuse "$file: it cannot be read"
  LC_ALL=C awk '
    function is_reason(text) { gsub(/[A-Z]+[0-9]+/, "", text); return text ~ /[[:alpha:]]+[^[:alpha:]]+[[:alpha:]]+/ }
    FILENAME != file { has_value[$1] = 1; next }
    {
      line = $0
      gsub(/\047[^\047]*\047|"[^"]*"/, "quoted", line)
      reason = match(line, /[ \t]#/) ? substr(line, RSTART + RLENGTH) : ""
      if (has_value[FNR] && !is_reason(reason) && !above) {
        print FILENAME ":" FNR ": a rule is turned off with no reason beside it: " $0
        found = 1
      }
      above = line ~ /^[ \t]*#/ && is_reason(line)
    }
    END { exit found }
  ' file="$file" "$aside/values" "$file" >&2 || status=1
done
exit "$status"
