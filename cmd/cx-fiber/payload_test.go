package main

import (
	"encoding/binary"
	"strings"
	"testing"

	"github.com/skycoin/skycoin/src/cipher"
	"github.com/skycoin/skycoin/src/coin"
	"github.com/skycoin/skycoin/src/util/fee"

	chain "github.com/skycoin/skycoin-cx/t5-cx-runtime-chain"

	"github.com/skycoin/skycoin-cx-fiber/fiberchain"
)

// chainTestTransactionResign returns txn with outputs instead of its own,
// signed again with key.
func chainTestTransactionResign(t *testing.T, txn coin.Transaction, outputs []coin.TransactionOutput, key cipher.SecKey) coin.Transaction {
	t.Helper()
	var resigned coin.Transaction
	resigned.In = txn.In
	resigned.Out = outputs
	if err := resigned.SignInputs([]cipher.SecKey{key}); err != nil {
		t.Fatal(err)
	}
	if err := resigned.UpdateHeader(); err != nil {
		t.Fatal(err)
	}
	return resigned
}

// chainTestFiberCallsMake returns a call transaction for each text from
// the outputs of the key starting at first.
func (fiber *chainTestFiber) chainTestFiberCallsMake(t *testing.T, first int, texts []string) coin.Transactions {
	t.Helper()
	var txns coin.Transactions
	for index, text := range texts {
		output := fiber.chainTestFiberOutputs[first+index]
		hours, err := output.CoinHours(fiber.chainTestFiberHead().Time())
		if err != nil {
			t.Fatal(err)
		}
		txn, err := fiberchain.TransactionCallMake(output.Hash(), output.Body.Coins, hours, fiber.chainTestFiberKey, text, 10)
		if err != nil {
			t.Fatalf("call of %d bytes: %v", len(text), err)
		}
		if err := txn.Verify(); err != nil {
			t.Fatalf("the call of %d bytes does not verify: %v", len(text), err)
		}
		if kept, want := mustOutputHours(t, txn), fee.RemainingHours(hours, 10); kept != want {
			t.Fatalf("the call of %d bytes keeps %d coin hours of %d, want %d", len(text), kept, hours, want)
		}
		txns = append(txns, txn)
	}
	return txns
}

func mustOutputHours(t *testing.T, txn coin.Transaction) uint64 {
	t.Helper()
	hours, err := txn.OutputHours()
	if err != nil {
		t.Fatal(err)
	}
	return hours
}

// Calls whose text is a few bytes either side of the sizes one data output
// holds, and one of the most CX data a transaction holds, come back from
// the ledgers of a publisher and a peer unchanged. A call that is one byte
// larger is not made.
func TestIntegrationChainFiberLedgerCallSizes(t *testing.T) {
	sizes := []int{1, 11, 12, 13, 31, 32, 200}
	var texts []string
	for _, size := range sizes {
		texts = append(texts, "x"+strings.Repeat("y", size-1))
	}
	fiber := chainTestFiberStart(t, chainSpecDefault(), "counter.cx")
	fiber.chainTestFiberSplit(t, len(texts)+1)
	var block coin.SignedBlock
	chainTestStdoutQuiet(t, func() {
		block = fiber.chainTestFiberPublish(t, fiber.chainTestFiberCallsMake(t, 0, texts))
	})
	want := fiber.chainTestFiberReference(t, nil)
	refused := make([]chain.RefusalCode, len(texts))
	for index := range refused {
		refused[index] = chain.RefusalCodeCall
	}
	checked := fiber.chainTestFiberResults(t, block, want, refused)
	for index, call := range checked.LedgerBlockCalls {
		if call.LedgerCallText != texts[index] {
			t.Errorf("call %d of %d bytes comes back as %d bytes", index, len(texts[index]), len(call.LedgerCallText))
		}
	}
	if err := block.Body.Transactions[len(texts)].Verify(); err != nil {
		t.Fatalf("the receipt does not verify: %v", err)
	}

	largest := "z" + strings.Repeat("w", fiberchain.PayloadSizeMax-1)
	var largeBlock coin.SignedBlock
	chainTestStdoutQuiet(t, func() {
		largeBlock = fiber.chainTestFiberPublish(t, fiber.chainTestFiberCallsMake(t, len(texts), []string{largest}))
	})
	large := fiber.chainTestFiberResults(t, largeBlock, want, refused[:1])
	if large.LedgerBlockCalls[0].LedgerCallText != largest {
		t.Errorf("the call of %d bytes comes back as %d bytes", len(largest), len(large.LedgerBlockCalls[0].LedgerCallText))
	}
	output := fiber.chainTestFiberOutputs[0]
	if _, err := fiberchain.TransactionCallMake(output.Hash(), output.Body.Coins, 1000, fiber.chainTestFiberKey, largest+"v", 10); err == nil {
		t.Error("a call of more than the CX data a transaction holds was made")
	}
}

