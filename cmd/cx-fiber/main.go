// Command cx-fiber runs a CX chain on a Skycoin fiber chain, see
// docs/ChainOnSkycoin.md. It is a command of its own so that cx carries no
// Skycoin blockchain code.
package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/skycoin/skycoin-cx/t0-cx-core-valuetypes"
	"github.com/skycoin/skycoin-cx/t0-cx-runtime-output"
	"github.com/skycoin/skycoin-cx/t1-cx-core-opcodetable"
	"github.com/skycoin/skycoin-cx/t10-cx-compiler-embedding"
	"github.com/skycoin/skycoin-cx/t4-cx-compiler-astbuild"
	"github.com/skycoin/skycoin-cx/t4-cx-library-compileropcodes"
	chain "github.com/skycoin/skycoin-cx/t5-cx-runtime-chain"
	core "github.com/skycoin/skycoin-cx/t5-cx-runtime-core"
)

// chainOptions holds the flags of cx-fiber. chainOptionsRest are the
// arguments that are not its flags: the sources of node, or the call
// arguments after --call.
type chainOptions struct {
	chainOptionsSpec          string
	chainOptionsOutput        string
	chainOptionsCall          string
	chainOptionsSecretKey     string
	chainOptionsFiber         string
	chainOptionsDirectory     string
	chainOptionsHTTP          string
	chainOptionsPeer          string
	chainOptionsNode          string
	chainOptionsBlockInterval string
	chainOptionsCount         string
	chainOptionsWait          bool
	chainOptionsHelp          bool
	chainOptionsRest          []string
}

func main() {
	os.Exit(chainRun(os.Args[1:]))
}

// chainRun runs cx-fiber with args and returns the exit code.
func chainRun(args []string) int {
	if len(args) == 0 {
		chainUsagePrint()
		return valuetypes.CXCompilationError
	}
	options, problem := chainOptionsParse(args[1:])
	if options.chainOptionsHelp {
		chainUsagePrint()
		return valuetypes.CXSuccess
	}
	if problem != "" {
		return chainFail(problem)
	}
	switch args[0] {
	case "fiber":
		return chainFiberWriteRun(options)
	case "node":
		return chainNodeRun(options)
	case "call":
		return chainNodeCallRun(options)
	case "split":
		return chainNodeSplitRun(options)
	case "state":
		return chainNodeStateRun(options)
	case "help", "-h", "--help":
		chainUsagePrint()
		return valuetypes.CXSuccess
	}
	return chainFail(fmt.Sprintf("unknown command %q, want fiber, node, call, split or state", args[0]))
}

// chainOptionsParse reads the flags of cx-fiber from args. Every argument
// after the value of --call is an argument of the call.
func chainOptionsParse(args []string) (options chainOptions, problem string) {
	for index := 0; index < len(args); index++ {
		arg := args[index]
		if !strings.HasPrefix(arg, "-") {
			options.chainOptionsRest = append(options.chainOptionsRest, arg)
			continue
		}
		name, value, valueGiven := strings.Cut(strings.TrimLeft(arg, "-"), "=")
		var target *string
		switch name {
		case "h", "help":
			options.chainOptionsHelp = true
			continue
		case "wait":
			options.chainOptionsWait = true
			continue
		case "fiber":
			target = &options.chainOptionsFiber
		case "data-dir":
			target = &options.chainOptionsDirectory
		case "http":
			target = &options.chainOptionsHTTP
		case "peer":
			target = &options.chainOptionsPeer
		case "node":
			target = &options.chainOptionsNode
		case "block-interval":
			target = &options.chainOptionsBlockInterval
		case "count":
			target = &options.chainOptionsCount
		case "spec":
			target = &options.chainOptionsSpec
		case "o", "output":
			target = &options.chainOptionsOutput
		case "call":
			target = &options.chainOptionsCall
		case "secret-key":
			target = &options.chainOptionsSecretKey
		default:
			options.chainOptionsRest = append(options.chainOptionsRest, arg)
			continue
		}
		if !valueGiven {
			if index+1 == len(args) {
				return options, fmt.Sprintf("flag %s needs a value", arg)
			}
			index++
			value = args[index]
		}
		*target = value
		if name == "call" {
			options.chainOptionsRest = append(options.chainOptionsRest, args[index+1:]...)
			break
		}
	}
	return options, ""
}

