// Command cx-fiber runs a CX chain on a Skycoin fiber chain, see
// docs/ChainOnSkycoin.md. It is a command of its own so that cx carries no
// Skycoin blockchain code.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/skycoin/skycoin-cx/t0-cx-core-output"
	"github.com/skycoin/skycoin-cx/t0-cx-core-valuetypes"
	"github.com/skycoin/skycoin-cx/t0-cx-host-sourceargs"
	"github.com/skycoin/skycoin-cx/t0-cx-library-driver/t0-cx-core-hostpath"
	"github.com/skycoin/skycoin-cx/t3-cx-core-ast"
	"github.com/skycoin/skycoin-cx/t4-cx-compiler-astbuild"
	printer "github.com/skycoin/skycoin-cx/t4-cx-runtime-printer"
	"github.com/skycoin/skycoin-cx/t6-cx-command-programrun"
	"github.com/skycoin/skycoin-cx/t6-cx-compiler-parsing"
	"github.com/skycoin/skycoin-cx/t7-cx-command-embedding"

	chain "github.com/skycoin/cx-chain/cx-chain.state"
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
		return chain.Spec{}, "--spec is missing, cx-chain spec prints one"
	}
	content, err := os.ReadFile(options.chainOptionsSpec)
	if err != nil {
		return chain.Spec{}, err.Error()
	}
	spec, problem := chain.SpecRead(content)
	if problem != nil {
		return spec, string(problem.RefusalDescriptionText)
	}
	chain.SpecMemoryApply(spec)
	return spec, ""
}

// chainSourcesRead reads the source files and directories of paths, as
// cx-chain takes them, in the order cx-chain compiles them and returns
// their names and texts, see chain.SourcesCanonical.
func chainSourcesRead(paths []string) ([]ast.CXSourceFilePathText, []string, error) {
	if len(paths) == 0 {
		return nil, nil, errors.New("the source files of the program are missing")
	}
	cxArgs, sourceFiles, sourceCode, err := sourceargs.ProjectDirectoryParse(paths, true, hostpath.SourceFileInDirectoryNew)
	if err != nil {
		return nil, nil, err
	}
	files := make([]string, len(sourceCode))
	for index, file := range sourceCode {
		text, readErr := io.ReadAll(file)
		if closeErr := file.Close(); readErr == nil {
			readErr = closeErr
		}
		if readErr != nil && err == nil {
			err = readErr
		}
		files[index] = string(text)
	}
	if err != nil {
		return nil, nil, err
	}
	if len(cxArgs) > 0 {
		return nil, nil, errors.New("a chain program takes no program arguments")
	}
	canonical, err := chain.SourcesCanonical(sourceFiles)
	if err != nil {
		return nil, nil, err
	}
	names := make([]ast.CXSourceFilePathText, len(canonical))
	texts := make([]string, len(canonical))
	for index, source := range canonical {
		names[index], texts[index] = source.SourceName, files[source.SourceIndex]
	}
	return names, texts, nil
}

// chainCompile compiles the sources into astbuild.AST with the memory sizes
// of the spec already set, as chainCompile of cx-chain (chain-command.go)
// does, so both reach the same genesis state.
func chainCompile(sources []string) int {
	fileNames, texts, err := chainSourcesRead(sources)
	if err != nil {
		return chainFail(err.Error())
	}
	programrun.ExecutorMemoryLimitsClamp()
	embedding.LibrariesPrepare()
	astbuild.AST = embedding.ProgramNew()
	astbuild.AST.ProgramLibrariesEnabled = embedding.LibrariesDefault()
	mode, _ := output.ModeByName("batch")
	astbuild.AST.ProgramOutputMode = mode
	target := &astbuild.AST.CxIrState.CxIrStateCompileTarget
	target.CompileTargetExecutor = programrun.ExecutorAuto
	target.CompileTargetHostIndependent = true
	target.CompileTargetSourcesClosed = true
	embedding.CompilerStateReset(astbuild.AST)
	if err := parsing.SourceStringsParse(texts, fileNames); err != nil {
		if err != parsing.ErrCompilation {
			return chainFail(err.Error())
		}
		return valuetypes.CXCompilationError
	}
	if _, err := astbuild.AST.FunctionGet(astbuild.AST.CxIrState.CxIrStateNameMain, astbuild.AST.CxIrState.CxIrStateNameMain); err != nil {
		embedding.MainPackageAdd(astbuild.AST)
	}
	if err := parsing.SysInitFunctionAdd(astbuild.AST); err != nil {
		return chainFail("initializing *init: " + err.Error())
	}
	astbuild.LineNo = 0
	if astbuild.AST.CxIrState.CompileErrorList.CompileErrorListFailed {
		printer.CompileErrorsPrint(astbuild.AST)
		return valuetypes.CXCompilationError
	}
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
spec is the one cx-chain spec prints.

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