// A transaction whose data outputs are cut short, out of order, worth
// another amount, at another address, without the magic or followed by a
// spare output is not a call. The ledgers do not run it and a block of it
// needs no receipt.
func TestIntegrationChainFiberLedgerPayloadDamaged(t *testing.T) {
	damages := []struct {
		name   string
		damage func(out []coin.TransactionOutput) []coin.TransactionOutput
	}{
		{"cut short", func(out []coin.TransactionOutput) []coin.TransactionOutput { return out[:len(out)-1] }},
		{"order", func(out []coin.TransactionOutput) []coin.TransactionOutput {
			out[len(out)-1], out[len(out)-2] = out[len(out)-2], out[len(out)-1]
			return out
		}},
		{"coins", func(out []coin.TransactionOutput) []coin.TransactionOutput {
			out[len(out)-1].Coins = 2 * fiberchain.PayloadOutputCoins
			return out
		}},
		{"hours", func(out []coin.TransactionOutput) []coin.TransactionOutput {
			out[len(out)-1].Hours = 1
			return out
		}},
		{"address version", func(out []coin.TransactionOutput) []coin.TransactionOutput {
			out[len(out)-1].Address.Version = 1
			return out
		}},
		{"magic", func(out []coin.TransactionOutput) []coin.TransactionOutput {
			out[1].Address.Key[1] ^= 1
			return out
		}},
		{"spare output", func(out []coin.TransactionOutput) []coin.TransactionOutput {
			// A fourth data output, with the next index, after the three the text needs.
			return append(out, coin.TransactionOutput{Address: cipher.Address{Key: cipher.Ripemd160{byte(len(out) - 1)}}, Coins: fiberchain.PayloadOutputCoins})
		}},
	}
	fiber := chainTestFiberStart(t, chainSpecDefault(), "counter.cx")
	fiber.chainTestFiberSplit(t, len(damages)+1)
	long := "bc.addCounter 10 and a longer tail of text"
	var texts []string
	for range damages {
		texts = append(texts, long)
	}
	texts = append(texts, "bc.addCounter 10")
	calls := fiber.chainTestFiberCallsMake(t, 0, texts)
	var damaged coin.Transactions
	for index, d := range damages {
		out := append([]coin.TransactionOutput{}, calls[index].Out...)
		if len(out) != 4 {
			t.Fatalf("the call has %d outputs, want the change and 3 data outputs", len(out))
		}
		damaged = append(damaged, chainTestTransactionResign(t, calls[index], d.damage(out), fiber.chainTestFiberKey))
	}
	var block coin.SignedBlock
	chainTestStdoutQuiet(t, func() { block = fiber.chainTestFiberPublish(t, damaged) })
	if len(block.Body.Transactions) != len(damaged) {
		t.Fatalf("a block of damaged calls has %d transactions, want %d and no receipt", len(block.Body.Transactions), len(damaged))
	}
	want := fiber.chainTestFiberReference(t, nil)
	fiber.chainTestFiberResults(t, block, want, nil)
	for index, txn := range damaged {
		if _, _, found := fiber.chainTestFiberPeer.CallFind(txn.Hash()); found {
			t.Errorf("the call damaged by %s was run", damages[index].name)
		}
	}
	var intact coin.SignedBlock
	chainTestStdoutQuiet(t, func() {
		intact = fiber.chainTestFiberPublish(t, calls[len(damages):])
	})
	fiber.chainTestFiberResults(t, intact, fiber.chainTestFiberReference(t, []string{"bc.addCounter 10"}), []chain.RefusalCode{0})
}

