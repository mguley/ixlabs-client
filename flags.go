package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"strings"
	"time"
)

const defaultTimeout = 5 * time.Minute

// options are the flags every command accepts.
type options struct {
	jsonOutput bool           // -json
	timeout    time.Duration  // -timeout
	args       map[string]any // tool arguments from -args, overridden key by key by -arg
}

// parseFlags parses a command's flags, which may come before, between or
// after its positional arguments, and returns the positional ones.
func parseFlags(name string, args []string, stderr io.Writer) (options, []string, error) {
	opts := options{timeout: defaultTimeout}
	var argsJSON string
	single := make(map[string]any) // from -arg
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	// The parse error is returned, and main prints it; only the usage text
	// goes to stderr from here.
	fs.SetOutput(io.Discard)
	fs.Usage = func() { printUsage(stderr) }
	fs.BoolVar(&opts.jsonOutput, "json", false, "print the full JSON result")
	fs.DurationVar(&opts.timeout, "timeout", defaultTimeout, "give up after this long")
	fs.StringVar(&argsJSON, "args", "", "tool arguments as a JSON object")
	fs.Func("arg", "tool argument as key=value (repeatable)", func(s string) error {
		key, value, err := parseArg(s, os.ReadFile)
		if err != nil {
			return err
		}
		single[key] = value
		return nil
	})

	// FlagSet.Parse stops at the first positional argument, so parse again
	// after each one.
	var positional []string
	for {
		if err := fs.Parse(args); err != nil {
			return options{}, nil, err
		}
		if fs.NArg() == 0 {
			break
		}
		positional = append(positional, fs.Arg(0))
		args = fs.Args()[1:]
	}
	if opts.timeout <= 0 {
		return options{}, nil, fmt.Errorf("-timeout must be positive, got %v", opts.timeout)
	}

	opts.args = single
	if argsJSON != "" {
		obj, err := decodeObject(argsJSON)
		if err != nil {
			return options{}, nil, fmt.Errorf("-args: %w", err)
		}
		maps.Copy(obj, single)
		opts.args = obj
	}
	return opts, positional, nil
}

// parseArg splits one -arg value into a key and a value. "key=value" gives the
// value as JSON when it is valid JSON, and as a string otherwise; "key=@path"
// gives the contents of the file as a string, which is how a playground
// manifest is passed.
func parseArg(s string, readFile func(string) ([]byte, error)) (string, any, error) {
	key, raw, ok := strings.Cut(s, "=")
	if !ok || key == "" {
		return "", nil, fmt.Errorf("want key=value, got %q", s)
	}
	if path, ok := strings.CutPrefix(raw, "@"); ok {
		data, err := readFile(path)
		if err != nil {
			return "", nil, fmt.Errorf("argument %s: %w", key, err)
		}
		return key, string(data), nil
	}
	if !json.Valid([]byte(raw)) {
		return key, raw, nil
	}
	v, err := decodeJSON(raw)
	if err != nil {
		return "", nil, fmt.Errorf("argument %s: %w", key, err)
	}
	return key, v, nil
}

// decodeObject decodes s, which must hold one JSON object.
func decodeObject(s string) (map[string]any, error) {
	v, err := decodeJSON(s)
	if err != nil {
		return nil, err
	}
	obj, ok := v.(map[string]any)
	if !ok {
		return nil, errors.New("want a JSON object")
	}
	return obj, nil
}

// decodeJSON decodes s, which must hold one JSON value. Numbers decode as
// json.Number, so that large integers such as IDs keep every digit.
func decodeJSON(s string) (any, error) {
	// Unmarshal checks that s holds exactly one value; a Decoder alone would
	// stop after the first and miss trailing data.
	var raw json.RawMessage
	if err := json.Unmarshal([]byte(s), &raw); err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	return v, nil
}
