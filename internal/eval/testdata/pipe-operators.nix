# See TestPipeOperatorsMatchNix.
1 |> (x: x + 1)
(x: x + 1) <| 1
1 |> (x: x + 1) |> (x: x * 10)
(x: x * 10) <| (x: x + 1) <| 1
[ 1 2 3 ] |> map (x: x + 1) |> builtins.foldl' (a: b: a + b) 0
builtins.sub <| 5 <| 3
3 |> builtins.sub 5
1 + 2 |> toString
true -> false |> (x: !x)
2 |> (3 - 1)
2 |> -1
1 |> 2
(x: x) <| (x: x) |> 1
1 |> (x: x) <| 2
1 |>
|> 1
1 <|
<| 1
[ 1 |> 2 ]
[ (1 |> toString) ]
{ a = 1 |> toString; b.c = toString <| 2; }
let x = 5 |> (y: y); in x |> toString
if 1 |> (x: x == 1) then 1 |> (x: x) else 2
x: x |> x
(x: x |> toString) 1
with { a = 1; }; a |> toString
assert true |> (x: x); 1
"${1 |> toString}"
1 | > 2
1 < | 2
1 |> throw "x"
throw "a" |> throw "b"
throw "a" <| throw "b"
import DIR/pipe.nix
1 || true |> (x: x)
[ ((x: x) <| 1 |> 2) ]
(x: x) <| (x: x) <| 1 |> 2
