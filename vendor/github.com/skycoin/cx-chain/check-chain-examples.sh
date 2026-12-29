#!/bin/sh
# Publishes every chain example listed in README.md with its calls and
# replays the log as a second node would, which must reach the same step
# counts and state hashes. The examples are those of cx-chain.examples and
# the 2019 and 2020 examples in tests/examples/blockchain of the skycoin-cx
# that go.mod pins. fault.cx and loop.cx have no calls; the Go tests use them.
# Usage: check-chain-examples.sh path/to/cx-chain
set -e
cx=$1
dir=$(mktemp -d)
trap 'rm -rf "$dir"' EXIT
"$cx" spec >"$dir/spec"
"$cx" key >"$dir/key"
awk '/^secret_key/ { print $2 }' "$dir/key" >"$dir/secret"
key=$(awk '/^public_key/ { print $2 }' "$dir/key")

go mod download github.com/skycoin/skycoin-cx
old=$(go list -m -f '{{.Dir}}' github.com/skycoin/skycoin-cx)/tests/examples/blockchain

for source in cx-chain.examples/*.cx; do
	name=$(basename "$source" .cx)
	case $name in fault | loop) continue ;; esac
	if [ ! -f "cx-chain.examples/$name.calls" ]; then
		echo "$source has no $name.calls, add one and list it in README.md"
		exit 1
	fi
done

count=0
for calls in cx-chain.examples/*.calls "$old"/*-bc.calls; do
	name=$(basename "$calls" .calls)
	source="${calls%.calls}.cx"
	if [ -d "${calls%.calls}" ]; then
		source="${calls%.calls}"
	fi
	"$cx" publish --spec "$dir/spec" --calls "$calls" --secret-key "$dir/secret" -o "$dir/$name.log" "$source" >"$dir/$name.publish"
	"$cx" replay --spec "$dir/spec" --log "$dir/$name.log" --public-key "$key" "$source" >"$dir/$name.replay"
	diff "$dir/$name.publish" "$dir/$name.replay"
	echo "$name: publish and replay agree, $(grep -c -E '^[0-9]+ [0-9]+ [0-9a-f]{64}$' "$dir/$name.replay") entries, state $(tail -n 1 "$dir/$name.replay" | cut -d ' ' -f 3)"
	count=$((count + 1))
done
echo "$count examples checked"