// A genesis entry or a receipt whose record is cut short or has a byte
// after its end is refused.
func TestIntegrationChainFiberLedgerRecordDamaged(t *testing.T) {
	fiber := chainTestFiberStart(t, chainSpecDefault(), "counter.cx")
	fiber.chainTestFiberSplit(t, 2)
	damages := map[string]func([]byte) []byte{
		"cut short": func(record []byte) []byte { return record[:len(record)-1] },
		"after end": func(record []byte) []byte { return append(record, 0) },
		"cut deep":  func(record []byte) []byte { return record[:10] },
		"huge code": func(record []byte) []byte { return binary.AppendUvarint(record[:len(record)-1], 1<<32) },
	}
	entryBlock := fiber.chainTestFiberBlocks[1]
	entry := entryBlock.Body.Transactions[0]
	_, entryRecord, _ := fiberchain.PayloadRead(&entry)
	for name, damage := range damages {
		if name == "huge code" {
			continue // a receipt only
		}
		data, err := fiberchain.PayloadOutputsMake(fiberchain.PayloadKindGenesis, damage(append([]byte{}, entryRecord...)))
		if err != nil {
			t.Fatal(err)
		}
		outputs := append([]coin.TransactionOutput{entry.Out[0], entry.Out[1]}, data...)
		tampered := chainTestTransactionResign(t, entry, outputs, fiber.chainTestFiberKey)
		peer := chainTestLedger(t, fiber.chainTestFiberConfig)
		if err := peer.BlockCheck(fiber.chainTestFiberBlocks[0]); err != nil {
			t.Fatal(err)
		}
		err = peer.BlockCheck(chainTestFiberBlockMake(fiber.chainTestFiberBlocks[0], coin.Transactions{tampered}))
		if err == nil || !strings.Contains(err.Error(), "genesis entry:") {
			t.Errorf("a genesis entry %s: %v", name, err)
		}
	}

	head := fiber.chainTestFiberHead()
	var body coin.Transactions
	chainTestStdoutQuiet(t, func() {
		var err error
		body, err = fiber.chainTestFiberPublisher.BlockBodyFinish(&head, fiber.chainTestFiberCalls(t, []string{"bc.incCounter", "bc.addCounter 3"}))
		if err != nil {
			t.Fatal(err)
		}
	})
	receipt := body[len(body)-1]
	_, receiptRecord, _ := fiberchain.PayloadRead(&receipt)
	receiptKey, err := fiberchain.ReceiptKey(fiber.chainTestFiberKey)
	if err != nil {
		t.Fatal(err)
	}
	for name, damage := range damages {
		data, err := fiberchain.PayloadOutputsMake(fiberchain.PayloadKindReceipt, damage(append([]byte{}, receiptRecord...)))
		if err != nil {
			t.Fatal(err)
		}
		tampered := chainTestTransactionResign(t, receipt, append([]coin.TransactionOutput{receipt.Out[0]}, data...), receiptKey)
		peer := chainTestLedger(t, fiber.chainTestFiberConfig)
		for _, block := range fiber.chainTestFiberBlocks {
			if err := peer.BlockCheck(block); err != nil {
				t.Fatal(err)
			}
		}
		chainTestStdoutQuiet(t, func() {
			err = peer.BlockCheck(chainTestFiberBlockMake(head, append(append(coin.Transactions{}, body[:len(body)-1]...), tampered)))
		})
		if err == nil || !strings.Contains(err.Error(), "receipt:") {
			t.Errorf("a receipt %s: %v", name, err)
		}
	}
}
