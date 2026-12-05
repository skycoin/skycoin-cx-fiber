package main

import (
	"testing"

	"github.com/skycoin/skycoin/src/cipher"
	"github.com/skycoin/skycoin/src/coin"

	"github.com/skycoin/skycoin-cx-fiber/fiberchain"
)

// A payment from an output with no coin hours, one that pays all the coins
// or more, and one that pays more coin hours than the burn leaves are
// refused, and a payment that fits is made and verifies.
func TestIntegrationChainFiberPayRefused(t *testing.T) {
	fiber := chainTestFiberStart(t, chainSpecDefault(), "counter.cx")
	output := fiber.chainTestFiberOutputs[0]
	key := fiber.chainTestFiberKey
	address := cipher.MustAddressFromSecKey(key)
	const coins, hours = 10_000_000, 1000
	pay := func(hours uint64, coins, paidCoins, paidHours uint64) (coin.Transaction, error) {
		outputs := []coin.TransactionOutput{{Address: address, Coins: paidCoins, Hours: paidHours}}
		return fiberchain.TransactionPay(output.Hash(), coins, hours, key, outputs, 10)
	}

	txn, err := pay(hours, coins, 4_000_000, 100)
	if err != nil {
		t.Fatalf("a payment that fits is refused: %v", err)
	}
	if err := txn.Verify(); err != nil {
		t.Fatalf("a payment that fits does not verify: %v", err)
	}
	if len(txn.Out) != 2 || txn.Out[0].Coins != 6_000_000 {
		t.Fatalf("a payment of 4000000 of %d droplets has outputs %+v, want change of 6000000 first", coins, txn.Out)
	}

	refused := []struct {
		name             string
		hours            uint64
		coins, paidCoins uint64
		paidHours        uint64
	}{
		{"no coin hours", 0, coins, 4_000_000, 0},
		{"all the coins", hours, coins, coins, 100},
		{"more coins than the output has", hours, coins, coins + 1_000_000, 100},
		{"more coin hours than the burn leaves", hours, coins, 4_000_000, hours},
	}
	for _, refusal := range refused {
		if txn, err := pay(refusal.hours, refusal.coins, refusal.paidCoins, refusal.paidHours); err == nil {
			t.Errorf("%s: the payment is made with outputs %+v", refusal.name, txn.Out)
		}
	}
}

// A split pays whole coins to each of its outputs whatever the amount of
// the input, and the change takes the rest.
func TestIntegrationChainFiberSplitWholeCoins(t *testing.T) {
	fiber := chainTestFiberStart(t, chainSpecDefault(), "counter.cx")
	output := fiber.chainTestFiberOutputs[0]
	const coins = 7_500_000
	txn, err := fiberchain.TransactionSplitMake(output.Hash(), coins, 1000, fiber.chainTestFiberKey, 2, 10)
	if err != nil {
		t.Fatal(err)
	}
	if err := txn.Verify(); err != nil {
		t.Fatalf("the split does not verify: %v", err)
	}
	if len(txn.Out) != 3 {
		t.Fatalf("the split has %d outputs, want 3", len(txn.Out))
	}
	var total uint64
	for index, out := range txn.Out {
		total += out.Coins
		if index > 0 && out.Coins != 2_000_000 {
			t.Errorf("output %d has %d droplets, want 2000000", index, out.Coins)
		}
	}
	if total != coins || txn.Out[0].Coins != 3_500_000 {
		t.Errorf("the split pays %d droplets with change %d, want %d and 3500000", total, txn.Out[0].Coins, coins)
	}
	if _, err := fiberchain.TransactionSplitMake(output.Hash(), 2_999_999, 1000, fiber.chainTestFiberKey, 2, 10); err == nil {
		t.Error("a split of droplets that give less than a whole coin each is made")
	}
}
