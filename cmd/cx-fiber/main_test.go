package main

import (
	"bytes"
	"crypto/sha256"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/skycoin/skycoin-cx/t1-cx-core-opcodetable"
	"github.com/skycoin/skycoin-cx/t4-cx-compiler-astbuild"
	chain "github.com/skycoin/cx-chain/cx-chain.state"
)

// chainTestExamples is the directory of the chain examples.
const chainTestExamples = "testdata/chain"

func TestMain(m *testing.M) {
	if os.Getenv("CX_TEST_RUN_MAIN") == "1" {
		chainTestNodeMainAdjust()
		os.Exit(chainRun(os.Args[1:]))
	}
	os.Exit(m.Run())
}

// chainSpecDefault is the spec cx-chain spec prints.
func chainSpecDefault() chain.Spec {
	return chain.Spec{
		SpecVersion:         chain.SpecVersionCurrent,
		SpecLanguageVersion: opcodetable.LanguageVersionCurrent,
		SpecHeapInitial:     opcodetable.HeapSizeInit,
		SpecHeapMax:         opcodetable.HeapSizeMaxBytes,
		SpecStackSizeBytes:  opcodetable.StackSizeBytes,
		SpecStepLimit:       chain.SpecStepLimitDefault,
	}
}

// chainTestStdoutQuiet runs fn with the standard output of the process going
// to the null device, as the CX programs print.
func chainTestStdoutQuiet(t *testing.T, fn func()) {
	t.Helper()
	null, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	stdout := os.Stdout
	os.Stdout = null
	defer func() {
		os.Stdout = stdout
		null.Close() //nolint:errcheck,gosec // the null device
	}()
	fn()
}

// chainTestGenesis compiles the chain example name as cx-fiber node does,
// with the memory sizes of spec, and runs its genesis.
func chainTestGenesis(t *testing.T, spec chain.Spec, name string) chain.Step {
	t.Helper()
	chain.SpecMemoryApply(spec)
	astbuild.TemporaryVariableCounter = 0
	if code := chainCompile([]string{filepath.Join(chainTestExamples, name)}); code != 0 {
		t.Fatalf("compile of %s exits with %d", name, code)
	}
	var step chain.Step
	var problem *chain.Refusal
	chainTestStdoutQuiet(t, func() { step, problem = chain.StepGenesis(astbuild.AST, spec) })
	if problem != nil {
		t.Fatalf("genesis of %s: %s", name, string(problem.RefusalDescriptionText))
	}
	return step
}

// chainTestCalls reads the calls file of the chain example name.
func chainTestCalls(t *testing.T, name string) []chain.Call {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(chainTestExamples, strings.TrimSuffix(name, ".cx")+".calls"))
	if err != nil {
		t.Fatal(err)
	}
	var calls []chain.Call
	for _, line := range strings.Split(string(content), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		call, problem := chain.CallParse(chain.CallLineText(line))
		if problem != nil {
			t.Fatal(string(problem.RefusalDescriptionText))
		}
		calls = append(calls, call)
	}
	return calls
}

var (
	chainTestCxChainOnce  sync.Once
	chainTestCxChainPath  string
	chainTestCxChainError error
)

// chainTestCxChainBuild builds cx-chain once, from the cx-chain of go.mod that the
// tool line vendors, for the tests that check cx-fiber against it.
func chainTestCxChainBuild(t *testing.T) string {
	t.Helper()
	chainTestCxChainOnce.Do(func() {
		directory, err := os.MkdirTemp("", "cx-fiber-test")
		if err != nil {
			chainTestCxChainError = err
			return
		}
		chainTestCxChainPath = filepath.Join(directory, "cx-chain")
		if runtime.GOOS == "windows" {
			chainTestCxChainPath += ".exe"
		}
		output, err := exec.Command("go", "build", "-o", chainTestCxChainPath, "github.com/skycoin/cx-chain").CombinedOutput()
		if err != nil {
			chainTestCxChainError = err
			chainTestCxChainPath = string(output)
		}
	})
	if chainTestCxChainError != nil {
		t.Fatalf("go build cx-chain: %v\n%s", chainTestCxChainError, chainTestCxChainPath)
	}
	return chainTestCxChainPath
}

