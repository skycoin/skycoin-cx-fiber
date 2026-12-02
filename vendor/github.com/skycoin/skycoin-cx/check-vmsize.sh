#!/bin/sh
# Checks the VMSIZE codes of #418, the variable size fields the old loop
# reads while it runs. Each open code in vmsize-codes.txt has a
# "VIOLATION VMSIZE-nnn" comment in the source and the reverse, and the list
# must only shrink. See "Constant size" in docs/IR.md.
A=vmsize-codes.txt
F=$(mktemp)
find . -path ./vendor -prune -o -path ./.git -prune -o -path ./.claude -prune -o -name '*.go' -print |
	xargs grep -ohE 'VIOLATION VMSIZE-[0-9]{3}' | sed 's/^VIOLATION //' | sort -u >"$F"
rc=0
for c in $(comm -23 "$F" "$A"); do echo "new VMSIZE code, a field the run reads must have a constant size: $c"; rc=1; done
for c in $(comm -13 "$F" "$A"); do echo "fixed, remove from $A: $c"; rc=1; done
echo "$(wc -l <"$F") open VMSIZE codes"
rm -f "$F"
exit $rc
