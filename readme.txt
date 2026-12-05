skycoin-cx-fiber
================

cx-fiber runs a CX chain on a Skycoin fiber chain. The fiber chain orders the
calls of a CX program, signs them and charges coin hours for them, and every
node checks each block by running its calls again. It was the commands
cx chain fiber, node, call, split and state of skycoin-cx, which now keeps
the plain chain of a signed log (cx chain spec, genesis, apply, key, publish,
replay). The design is in docs/ChainOnSkycoin.md.

A node runs the Skycoin visor alone, without the Skycoin daemon and its gnet
and pex networking. The publisher makes the blocks. A peer pulls them from
the HTTP API of the node given with --peer and checks each one before it
executes it.

Layout

  cmd/cx-fiber       the cx-fiber command: fiber, node, call, split, state
  fiberchain         the CX side of a block: calls, receipts, the ledger
  docs               ChainOnSkycoin.md, the design
  vendor             every dependency, so a clean clone builds offline

go.mod pins github.com/skycoin/skycoin-cx at a commit and
github.com/skycoin/skycoin at the version with the BlockCheck and
BlockBodyFinish hooks of the visor (skycoin/skycoin#3349). The tool line of
go.mod vendors cx of that skycoin-cx too, which makes the chain spec and the
keys and is the reference the tests check cx-fiber against.


1. Build from a clean clone, offline
------------------------------------

Needs Go 1.27.4 or later and make. Nothing is downloaded: the build reads
vendor/.

  git clone https://github.com/skycoin/skycoin-cx-fiber
  cd skycoin-cx-fiber
  GOPROXY=off GOFLAGS=-mod=vendor make build build-cx

This writes bin/cx-fiber and bin/cx. Both build with the netgo and osusergo
tags and need no cgo. A release build with cgo off is

  CGO_ENABLED=0 go build -trimpath -ldflags=-s -tags "netgo osusergo" -o bin/cx-fiber ./cmd/cx-fiber


2. Unit tests
-------------

  make check

runs go vet, the cgo check and the tests, that is

  go vet -tags="netgo osusergo" ./...
  go test -tags="netgo osusergo" -count=1 ./...

Expected, with "no cgo" from the cgo check:

  ok  	github.com/skycoin/skycoin-cx-fiber/cmd/cx-fiber	32s
  ?   	github.com/skycoin/skycoin-cx-fiber/fiberchain	[no test files]

What they check:

  TestIntegrationChainCompileSameAsCx
      the genesis state cx-fiber compiles for each example is byte for byte
      the one of cx chain genesis
  TestIntegrationChainFiberLedger*
      calls of every size, damaged calls, refused calls, faults, step limits,
      damaged records and tampered receipts on in-process ledgers
  TestIntegrationChainFiberNodes*
      a publisher and a peer as processes: the examples, refused calls with
      peer restarts, and a tampering publisher whose block the peer refuses.
      Each final hash equals what cx chain publish reaches with the same
      calls. Linux only, and skipped with -short.
  TestIntegrationChainSourceBaseNames
      the directory of a source file changes neither the state nor the
      program hash


3. Two node proof
-----------------

From the repository root, after step 1. The nodes listen on 127.0.0.1 only.
Run the nodes in two more terminals, or in the background as here.

  mkdir -p /tmp/fiberproof && cd /tmp/fiberproof
  cp $OLDPWD/cmd/cx-fiber/testdata/chain/counter.cx .
  R=$OLDPWD/bin

  $R/cx chain spec > spec.txt
  $R/cx chain key > key.txt
  awk '/^secret_key/ { print $2 }' key.txt > secret.hex
  $R/cx-fiber fiber --secret-key secret.hex -o fiber.txt

  $R/cx-fiber node --spec spec.txt --fiber fiber.txt --data-dir a --http 46101 --secret-key secret.hex --block-interval 1 counter.cx > a.log 2>&1 &
  $R/cx-fiber node --spec spec.txt --fiber fiber.txt --data-dir b --http 46201 --peer 127.0.0.1:46101 counter.cx > b.log 2>&1 &

The publisher (a) sends the genesis entry and puts it in block 1. Wait for
"started true":

  $R/cx-fiber state --node http://127.0.0.1:46101

  [state] key value
  sequence 1
  block 64ac0595d2ed5da347b9068b089fa708ee26293718a97ef2eb01cd6f6eb39058
  started true
  state_hash 58bcf429a72ce348d2eac982dc98e4b930a19146bd258cfbe19185dd53f83817
  publisher true
  burn_factor 10

Split the coins of the key into outputs, then send a call to the publisher:

  $R/cx-fiber split --node http://127.0.0.1:46101 --secret-key secret.hex --count 3 --wait

  transaction b5e012fdc948d7a986086b2b67e4da9cc205c04349368990b83eafd38f8ec7d6
  sequence 2
  burned_hours 4500000000000

  $R/cx-fiber call --node http://127.0.0.1:46101 --secret-key secret.hex --wait --call bc.addCounter 5

  transaction ef2d943f2d8483480aa87b122e00559932199cb1346d500d097109b58dc5afc1
  sequence 3
  burned_hours 1012500000001
  steps 2
  refusal_code 0
  state_hash 5da47ec326886a120fe0db8a4ef418aa38faf331955fa162af5a7f8732913d99

Wait until the peer shows the same block as the publisher, since a peer
answers from the blocks it has, then send a call to the peer, which passes
it to the publisher:

  $R/cx-fiber state --node http://127.0.0.1:46201
  $R/cx-fiber call --node http://127.0.0.1:46201 --secret-key secret.hex --wait --call bc.incCounter

  transaction 08264418bbaa8dc4c4db4ec53a7e227847b973c07fd2f4abd2a8ef66f1d7d81d
  sequence 4
  burned_hours 911250000001
  steps 2
  refusal_code 0
  state_hash 4f8dac05a5af73b0a24d02b55989ac5e55138ba4ad7625a11d82fb33af0268ad

Both nodes now hold the same block and the same CX state:

  $R/cx-fiber state --node http://127.0.0.1:46101
  $R/cx-fiber state --node http://127.0.0.1:46201

  sequence 4
  block 9bce8016f302ba87e61312f23cf2c2940a9de8f7f28d6a34c0b689862ea51f50
  started true
  state_hash 4f8dac05a5af73b0a24d02b55989ac5e55138ba4ad7625a11d82fb33af0268ad
  publisher true        (false on the peer)

Check the hash against cx alone, which runs the same calls without a fiber
chain:

  printf 'bc.addCounter 5\nbc.incCounter\n' > ran.calls
  $R/cx chain publish --spec spec.txt --calls ran.calls --secret-key secret.hex -o ran.cxlog counter.cx

  Blockchain counter: 5
  Blockchain counter: 6
  0 0 58bcf429a72ce348d2eac982dc98e4b930a19146bd258cfbe19185dd53f83817
  1 2 5da47ec326886a120fe0db8a4ef418aa38faf331955fa162af5a7f8732913d99
  2 2 4f8dac05a5af73b0a24d02b55989ac5e55138ba4ad7625a11d82fb33af0268ad

Stop the nodes with an interrupt:

  kill -INT %1 %2

What to compare. The three state hashes 58bcf429..., 5da47ec3... and
4f8dac05... are the same on every run and every machine for the skycoin-cx
that go.mod pins, because the CX state holds only the program, its memory
and the language version (2612010002 in spec.txt). The keys, the block
hashes, the transaction ids and the burned coin hours differ on every run,
since a fresh key, the block times and the random nonce of each Skycoin
signature enter them. After a change of the pinned skycoin-cx that changes
the language version, the state hashes change, and cx chain publish gives
the new ones.

The publisher log a.log shows "cx-fiber: block N published with M
transactions". A peer that refuses a block logs "block N refused" with the
reason and stays at the block before.

Dependency graph
----------------

Made with [goda](https://github.com/loov/goda):

```
go run github.com/loov/goda@latest graph github.com/skycoin/skycoin-cx-fiber/... | dot -Tsvg -o docs/skycoin-cx-fiber-goda-graph.svg
```

![Dependency Graph](docs/skycoin-cx-fiber-goda-graph.svg "github.com/skycoin/skycoin-cx-fiber Dependency Graph")

Lines of code
-------------------

Made with [gocloc](https://github.com/hhatto/gocloc) (excludes `vendor/`, `node_modules/`, `.git/`):

```
gocloc --not-match-d='(vendor|node_modules|\.git)' .
```

```
-------------------------------------------------------------------------------
Language                     files          blank        comment           code
-------------------------------------------------------------------------------
Go                               9            175            300           2662
Markdown                         1             36              0            143
Plain Text                       1             47              0            132
YAML                             1              0              4             44
Makefile                         1             12              2             27
-------------------------------------------------------------------------------
TOTAL                           13            270            306           3008
-------------------------------------------------------------------------------
```
