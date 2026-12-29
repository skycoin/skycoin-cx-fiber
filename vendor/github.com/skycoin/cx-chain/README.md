# cx-chain

cx-chain runs a CX program as the state of a chain. Genesis compiles the
program and runs it once. After that the state changes only by calls to
functions already in it, and any node that starts from the same program and
runs the same calls reaches the same state hash. A publisher signs a log of
the calls, and a node checks it by replaying it. The design is in
[docs/Chain.md](docs/Chain.md).

The code was the `cx chain` command and the `t5-cx-runtime-chain` package of
[skycoin-cx](https://github.com/skycoin/skycoin-cx). It moved here because a
chain is not part of the language. cx-chain imports cx, and cx imports
nothing of cx-chain.

## Layout

| Path | What it holds |
|---|---|
| `.` | the cx-chain command |
| `cx-chain.state` | the chain spec, the steps, the calls, the signed log and the refusals, Go package `chain` |
| `cx-chain.examples` | the example programs and their calls |
| `docs/Chain.md` | the design, the spec, chain mode and the log format |

## Build and use

Needs Go 1.27.4 or later.

```
go install github.com/skycoin/cx-chain@latest
cx-chain spec > spec.txt
cx-chain genesis --spec spec.txt -o counter.cxstate cx-chain.examples/counter.cx
cx-chain apply --spec spec.txt --state counter.cxstate --call bc.incCounter
```

`cx-chain --help` lists every command and flag.

## Examples

Every CX chain example, where it lives and what checks it. Each one runs
with its calls file the same way:

```
cx-chain spec > spec.txt
cx-chain key > key.txt
awk '/^secret_key/ { print $2 }' key.txt > secret.hex
cx-chain publish --spec spec.txt --calls counter.calls --secret-key secret.hex -o counter.cxlog counter.cx
cx-chain replay --spec spec.txt --log counter.cxlog --public-key <public_key of key.txt> counter.cx
```

`publish` runs genesis and every call and signs the log, and `replay` is
the second node: it compiles the program, runs it all again and refuses
any entry whose signature, steps or state hash differ. `make test-examples`
does this for every example below that has calls.

| example | where | calls |
|---|---|---|
| counter | `cx-chain.examples/counter.cx` | `counter.calls` |
| genetic | `cx-chain.examples/genetic.cx` | `genetic.calls` |
| slices | `cx-chain.examples/slices.cx` | `slices.calls` |
| contract | `cx-chain.examples/contract.cx` | `contract.calls` |
| bank | `cx-chain.examples/bank`, three packages | `bank.calls` |
| views | `cx-chain.examples/views.cx`, the code segment example of [the CX chains overview](https://www.skycoin.com/cx/chains/) | `views.calls` |
| number | `cx-chain.examples/number.cx`, the transaction code example of the same page | `number.calls` |
| fault, loop | `cx-chain.examples/fault.cx` and `loop.cx` | none, the Go tests use them for runtime faults and the step limit |
| counter-bc, hello-world-bc, slices-bc, genetic-bc, contract-bc | [`tests/examples/blockchain`](https://github.com/skycoin/skycoin-cx/tree/main/tests/examples/blockchain) of skycoin-cx, the chains of 2019 and 2020 | the `-bc.calls` beside each, in place of the old `-txn.cx` files |

[skycoin-cx-fiber](https://github.com/skycoin/skycoin-cx-fiber) runs
counter, genetic, slices, contract and bank, copied to
`cmd/cx-fiber/testdata/chain`, on a Skycoin fiber chain with a publisher and
a peer node. Its tests check that both reach the hashes of `cx-chain
publish`, and its readme has the two node proof.

## Checks

```
make vet test lint
make test-386 test-wasm test-examples
```

`make test-386` checks that a GOARCH=386 build publishes the examples with
the step counts and hashes of the native build. `make test-wasm` replays the
logs of the native build with cx-chain.wasm under Node.

go.mod pins github.com/skycoin/skycoin-cx at a commit of its main branch. A
change of the CX language version changes the state hashes, so a bump of
that pin is checked by these tests.
