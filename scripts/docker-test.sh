#!/bin/sh
# Checks a built image against the inert fixtures, by hand: no workflow runs it. Run inside it, with the repository at /src:
#   docker run --rm --network none <the two --security-opt> -v "$PWD:/src:ro" --entrypoint sh IMAGE /src/scripts/docker-test.sh
set -u
failed=0
behaviordiff doctor || failed=1

root=/src/fixtures
check() { # want-exit fixture base head
  dir=$root/$2
  behaviordiff check --project "$dir" --subdir old --base "$dir/$3/package-lock.json" \
    --head "$dir/$4/package-lock.json" >/tmp/report.md 2>/tmp/report.err
  got=$?
  if [ "$got" = "$1" ]; then
    echo "ok    $2 $3->$4 exit $got"
  else
    echo "FAIL  $2 $3->$4 exit $got, want $1"
    cat /tmp/report.md /tmp/report.err
    failed=1
  fi
}
for f in fx-exec fx-connect fx-cred-read fx-write fx-conditional fx-install; do
  check 1 "$f" old new
done
check 0 fx-exec old old

# A project .npmrc that points npm at the global packages must not skip the install scripts.
cp -r /src/fixtures/fx-install /tmp/fx-install
echo global=true >/tmp/fx-install/old/.npmrc
root=/tmp
check 1 fx-install old new
exit $failed
