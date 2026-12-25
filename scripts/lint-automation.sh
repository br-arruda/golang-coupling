#!/usr/bin/env bash
# Lints what runs with no compiler that reads it, in the repository of the current directory: each shell script, whatever its
# name, the workflows, the composite actions, and the reasons of what turns a rule of these linters off. It rewrites nothing.
# A script inside another one, as what a heredoc writes, is not read.
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"

status=0
files=() scripts=() automation=() settings=()
# What git has, and what it would take now.
while IFS= read -r -d '' file; do
  [[ -f $file && ! -L $file ]] || continue
  files+=("./$file")
done < <(git ls-files -z --cached --others --exclude-standard --deduplicate)

names_a_shell='^#!(.*[/[:space:]])?(ba|da|k|mk|a|z)?sh([[:space:]]|$)'
for file in "${files[@]}"; do
  case "$file" in
    *.sh | *.bash | *.dash | *.ksh) scripts+=("$file") ;;
    ./.github/*.yml | ./.github/*.yaml | */action.yml | */action.yaml) automation+=("$file") ;;
    */.shellcheckrc | */shellcheckrc) ;;
    *)
      first=""
      IFS= read -r first 2>/dev/null <"$file" || true
      if [[ $first =~ $names_a_shell ]]; then
        scripts+=("$file")
      fi
      ;;
  esac
  case "${file##*/}" in
    zizmor.yml | zizmor.yaml | actionlint.yml | actionlint.yaml | .shellcheckrc | shellcheckrc) settings+=("$file") ;;
  esac
done

# `style` is the lowest severity: every finding fails.
if [ "${#scripts[@]}" -gt 0 ]; then
  shellcheck --severity=style "${scripts[@]}" || status=1
fi
if [ -d .github/workflows ]; then
  actionlint || status=1
fi
# actionlint reads no steps of an action, so it is given each composite one as a workflow that is called with its inputs.
for file in "${automation[@]}"; do
  [[ ${file##*/} == action.y*ml && $(yq '.runs.using' "$file") == composite ]] || continue
  yq '{
    "on": {"workflow_call": {"inputs": ((.inputs // {}) | map_values({"type": "string"}))}},
    "jobs": {"action": {"runs-on": "ubuntu-latest", "steps": .runs.steps}}
  }' "$file" | actionlint -stdin-filename "$file, with other numbers of lines" - || status=1
done
# Offline, so that the same commit has the same answer on every day. What it cannot read is a failure too.
if [ "${#automation[@]}" -gt 0 ]; then
  zizmor --offline --no-progress --strict-collection . || status=1
fi

# The reason of what turns a rule off is on the same line, in a comment, or in one alone on the line above.
if [ "${#scripts[@]}${#automation[@]}${#settings[@]}" != 000 ]; then
  awk '
    function is_reason(text) { return text ~ /[[:alpha:]]+[^[:alpha:]]+[[:alpha:]]+/ }
    FNR == 1 { above = "" }
    {
      line = $0
      sub(/\r$/, "", line)
      is_off = is_directive = 0
      reason = ""
      if (FILENAME ~ /shellcheckrc$/) {
        is_off = line ~ /^[ \t]*disable=/
      } else if (FILENAME ~ /\/(zizmor|actionlint)\.ya?ml$/) {
        # Each value of the file changes what is refused, and a key alone is only the way to one.
        gsub(/\047[^\047]*\047|"[^"]*"/, "quoted", line)
        is_off = line !~ /^[ \t]*(#.*|---.*)?$/ && line !~ /^[^#]*:[ \t]*(#.*)?$/
      } else if (match(line, /^[ \t]*#[ \t]*shellcheck[ \t].*disable=[^ \t]*/) ||
        FILENAME ~ /\.ya?ml$/ && match(line, /#[ \t]*zizmor:[ \t]*ignore\[[^]]*\]/)) {
        is_off = is_directive = 1
        reason = substr(line, RSTART + RLENGTH)
      }
      if (is_off && !is_directive && match(line, /[ \t]#/)) reason = substr(line, RSTART + RLENGTH)
      if (is_off && !is_reason(reason) && !is_reason(above)) {
        print FILENAME ":" FNR ": a rule is turned off with no reason beside it: " $0
        found = 1
      }
      above = (!is_directive && line ~ /^[ \t]*#([^!]|$)/) ? line : ""
    }
    END { exit found }
  ' "${scripts[@]}" "${automation[@]}" "${settings[@]}" >&2 || status=1
fi
exit "$status"
