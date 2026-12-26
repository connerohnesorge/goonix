# How the evaluator represents values

## Context

Issue #5 asked for a choice between Go pointers and an arena that hands out
numbers. An arena is easier on the garbage collector, but it frees nothing before
the end, and every access goes through a table.

The first evaluator used plain Go structures: a value of about 150 bytes, and a map for
each set. A NixOS system took 33.6 s and 7.6 GB, against 5 s and 850 MB for Nix.

## Decision

Pointers, laid out like Nix's values. A value is three words, and evaluating it
overwrites it. A set is an array sorted by symbol. Symbols and source positions
are numbers. The same system takes 7.3 to 9.1 s and about 1,500 MB. An arena
was only built as a small prototype, since this meets the target of twice Nix's
time and memory.

The prototypes were removed once the evaluator was measured. Building a small set took about 1.9 µs
and 35 allocations with pointers, and 1.1 µs and 8 allocations with an arena.
Reading it took 0.14 µs with both.

`eval/value.go` reads values through `unsafe.Pointer`, which the garbage collector
follows like any other pointer. Only the methods of `Value` do so.

## Reconsider when

The processor time matters more than the time on the clock: about half of it is
the garbage collector, on other cores.
