package main

import (
	"errors"
	"flag"
	"io"
	"strings"
)

// repeatedStrings collects a flag given more than once, preserving the order the
// caller wrote it in. Order is the input for the commands that use it (a
// sequence of snapshots, a list of reviewer documents), so a map or a set would
// lose the only thing the command needs.
type repeatedStrings []string

func (r *repeatedStrings) String() string { return strings.Join(*r, ",") }

func (r *repeatedStrings) Set(value string) error {
	if strings.TrimSpace(value) == "" {
		return errors.New("an empty path is not an input")
	}
	*r = append(*r, value)
	return nil
}

// threeElementHistoryFlagSet binds the ordered snapshots a history reads. The
// flag is repeatable because a history is a sequence, and a single -model with a
// separator inside it would make the caller encode the order in a string.
func threeElementHistoryFlagSet(models *repeatedStrings) *flag.FlagSet {
	fs := flag.NewFlagSet("three-element history", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.Var(models, "model", "path to a model snapshot JSON; repeat in snapshot order")
	return fs
}