// chainTestCxChainRun runs the cx-chain chainTestCxChainBuild builds with arguments and
// fails the test when it fails.
func chainTestCxChainRun(t *testing.T, arguments ...string) {
	t.Helper()
	output, err := exec.Command(chainTestCxChainBuild(t), arguments...).CombinedOutput()
	if err != nil {
		t.Fatalf("cx-chain %s: %v\n%s", strings.Join(arguments, " "), err, output)
	}
}

// TestIntegrationChainCompileSameAsCxChain compiles each chain example as cx-fiber node
// does and checks that its genesis state is byte for byte the one cx-chain
// genesis writes, so both commands run the same chain.
func TestIntegrationChainCompileSameAsCxChain(t *testing.T) {
	if testing.Short() {
		t.Skip("builds cx-chain")
	}
	directory := t.TempDir()
	specPath := filepath.Join(directory, "spec.txt")
	if err := os.WriteFile(specPath, chain.SpecWrite(chainSpecDefault()), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"counter.cx", "contract.cx", "slices.cx", "genetic.cx", "fault.cx"} {
		statePath := filepath.Join(directory, name+".cxstate")
		chainTestCxChainRun(t, "genesis", "--spec", specPath, "-o", statePath, filepath.Join(chainTestExamples, name))
		want, err := os.ReadFile(statePath)
		if err != nil {
			t.Fatal(err)
		}
		step := chainTestGenesis(t, chainSpecDefault(), name)
		if !bytes.Equal(step.StepState, want) {
			t.Errorf("%s: the genesis state of cx-fiber differs from that of cx-chain genesis", name)
		}
	}
}

// TestIntegrationChainPackagesSameAsCxChain compiles the bank example, three packages in
// directories of their own, from testdata and from a copy, with the files
// in other orders. The genesis state is the one cx-chain genesis writes for
// the directory, and the program hash is the same both times.
func TestIntegrationChainPackagesSameAsCxChain(t *testing.T) {
	if testing.Short() {
		t.Skip("builds cx-chain")
	}
	directory := t.TempDir()
	specPath := filepath.Join(directory, "spec.txt")
	if err := os.WriteFile(specPath, chain.SpecWrite(chainSpecDefault()), 0o600); err != nil {
		t.Fatal(err)
	}
	bank := filepath.Join(chainTestExamples, "bank")
	statePath := filepath.Join(directory, "bank.cxstate")
	chainTestCxChainRun(t, "genesis", "--spec", specPath, "-o", statePath, bank)
	want, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatal(err)
	}
	orders := [][]string{{"token/token.cx", "main.cx", "ledger/ledger.cx"}, {"ledger/ledger.cx", "main.cx", "token/token.cx"}}
	var hashes [][sha256.Size]byte
	for index, root := range []string{bank, filepath.Join(directory, "copy", "bank")} {
		var paths []string
		for _, file := range orders[index] {
			path := filepath.Join(root, filepath.FromSlash(file))
			if root != bank {
				source, err := os.ReadFile(filepath.Join(bank, filepath.FromSlash(file)))
				if err != nil {
					t.Fatal(err)
				}
				if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, source, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			paths = append(paths, path)
		}
		hash, err := chainProgramHash(paths)
		if err != nil {
			t.Fatal(err)
		}
		hashes = append(hashes, hash)
		spec := chainSpecDefault()
		chain.SpecMemoryApply(spec)
		astbuild.TemporaryVariableCounter = 0
		if code := chainCompile(paths); code != 0 {
			t.Fatalf("compile of %v exits with %d", paths, code)
		}
		var step chain.Step
		var problem *chain.Refusal
		chainTestStdoutQuiet(t, func() { step, problem = chain.StepGenesis(astbuild.AST, spec) })
		if problem != nil {
			t.Fatal(string(problem.RefusalDescriptionText))
		}
		if !bytes.Equal(step.StepState, want) {
			t.Errorf("%s: the genesis state of cx-fiber differs from that of cx-chain genesis", root)
		}
	}
	if hashes[0] != hashes[1] {
		t.Error("the same tree at another path in another order gives another program hash")
	}
}
