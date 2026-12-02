#!/bin/sh
# Fails on a panic( call outside tests and vendor directories, except the
# path:count entries of panic-allowlist.txt, which must only shrink. Each
# entry gives the reason it remains after the count. Comment lines do not count.
export LC_ALL=C
A=panic-allowlist.txt
F=$(mktemp)
L=$(mktemp)
find . \( -path '*/vendor' -o -path ./.git -o -path ./.claude \) -prune -o -name '*.go' ! -name '*_test.go' -print |
	xargs grep -E '(^|[^A-Za-z0-9_.])panic\(' | grep -v -E '^[^:]*:[[:space:]]*//' |
	cut -d: -f1 | sed 's#^\./##' | sort | uniq -c | awk '{print $2 ":" $1}' >"$F"
rc=0
awk 'NF < 2 { print "panic-allowlist.txt entry without a reason: " $0; bad = 1 } END { exit bad }' "$A" || rc=1
cut -d' ' -f1 "$A" | sort >"$L"
comm -23 "$F" "$L" | while read -r l; do echo "panic( call, return an error or raise a CX runtime error instead: $l"; done
comm -13 "$F" "$L" | while read -r l; do echo "changed or fixed, update $A: $l"; done
[ -n "$(comm -3 "$F" "$L")" ] && rc=1
echo "$(awk -F: '{ n += $2 } END { print n + 0 }' "$F") panic( calls in $(wc -l <"$F") allowlisted files"
rm -f "$F" "$L"
exit $rc
