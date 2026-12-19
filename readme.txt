skycoin-cx-fiber
================

cx-fiber runs a CX chain on a Skycoin fiber chain. The fiber chain orders the
calls of a CX program, signs them and charges coin hours for them, and every
node checks each block by running its calls again. It was the commands
cx chain fiber, node, call, split and state of skycoin-cx. The plain chain of
a signed log (spec, genesis, apply, key, publish, replay) is now cx-chain,
https://github.com/skycoin/cx-chain, and cx-fiber imports its chain package.
The design is in docs/ChainOnSkycoin.md.

A node runs the Skycoin visor alone, without the Skycoin daemon and its gnet
and pex networking. The publisher makes the blocks. A peer pulls them from
the HTTP API of the node given with --peer and checks each one before it
executes it.

Layout

  cmd/cx-fiber       the cx-fiber command: fiber, node, call, split, state
  fiberchain         the CX side of a block: calls, receipts, the ledger
  docs               ChainOnSkycoin.md, the design
  vendor             every dependency, so a clean clone builds offline

go.mod pins github.com/skycoin/cx-chain and github.com/skycoin/skycoin-cx at
a commit each, and github.com/skycoin/skycoin at the version with the
BlockCheck and BlockBodyFinish hooks of the visor (skycoin/skycoin#3349). The
tool line of go.mod vendors the cx-chain command too, which makes the chain
spec and the keys and is the reference the tests check cx-fiber against.
cx-fiber compiles a program the way cx-chain does, so both reach the same
genesis state.


1. Build from a clean clone, offline
------------------------------------

Needs Go 1.27.5 or later and make. Nothing is downloaded: the build reads
vendor/.

  git clone https://github.com/skycoin/skycoin-cx-fiber
  cd skycoin-cx-fiber
  GOPROXY=off GOFLAGS=-mod=vendor make build build-cx-chain

This writes bin/cx-fiber and bin/cx-chain. Both build with the netgo and osusergo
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

  TestIntegrationChainCompileSameAsCxChain
      the genesis state cx-fiber compiles for each example is byte for byte
      the one of cx-chain genesis
  TestIntegrationChainFiberLedger*
      calls of every size, damaged calls, refused calls, faults, step limits,
      damaged records and tampered receipts on in-process ledgers
  TestIntegrationChainFiberNodes*
      a publisher and a peer as processes: the examples, refused calls with
      peer restarts, and a tampering publisher whose block the peer refuses.
      Each final hash equals what cx-chain publish reaches with the same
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

  $R/cx-chain spec > spec.txt
  $R/cx-chain key > key.txt
  awk '/^secret_key/ { print $2 }' key.txt > secret.hex
  $R/cx-fiber fiber --secret-key secret.hex -o fiber.txt

  $R/cx-fiber node --spec spec.txt --fiber fiber.txt --data-dir a --http 46101 --secret-key secret.hex --block-interval 1 counter.cx > a.log 2>&1 &
  $R/cx-fiber node --spec spec.txt --fiber fiber.txt --data-dir b --http 46201 --peer 127.0.0.1:46101 counter.cx > b.log 2>&1 &

The publisher (a) sends the genesis entry and puts it in block 1. Wait for
"started true":

  $R/cx-fiber state --node http://127.0.0.1:46101

  [state] key value
  sequence 1
  block 9a428edab3202006e2acb4cc481e0dcf43a68ca63536dc70fa409de099bce9ce
  started true
  state_hash b962e34ee2425dd5987c46228b52543ba0fa0161e0b1d19f2def405242492c4b
  publisher true
  burn_factor 10

Split the coins of the key into outputs, then send a call to the publisher:

  $R/cx-fiber split --node http://127.0.0.1:46101 --secret-key secret.hex --count 3 --wait

  transaction b91462b363bd88071008259524505c6c35edd9196d94a7c190b03f3ea8ddb3a8
  sequence 2
  burned_hours 4500000000000

  $R/cx-fiber call --node http://127.0.0.1:46101 --secret-key secret.hex --wait --call bc.addCounter 5

  transaction 7dbb90299631aafbc800a5a36d26f869e4d07c4546c7f47ca0281759339b6999
  sequence 3
  burned_hours 1012500000001
  steps 2
  refusal_code 0
  state_hash 788a81a3a16903b579d01fae9ce390729547e211f25c5e3e426a6b2012934840

Wait until the peer shows the same block as the publisher, since a peer
answers from the blocks it has, then send a call to the peer, which passes
it to the publisher:

  $R/cx-fiber state --node http://127.0.0.1:46201
  $R/cx-fiber call --node http://127.0.0.1:46201 --secret-key secret.hex --wait --call bc.incCounter

  transaction ff82773abf403b41179093445d34a2b35706562acea48a1b831fe7ee5cd1de6f
  sequence 4
  burned_hours 911250000001
  steps 2
  refusal_code 0
  state_hash e5fea2894b8c329bb0c977de683e62856a93744f82d364dff9367e6ca96c3c16

Both nodes now hold the same block and the same CX state:

  $R/cx-fiber state --node http://127.0.0.1:46101
  $R/cx-fiber state --node http://127.0.0.1:46201

  sequence 4
  block ef0457f649808a939ee71e4ebf4d4344083c0f2ca0831bd0621806ca7e8892a0
  started true
  state_hash e5fea2894b8c329bb0c977de683e62856a93744f82d364dff9367e6ca96c3c16
  publisher true        (false on the peer)

Check the hash against cx-chain alone, which runs the same calls without a fiber
chain:

  printf 'bc.addCounter 5\nbc.incCounter\n' > ran.calls
  $R/cx-chain publish --spec spec.txt --calls ran.calls --secret-key secret.hex -o ran.cxlog counter.cx

  Blockchain counter: 5
  Blockchain counter: 6
  0 0 b962e34ee2425dd5987c46228b52543ba0fa0161e0b1d19f2def405242492c4b
  1 2 788a81a3a16903b579d01fae9ce390729547e211f25c5e3e426a6b2012934840
  2 2 e5fea2894b8c329bb0c977de683e62856a93744f82d364dff9367e6ca96c3c16

A replay of that log with the public key checks the signatures and reaches
the same hashes:

  $R/cx-chain replay --spec spec.txt --log ran.cxlog --public-key $(awk '/^public_key/ { print $2 }' key.txt) counter.cx

Stop the nodes with an interrupt:

  kill -INT %1 %2

What to compare. The three state hashes b962e34e..., 788a81a3... and
e5fea289... are the same on every run and every machine for the skycoin-cx
that go.mod pins, because the CX state holds only the program, its memory
and the language version (2612180004 in spec.txt). The keys, the block
hashes, the transaction ids and the burned coin hours differ on every run,
since a fresh key, the block times and the random nonce of each Skycoin
signature enter them. After a change of the pinned skycoin-cx that changes
the language version, the state hashes change, and cx-chain publish gives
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
Go                              10            188            310           2914
Plain Text                       1             57              0            165
Markdown                         1             36              0            143
YAML                             1              0              4             44
Makefile                         1             12              2             27
-------------------------------------------------------------------------------
TOTAL                           14            293            316           3293
-------------------------------------------------------------------------------
```
