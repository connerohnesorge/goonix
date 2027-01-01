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
are numbers. The same system then took 7.3 to 9.1 s and about 1,500 MB. An arena
was only built as a small prototype, since this met the target of twice Nix's
time and memory.

Later changes brought it to 5.1 s and about 1,000 MB:

- A variable has the scope and the slot of its value, which `parser.Resolve` finds
  when a file is read. A scope is an array of values without names.
- A value that is not evaluated yet has the number of its expression and its scope
  in its three words, with nothing else to allocate. The calls that `map` and
  `mapAttrs` make share one description. One result that is not evaluated yet
  keeps all of the list or set that the calls are for.
- `l // r` with a small `r` refers to `l` and does not copy it.
- Go collects garbage when the heap has tripled, not doubled. Setting `GOGC` changes
  that.

The prototypes were removed once the evaluator was measured. Building a small set took about 1.9 µs
and 35 allocations with pointers, and 1.1 µs and 8 allocations with an arena.
Reading it took 0.14 µs with both.

`internal/eval/value.go` reads values through `unsafe.Pointer`, which the garbage collector
follows like any other pointer. Besides the methods of `Value`, only `internal/eval/env.go`,
for the slots of a scope, and `internal/eval/thunk.go` do so.
Reading a file makes a string of its bytes in the same way, without a copy.

## Reconsider when

The processor time matters more than the time on the clock: almost a third of it
is the garbage collector, on other cores.
