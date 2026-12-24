# Sourced by the action's scripts: a dependency of the pull request can ship a program called git,
# node or gh, so nothing is run from a node_modules folder. Uses bash only.
IFS=: read -r -a entries <<<"$PATH"
PATH=
for entry in "${entries[@]}"; do
  [[ /$entry/ == */node_modules/* ]] || PATH=${PATH:+$PATH:}$entry
done
export PATH
unset entries entry
