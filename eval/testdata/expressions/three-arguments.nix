# Functions of three arguments, with a value of each type as the last.
builtins.foldl' (a: b: a) 1 null
builtins.foldl' (a: b: a) 1 true
builtins.foldl' (a: b: a) 1 1
builtins.foldl' (a: b: a) 1 1.5
builtins.foldl' (a: b: a) 1 "a"
builtins.foldl' (a: b: a) 1 ./file
builtins.foldl' (a: b: a) 1 [ ]
builtins.foldl' (a: b: a) 1 [ 1 ]
builtins.foldl' (a: b: a) 1 { }
builtins.foldl' (a: b: a) 1 { a = 1; }
builtins.foldl' (a: b: a) 1 (x: x)
builtins.foldl' (a: b: a) 1 toString
builtins.foldl' (a: b: a) 1 (builtins.add 1)
builtins.foldl' (a: b: a) 1 { outPath = "/o"; }
builtins.foldl' (a: b: a) 1 { __toString = s: "t"; }
builtins.foldl' (a: b: a) 1 { __functor = s: x: x; }
builtins.foldl' (a: b: a) 1 (throw "T")
builtins.foldl' 1 1 null
builtins.foldl' 1 1 true
builtins.foldl' 1 1 1
builtins.foldl' 1 1 1.5
builtins.foldl' 1 1 "a"
builtins.foldl' 1 1 ./file
builtins.foldl' 1 1 [ ]
builtins.foldl' 1 1 [ 1 ]
builtins.foldl' 1 1 { }
builtins.foldl' 1 1 { a = 1; }
builtins.foldl' 1 1 (x: x)
builtins.foldl' 1 1 toString
builtins.foldl' 1 1 (builtins.add 1)
builtins.foldl' 1 1 { outPath = "/o"; }
builtins.foldl' 1 1 { __toString = s: "t"; }
builtins.foldl' 1 1 { __functor = s: x: x; }
builtins.foldl' 1 1 (throw "T")
builtins.foldl' (a: 1) 1 null
builtins.foldl' (a: 1) 1 true
builtins.foldl' (a: 1) 1 1
builtins.foldl' (a: 1) 1 1.5
builtins.foldl' (a: 1) 1 "a"
builtins.foldl' (a: 1) 1 ./file
builtins.foldl' (a: 1) 1 [ ]
builtins.foldl' (a: 1) 1 [ 1 ]
builtins.foldl' (a: 1) 1 { }
builtins.foldl' (a: 1) 1 { a = 1; }
builtins.foldl' (a: 1) 1 (x: x)
builtins.foldl' (a: 1) 1 toString
builtins.foldl' (a: 1) 1 (builtins.add 1)
builtins.foldl' (a: 1) 1 { outPath = "/o"; }
builtins.foldl' (a: 1) 1 { __toString = s: "t"; }
builtins.foldl' (a: 1) 1 { __functor = s: x: x; }
builtins.foldl' (a: 1) 1 (throw "T")
builtins.foldl' (a: b: throw "f") 1 null
builtins.foldl' (a: b: throw "f") 1 true
builtins.foldl' (a: b: throw "f") 1 1
builtins.foldl' (a: b: throw "f") 1 1.5
builtins.foldl' (a: b: throw "f") 1 "a"
builtins.foldl' (a: b: throw "f") 1 ./file
builtins.foldl' (a: b: throw "f") 1 [ ]
builtins.foldl' (a: b: throw "f") 1 [ 1 ]
builtins.foldl' (a: b: throw "f") 1 { }
builtins.foldl' (a: b: throw "f") 1 { a = 1; }
builtins.foldl' (a: b: throw "f") 1 (x: x)
builtins.foldl' (a: b: throw "f") 1 toString
builtins.foldl' (a: b: throw "f") 1 (builtins.add 1)
builtins.foldl' (a: b: throw "f") 1 { outPath = "/o"; }
builtins.foldl' (a: b: throw "f") 1 { __toString = s: "t"; }
builtins.foldl' (a: b: throw "f") 1 { __functor = s: x: x; }
builtins.foldl' (a: b: throw "f") 1 (throw "T")
builtins.substring 0 1 null
builtins.substring 0 1 true
builtins.substring 0 1 1
builtins.substring 0 1 1.5
builtins.substring 0 1 "a"
builtins.substring 0 1 ./file
builtins.substring 0 1 [ ]
builtins.substring 0 1 [ 1 ]
builtins.substring 0 1 { }
builtins.substring 0 1 { a = 1; }
builtins.substring 0 1 (x: x)
builtins.substring 0 1 toString
builtins.substring 0 1 (builtins.add 1)
builtins.substring 0 1 { outPath = "/o"; }
builtins.substring 0 1 { __toString = s: "t"; }
builtins.substring 0 1 { __functor = s: x: x; }
builtins.substring 0 1 (throw "T")
builtins.substring 1 -1 null
builtins.substring 1 -1 true
builtins.substring 1 -1 1
builtins.substring 1 -1 1.5
builtins.substring 1 -1 "a"
builtins.substring 1 -1 ./file
builtins.substring 1 -1 [ ]
builtins.substring 1 -1 [ 1 ]
builtins.substring 1 -1 { }
builtins.substring 1 -1 { a = 1; }
builtins.substring 1 -1 (x: x)
builtins.substring 1 -1 toString
builtins.substring 1 -1 (builtins.add 1)
builtins.substring 1 -1 { outPath = "/o"; }
builtins.substring 1 -1 { __toString = s: "t"; }
builtins.substring 1 -1 { __functor = s: x: x; }
builtins.substring 1 -1 (throw "T")
builtins.substring -1 1 null
builtins.substring -1 1 true
builtins.substring -1 1 1
builtins.substring -1 1 1.5
builtins.substring -1 1 "a"
builtins.substring -1 1 ./file
builtins.substring -1 1 [ ]
builtins.substring -1 1 [ 1 ]
builtins.substring -1 1 { }
builtins.substring -1 1 { a = 1; }
builtins.substring -1 1 (x: x)
builtins.substring -1 1 toString
builtins.substring -1 1 (builtins.add 1)
builtins.substring -1 1 { outPath = "/o"; }
builtins.substring -1 1 { __toString = s: "t"; }
builtins.substring -1 1 { __functor = s: x: x; }
builtins.substring -1 1 (throw "T")
builtins.substring "a" 1 null
builtins.substring "a" 1 true
builtins.substring "a" 1 1
builtins.substring "a" 1 1.5
builtins.substring "a" 1 "a"
builtins.substring "a" 1 ./file
builtins.substring "a" 1 [ ]
builtins.substring "a" 1 [ 1 ]
builtins.substring "a" 1 { }
builtins.substring "a" 1 { a = 1; }
builtins.substring "a" 1 (x: x)
builtins.substring "a" 1 toString
builtins.substring "a" 1 (builtins.add 1)
builtins.substring "a" 1 { outPath = "/o"; }
builtins.substring "a" 1 { __toString = s: "t"; }
builtins.substring "a" 1 { __functor = s: x: x; }
builtins.substring "a" 1 (throw "T")
builtins.substring 0 "a" null
builtins.substring 0 "a" true
builtins.substring 0 "a" 1
builtins.substring 0 "a" 1.5
builtins.substring 0 "a" "a"
builtins.substring 0 "a" ./file
builtins.substring 0 "a" [ ]
builtins.substring 0 "a" [ 1 ]
builtins.substring 0 "a" { }
builtins.substring 0 "a" { a = 1; }
builtins.substring 0 "a" (x: x)
builtins.substring 0 "a" toString
builtins.substring 0 "a" (builtins.add 1)
builtins.substring 0 "a" { outPath = "/o"; }
builtins.substring 0 "a" { __toString = s: "t"; }
builtins.substring 0 "a" { __functor = s: x: x; }
builtins.substring 0 "a" (throw "T")
builtins.substring 1.5 1 null
builtins.substring 1.5 1 true
builtins.substring 1.5 1 1
builtins.substring 1.5 1 1.5
builtins.substring 1.5 1 "a"
builtins.substring 1.5 1 ./file
builtins.substring 1.5 1 [ ]
builtins.substring 1.5 1 [ 1 ]
builtins.substring 1.5 1 { }
builtins.substring 1.5 1 { a = 1; }
builtins.substring 1.5 1 (x: x)
builtins.substring 1.5 1 toString
builtins.substring 1.5 1 (builtins.add 1)
builtins.substring 1.5 1 { outPath = "/o"; }
builtins.substring 1.5 1 { __toString = s: "t"; }
builtins.substring 1.5 1 { __functor = s: x: x; }
builtins.substring 1.5 1 (throw "T")
builtins.replaceStrings [ "a" ] [ "b" ] null
builtins.replaceStrings [ "a" ] [ "b" ] true
builtins.replaceStrings [ "a" ] [ "b" ] 1
builtins.replaceStrings [ "a" ] [ "b" ] 1.5
builtins.replaceStrings [ "a" ] [ "b" ] "a"
builtins.replaceStrings [ "a" ] [ "b" ] ./file
builtins.replaceStrings [ "a" ] [ "b" ] [ ]
builtins.replaceStrings [ "a" ] [ "b" ] [ 1 ]
builtins.replaceStrings [ "a" ] [ "b" ] { }
builtins.replaceStrings [ "a" ] [ "b" ] { a = 1; }
builtins.replaceStrings [ "a" ] [ "b" ] (x: x)
builtins.replaceStrings [ "a" ] [ "b" ] toString
builtins.replaceStrings [ "a" ] [ "b" ] (builtins.add 1)
builtins.replaceStrings [ "a" ] [ "b" ] { outPath = "/o"; }
builtins.replaceStrings [ "a" ] [ "b" ] { __toString = s: "t"; }
builtins.replaceStrings [ "a" ] [ "b" ] { __functor = s: x: x; }
builtins.replaceStrings [ "a" ] [ "b" ] (throw "T")
builtins.replaceStrings [ "a" ] [ ] null
builtins.replaceStrings [ "a" ] [ ] true
builtins.replaceStrings [ "a" ] [ ] 1
builtins.replaceStrings [ "a" ] [ ] 1.5
builtins.replaceStrings [ "a" ] [ ] "a"
builtins.replaceStrings [ "a" ] [ ] ./file
builtins.replaceStrings [ "a" ] [ ] [ ]
builtins.replaceStrings [ "a" ] [ ] [ 1 ]
builtins.replaceStrings [ "a" ] [ ] { }
builtins.replaceStrings [ "a" ] [ ] { a = 1; }
builtins.replaceStrings [ "a" ] [ ] (x: x)
builtins.replaceStrings [ "a" ] [ ] toString
builtins.replaceStrings [ "a" ] [ ] (builtins.add 1)
builtins.replaceStrings [ "a" ] [ ] { outPath = "/o"; }
builtins.replaceStrings [ "a" ] [ ] { __toString = s: "t"; }
builtins.replaceStrings [ "a" ] [ ] { __functor = s: x: x; }
builtins.replaceStrings [ "a" ] [ ] (throw "T")
builtins.replaceStrings 1 [ ] null
builtins.replaceStrings 1 [ ] true
builtins.replaceStrings 1 [ ] 1
builtins.replaceStrings 1 [ ] 1.5
builtins.replaceStrings 1 [ ] "a"
builtins.replaceStrings 1 [ ] ./file
builtins.replaceStrings 1 [ ] [ ]
builtins.replaceStrings 1 [ ] [ 1 ]
builtins.replaceStrings 1 [ ] { }
builtins.replaceStrings 1 [ ] { a = 1; }
builtins.replaceStrings 1 [ ] (x: x)
builtins.replaceStrings 1 [ ] toString
builtins.replaceStrings 1 [ ] (builtins.add 1)
builtins.replaceStrings 1 [ ] { outPath = "/o"; }
builtins.replaceStrings 1 [ ] { __toString = s: "t"; }
builtins.replaceStrings 1 [ ] { __functor = s: x: x; }
builtins.replaceStrings 1 [ ] (throw "T")
builtins.replaceStrings [ 1 ] [ "b" ] null
builtins.replaceStrings [ 1 ] [ "b" ] true
builtins.replaceStrings [ 1 ] [ "b" ] 1
builtins.replaceStrings [ 1 ] [ "b" ] 1.5
builtins.replaceStrings [ 1 ] [ "b" ] "a"
builtins.replaceStrings [ 1 ] [ "b" ] ./file
builtins.replaceStrings [ 1 ] [ "b" ] [ ]
builtins.replaceStrings [ 1 ] [ "b" ] [ 1 ]
builtins.replaceStrings [ 1 ] [ "b" ] { }
builtins.replaceStrings [ 1 ] [ "b" ] { a = 1; }
builtins.replaceStrings [ 1 ] [ "b" ] (x: x)
builtins.replaceStrings [ 1 ] [ "b" ] toString
builtins.replaceStrings [ 1 ] [ "b" ] (builtins.add 1)
builtins.replaceStrings [ 1 ] [ "b" ] { outPath = "/o"; }
builtins.replaceStrings [ 1 ] [ "b" ] { __toString = s: "t"; }
builtins.replaceStrings [ 1 ] [ "b" ] { __functor = s: x: x; }
builtins.replaceStrings [ 1 ] [ "b" ] (throw "T")
builtins.replaceStrings [ "a" ] [ 1 ] null
builtins.replaceStrings [ "a" ] [ 1 ] true
builtins.replaceStrings [ "a" ] [ 1 ] 1
builtins.replaceStrings [ "a" ] [ 1 ] 1.5
builtins.replaceStrings [ "a" ] [ 1 ] "a"
builtins.replaceStrings [ "a" ] [ 1 ] ./file
builtins.replaceStrings [ "a" ] [ 1 ] [ ]
builtins.replaceStrings [ "a" ] [ 1 ] [ 1 ]
builtins.replaceStrings [ "a" ] [ 1 ] { }
builtins.replaceStrings [ "a" ] [ 1 ] { a = 1; }
builtins.replaceStrings [ "a" ] [ 1 ] (x: x)
builtins.replaceStrings [ "a" ] [ 1 ] toString
builtins.replaceStrings [ "a" ] [ 1 ] (builtins.add 1)
builtins.replaceStrings [ "a" ] [ 1 ] { outPath = "/o"; }
builtins.replaceStrings [ "a" ] [ 1 ] { __toString = s: "t"; }
builtins.replaceStrings [ "a" ] [ 1 ] { __functor = s: x: x; }
builtins.replaceStrings [ "a" ] [ 1 ] (throw "T")
builtins.replaceStrings [ "" ] [ "-" ] null
builtins.replaceStrings [ "" ] [ "-" ] true
builtins.replaceStrings [ "" ] [ "-" ] 1
builtins.replaceStrings [ "" ] [ "-" ] 1.5
builtins.replaceStrings [ "" ] [ "-" ] "a"
builtins.replaceStrings [ "" ] [ "-" ] ./file
builtins.replaceStrings [ "" ] [ "-" ] [ ]
builtins.replaceStrings [ "" ] [ "-" ] [ 1 ]
builtins.replaceStrings [ "" ] [ "-" ] { }
builtins.replaceStrings [ "" ] [ "-" ] { a = 1; }
builtins.replaceStrings [ "" ] [ "-" ] (x: x)
builtins.replaceStrings [ "" ] [ "-" ] toString
builtins.replaceStrings [ "" ] [ "-" ] (builtins.add 1)
builtins.replaceStrings [ "" ] [ "-" ] { outPath = "/o"; }
builtins.replaceStrings [ "" ] [ "-" ] { __toString = s: "t"; }
builtins.replaceStrings [ "" ] [ "-" ] { __functor = s: x: x; }
builtins.replaceStrings [ "" ] [ "-" ] (throw "T")
builtins.replaceStrings [ "b" ] [ 1 ] null
builtins.replaceStrings [ "b" ] [ 1 ] true
builtins.replaceStrings [ "b" ] [ 1 ] 1
builtins.replaceStrings [ "b" ] [ 1 ] 1.5
builtins.replaceStrings [ "b" ] [ 1 ] "a"
builtins.replaceStrings [ "b" ] [ 1 ] ./file
builtins.replaceStrings [ "b" ] [ 1 ] [ ]
builtins.replaceStrings [ "b" ] [ 1 ] [ 1 ]
builtins.replaceStrings [ "b" ] [ 1 ] { }
builtins.replaceStrings [ "b" ] [ 1 ] { a = 1; }
builtins.replaceStrings [ "b" ] [ 1 ] (x: x)
builtins.replaceStrings [ "b" ] [ 1 ] toString
builtins.replaceStrings [ "b" ] [ 1 ] (builtins.add 1)
builtins.replaceStrings [ "b" ] [ 1 ] { outPath = "/o"; }
builtins.replaceStrings [ "b" ] [ 1 ] { __toString = s: "t"; }
builtins.replaceStrings [ "b" ] [ 1 ] { __functor = s: x: x; }
builtins.replaceStrings [ "b" ] [ 1 ] (throw "T")