// chainSpecLoad reads the spec file options names and sets the memory sizes
// of the run from it.
func chainSpecLoad(options chainOptions) (chain.Spec, string) {
	if options.chainOptionsSpec == "" {
		return chain.Spec{}, "--spec is missing, cx chain spec prints one"
	}
	content, err := os.ReadFile(options.chainOptionsSpec)
	if err != nil {
		return chain.Spec{}, err.Error()
	}
	spec, problem := chain.SpecRead(content)
	if problem != nil {
		return spec, problem.RefusalMessage
	}
	chain.SpecMemoryApply(spec)
	return spec, ""
}

// chainSourcesRead reads the source files at paths in the order cx chain
// compiles them and returns their names and texts, see
// chain.SourcesCanonical.
func chainSourcesRead(paths []string) ([]string, []string, error) {
	canonical, err := chain.SourcesCanonical(paths)
	if err != nil {
		return nil, nil, err
	}
	names := make([]string, len(canonical))
	texts := make([]string, len(canonical))
	for index, source := range canonical {
		text, err := os.ReadFile(source.SourcePath) //nolint:gosec // the operator names the sources
		if err != nil {
			return nil, nil, err
		}
		names[index], texts[index] = source.SourceName, string(text)
	}
	return names, texts, nil
}

// chainCompile compiles the sources into astbuild.AST with the memory sizes
// of the spec already set, as cx chain does: each file under its name of
// chain.SourcesCanonical, the default libraries, the batch output mode and
// the live net mode.
func chainCompile(sources []string) int {
	fileNames, texts, err := chainSourcesRead(sources)
	if err != nil {
		return chainFail(err.Error())
	}
	core.ExecutorMemoryLimitsClamp()
	compileropcodes.LibraryCompilerSet(embedding.Compiler{})
	embedding.LibrariesPrepare()
	prgrm := embedding.ProgramNew()
	prgrm.ProgramLibrariesEnabled = embedding.LibrariesDefault()
	prgrm.ProgramOperationsEnabled = opcodetable.OpcodeSet{}
	mode, _ := output.ModeByName("batch")
	prgrm.ProgramOutputMode = mode
	lines, err := embedding.ProgramCompile(prgrm, fileNames, texts)
	for _, line := range lines {
		fmt.Fprintln(os.Stderr, line)
	}
	if err != nil {
		return chainFail(err.Error())
	}
	astbuild.AST = prgrm
	return valuetypes.CXSuccess
}

func chainFail(message string) int {
	fmt.Fprintf(os.Stderr, "cx-fiber: %s\n", message)
	return valuetypes.CXCompilationError
}

func chainUsagePrint() {
	fmt.Print(`Usage:
  cx-fiber fiber --secret-key file [-o fiber]
  cx-fiber node --spec file --fiber file --data-dir dir --http port
        [--secret-key file] [--peer host:port,...] [--block-interval seconds] source-files
  cx-fiber call --node url --secret-key file [--wait] --call package.function [arguments]
  cx-fiber split --node url --secret-key file --count n [--wait]
  cx-fiber state --node url

Runs a CX chain on a Skycoin fiber chain, see docs/ChainOnSkycoin.md. The
spec is the one cx chain spec prints.

fiber     Writes the parameters of a new Skycoin fiber chain with the key of
          --secret-key as publisher, fiber.txt without -o.
node      Runs a node of the fiber chain that checks every block by running
          its calls. With --secret-key it publishes the blocks. --http serves
          its CX state and blocks on 127.0.0.1. A node without --secret-key
          takes the blocks from the --http address of --peer and sends its
          transactions there.
call      Sends a call as a transaction signed with --secret-key, which
          burns its coin hours. --wait prints its steps, refusal code and
          the state hash after its block.
split     Splits the largest output of --secret-key into --count outputs.
state     Prints the CX state of a node.
`)
}
