# How the evaluator represents values

## Context

Issue #5 asked for a choice between Go pointers and an arena that hands out
numbers. An arena is easier on the garbage collector, but it frees nothing before
the end, and every access goes through a table.

The first evaluator used plain Go structures: a value of about 150 bytes, and a map for
each set. A NixOS system took 13.8 s and 4,389 MB, against 5 s and 850 MB for Nix.

## Decision

Pointers, laid out like Nix's values. A value is three words, and evaluating it
overwrites it. A set is an array sorted by symbol. Symbols and source positions
are numbers. The same system takes 7.3 to 8.2 s and about 1,450 MB. No arena was
built, since this meets the target of twice Nix's time and memory.

`eval/value.go` reads values through `unsafe.Pointer`, which the garbage collector
follows like any other pointer. Only the methods of `Value` do so.

## Reconsider when

The processor time matters more than the time on the clock: about half of it is
the garbage collector, on other cores.
