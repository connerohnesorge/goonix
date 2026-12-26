# Functions of two arguments, with a value of each type as the second.
builtins.add 1 null
builtins.add 1 true
builtins.add 1 1
builtins.add 1 1.5
builtins.add 1 "a"
builtins.add 1 ./file
builtins.add 1 [ ]
builtins.add 1 [ 1 ]
builtins.add 1 { }
builtins.add 1 { a = 1; }
builtins.add 1 (x: x)
builtins.add 1 toString
builtins.add 1 (builtins.add 1)
builtins.add 1 { outPath = "/o"; }
builtins.add 1 { __toString = s: "t"; }
builtins.add 1 { __functor = s: x: x; }
builtins.add 1 (throw "T")
builtins.add 1.5 null
builtins.add 1.5 true
builtins.add 1.5 1
builtins.add 1.5 1.5
builtins.add 1.5 "a"
builtins.add 1.5 ./file
builtins.add 1.5 [ ]
builtins.add 1.5 [ 1 ]
builtins.add 1.5 { }
builtins.add 1.5 { a = 1; }
builtins.add 1.5 (x: x)
builtins.add 1.5 toString
builtins.add 1.5 (builtins.add 1)
builtins.add 1.5 { outPath = "/o"; }
builtins.add 1.5 { __toString = s: "t"; }
builtins.add 1.5 { __functor = s: x: x; }
builtins.add 1.5 (throw "T")
builtins.add "a" null
builtins.add "a" true
builtins.add "a" 1
builtins.add "a" 1.5
builtins.add "a" "a"
builtins.add "a" ./file
builtins.add "a" [ ]
builtins.add "a" [ 1 ]
builtins.add "a" { }
builtins.add "a" { a = 1; }
builtins.add "a" (x: x)
builtins.add "a" toString
builtins.add "a" (builtins.add 1)
builtins.add "a" { outPath = "/o"; }
builtins.add "a" { __toString = s: "t"; }
builtins.add "a" { __functor = s: x: x; }
builtins.add "a" (throw "T")
builtins.sub 1 null
builtins.sub 1 true
builtins.sub 1 1
builtins.sub 1 1.5
builtins.sub 1 "a"
builtins.sub 1 ./file
builtins.sub 1 [ ]
builtins.sub 1 [ 1 ]
builtins.sub 1 { }
builtins.sub 1 { a = 1; }
builtins.sub 1 (x: x)
builtins.sub 1 toString
builtins.sub 1 (builtins.add 1)
builtins.sub 1 { outPath = "/o"; }
builtins.sub 1 { __toString = s: "t"; }
builtins.sub 1 { __functor = s: x: x; }
builtins.sub 1 (throw "T")
builtins.mul 1 null
builtins.mul 1 true
builtins.mul 1 1
builtins.mul 1 1.5
builtins.mul 1 "a"
builtins.mul 1 ./file
builtins.mul 1 [ ]
builtins.mul 1 [ 1 ]
builtins.mul 1 { }
builtins.mul 1 { a = 1; }
builtins.mul 1 (x: x)
builtins.mul 1 toString
builtins.mul 1 (builtins.add 1)
builtins.mul 1 { outPath = "/o"; }
builtins.mul 1 { __toString = s: "t"; }
builtins.mul 1 { __functor = s: x: x; }
builtins.mul 1 (throw "T")
builtins.mul 2.5 null
builtins.mul 2.5 true
builtins.mul 2.5 1
builtins.mul 2.5 1.5
builtins.mul 2.5 "a"
builtins.mul 2.5 ./file
builtins.mul 2.5 [ ]
builtins.mul 2.5 [ 1 ]
builtins.mul 2.5 { }
builtins.mul 2.5 { a = 1; }
builtins.mul 2.5 (x: x)
builtins.mul 2.5 toString
builtins.mul 2.5 (builtins.add 1)
builtins.mul 2.5 { outPath = "/o"; }
builtins.mul 2.5 { __toString = s: "t"; }
builtins.mul 2.5 { __functor = s: x: x; }
builtins.mul 2.5 (throw "T")
builtins.div 7 null
builtins.div 7 true
builtins.div 7 1
builtins.div 7 1.5
builtins.div 7 "a"
builtins.div 7 ./file
builtins.div 7 [ ]
builtins.div 7 [ 1 ]
builtins.div 7 { }
builtins.div 7 { a = 1; }
builtins.div 7 (x: x)
builtins.div 7 toString
builtins.div 7 (builtins.add 1)
builtins.div 7 { outPath = "/o"; }
builtins.div 7 { __toString = s: "t"; }
builtins.div 7 { __functor = s: x: x; }
builtins.div 7 (throw "T")
builtins.div 7.5 null
builtins.div 7.5 true
builtins.div 7.5 1
builtins.div 7.5 1.5
builtins.div 7.5 "a"
builtins.div 7.5 ./file
builtins.div 7.5 [ ]
builtins.div 7.5 [ 1 ]
builtins.div 7.5 { }
builtins.div 7.5 { a = 1; }
builtins.div 7.5 (x: x)
builtins.div 7.5 toString
builtins.div 7.5 (builtins.add 1)
builtins.div 7.5 { outPath = "/o"; }
builtins.div 7.5 { __toString = s: "t"; }
builtins.div 7.5 { __functor = s: x: x; }
builtins.div 7.5 (throw "T")
builtins.bitAnd 6 null
builtins.bitAnd 6 true
builtins.bitAnd 6 1
builtins.bitAnd 6 1.5
builtins.bitAnd 6 "a"
builtins.bitAnd 6 ./file
builtins.bitAnd 6 [ ]
builtins.bitAnd 6 [ 1 ]
builtins.bitAnd 6 { }
builtins.bitAnd 6 { a = 1; }
builtins.bitAnd 6 (x: x)
builtins.bitAnd 6 toString
builtins.bitAnd 6 (builtins.add 1)
builtins.bitAnd 6 { outPath = "/o"; }
builtins.bitAnd 6 { __toString = s: "t"; }
builtins.bitAnd 6 { __functor = s: x: x; }
builtins.bitAnd 6 (throw "T")
builtins.bitOr 6 null
builtins.bitOr 6 true
builtins.bitOr 6 1
builtins.bitOr 6 1.5
builtins.bitOr 6 "a"
builtins.bitOr 6 ./file
builtins.bitOr 6 [ ]
builtins.bitOr 6 [ 1 ]
builtins.bitOr 6 { }
builtins.bitOr 6 { a = 1; }
builtins.bitOr 6 (x: x)
builtins.bitOr 6 toString
builtins.bitOr 6 (builtins.add 1)
builtins.bitOr 6 { outPath = "/o"; }
builtins.bitOr 6 { __toString = s: "t"; }
builtins.bitOr 6 { __functor = s: x: x; }
builtins.bitOr 6 (throw "T")
builtins.bitXor 6 null
builtins.bitXor 6 true
builtins.bitXor 6 1
builtins.bitXor 6 1.5
builtins.bitXor 6 "a"
builtins.bitXor 6 ./file
builtins.bitXor 6 [ ]
builtins.bitXor 6 [ 1 ]
builtins.bitXor 6 { }
builtins.bitXor 6 { a = 1; }
builtins.bitXor 6 (x: x)
builtins.bitXor 6 toString
builtins.bitXor 6 (builtins.add 1)
builtins.bitXor 6 { outPath = "/o"; }
builtins.bitXor 6 { __toString = s: "t"; }
builtins.bitXor 6 { __functor = s: x: x; }
builtins.bitXor 6 (throw "T")
builtins.lessThan 1 null
builtins.lessThan 1 true
builtins.lessThan 1 1
builtins.lessThan 1 1.5
builtins.lessThan 1 "a"
builtins.lessThan 1 ./file
builtins.lessThan 1 [ ]
builtins.lessThan 1 [ 1 ]
builtins.lessThan 1 { }
builtins.lessThan 1 { a = 1; }
builtins.lessThan 1 (x: x)
builtins.lessThan 1 toString
builtins.lessThan 1 (builtins.add 1)
builtins.lessThan 1 { outPath = "/o"; }
builtins.lessThan 1 { __toString = s: "t"; }
builtins.lessThan 1 { __functor = s: x: x; }
builtins.lessThan 1 (throw "T")
builtins.lessThan 1.5 null
builtins.lessThan 1.5 true
builtins.lessThan 1.5 1
builtins.lessThan 1.5 1.5
builtins.lessThan 1.5 "a"
builtins.lessThan 1.5 ./file
builtins.lessThan 1.5 [ ]
builtins.lessThan 1.5 [ 1 ]
builtins.lessThan 1.5 { }
builtins.lessThan 1.5 { a = 1; }
builtins.lessThan 1.5 (x: x)
builtins.lessThan 1.5 toString
builtins.lessThan 1.5 (builtins.add 1)
builtins.lessThan 1.5 { outPath = "/o"; }
builtins.lessThan 1.5 { __toString = s: "t"; }
builtins.lessThan 1.5 { __functor = s: x: x; }
builtins.lessThan 1.5 (throw "T")
builtins.lessThan "a" null
builtins.lessThan "a" true
builtins.lessThan "a" 1
builtins.lessThan "a" 1.5
builtins.lessThan "a" "a"
builtins.lessThan "a" ./file
builtins.lessThan "a" [ ]
builtins.lessThan "a" [ 1 ]
builtins.lessThan "a" { }
builtins.lessThan "a" { a = 1; }
builtins.lessThan "a" (x: x)
builtins.lessThan "a" toString
builtins.lessThan "a" (builtins.add 1)
builtins.lessThan "a" { outPath = "/o"; }
builtins.lessThan "a" { __toString = s: "t"; }
builtins.lessThan "a" { __functor = s: x: x; }
builtins.lessThan "a" (throw "T")
builtins.lessThan [ 1 ] null
builtins.lessThan [ 1 ] true
builtins.lessThan [ 1 ] 1
builtins.lessThan [ 1 ] 1.5
builtins.lessThan [ 1 ] "a"
builtins.lessThan [ 1 ] ./file
builtins.lessThan [ 1 ] [ ]
builtins.lessThan [ 1 ] [ 1 ]
builtins.lessThan [ 1 ] { }
builtins.lessThan [ 1 ] { a = 1; }
builtins.lessThan [ 1 ] (x: x)
builtins.lessThan [ 1 ] toString
builtins.lessThan [ 1 ] (builtins.add 1)
builtins.lessThan [ 1 ] { outPath = "/o"; }
builtins.lessThan [ 1 ] { __toString = s: "t"; }
builtins.lessThan [ 1 ] { __functor = s: x: x; }
builtins.lessThan [ 1 ] (throw "T")
builtins.lessThan null null
builtins.lessThan null true
builtins.lessThan null 1
builtins.lessThan null 1.5
builtins.lessThan null "a"
builtins.lessThan null ./file
builtins.lessThan null [ ]
builtins.lessThan null [ 1 ]
builtins.lessThan null { }
builtins.lessThan null { a = 1; }
builtins.lessThan null (x: x)
builtins.lessThan null toString
builtins.lessThan null (builtins.add 1)
builtins.lessThan null { outPath = "/o"; }
builtins.lessThan null { __toString = s: "t"; }
builtins.lessThan null { __functor = s: x: x; }
builtins.lessThan null (throw "T")
builtins.all (x: x) null
builtins.all (x: x) true
builtins.all (x: x) 1
builtins.all (x: x) 1.5
builtins.all (x: x) "a"
builtins.all (x: x) ./file
builtins.all (x: x) [ ]
builtins.all (x: x) [ 1 ]
builtins.all (x: x) { }
builtins.all (x: x) { a = 1; }
builtins.all (x: x) (x: x)
builtins.all (x: x) toString
builtins.all (x: x) (builtins.add 1)
builtins.all (x: x) { outPath = "/o"; }
builtins.all (x: x) { __toString = s: "t"; }
builtins.all (x: x) { __functor = s: x: x; }
builtins.all (x: x) (throw "T")
builtins.all (x: 1) null
builtins.all (x: 1) true
builtins.all (x: 1) 1
builtins.all (x: 1) 1.5
builtins.all (x: 1) "a"
builtins.all (x: 1) ./file
builtins.all (x: 1) [ ]
builtins.all (x: 1) [ 1 ]
builtins.all (x: 1) { }
builtins.all (x: 1) { a = 1; }
builtins.all (x: 1) (x: x)
builtins.all (x: 1) toString
builtins.all (x: 1) (builtins.add 1)
builtins.all (x: 1) { outPath = "/o"; }
builtins.all (x: 1) { __toString = s: "t"; }
builtins.all (x: 1) { __functor = s: x: x; }
builtins.all (x: 1) (throw "T")
builtins.all 1 null
builtins.all 1 true
builtins.all 1 1
builtins.all 1 1.5
builtins.all 1 "a"
builtins.all 1 ./file
builtins.all 1 [ ]
builtins.all 1 [ 1 ]
builtins.all 1 { }
builtins.all 1 { a = 1; }
builtins.all 1 (x: x)
builtins.all 1 toString
builtins.all 1 (builtins.add 1)
builtins.all 1 { outPath = "/o"; }
builtins.all 1 { __toString = s: "t"; }
builtins.all 1 { __functor = s: x: x; }
builtins.all 1 (throw "T")
builtins.any (x: x) null
builtins.any (x: x) true
builtins.any (x: x) 1
builtins.any (x: x) 1.5
builtins.any (x: x) "a"
builtins.any (x: x) ./file
builtins.any (x: x) [ ]
builtins.any (x: x) [ 1 ]
builtins.any (x: x) { }
builtins.any (x: x) { a = 1; }
builtins.any (x: x) (x: x)
builtins.any (x: x) toString
builtins.any (x: x) (builtins.add 1)
builtins.any (x: x) { outPath = "/o"; }
builtins.any (x: x) { __toString = s: "t"; }
builtins.any (x: x) { __functor = s: x: x; }
builtins.any (x: x) (throw "T")
builtins.any 1 null
builtins.any 1 true
builtins.any 1 1
builtins.any 1 1.5
builtins.any 1 "a"
builtins.any 1 ./file
builtins.any 1 [ ]
builtins.any 1 [ 1 ]
builtins.any 1 { }
builtins.any 1 { a = 1; }
builtins.any 1 (x: x)
builtins.any 1 toString
builtins.any 1 (builtins.add 1)
builtins.any 1 { outPath = "/o"; }
builtins.any 1 { __toString = s: "t"; }
builtins.any 1 { __functor = s: x: x; }
builtins.any 1 (throw "T")
builtins.filter (x: x) null
builtins.filter (x: x) true
builtins.filter (x: x) 1
builtins.filter (x: x) 1.5
builtins.filter (x: x) "a"
builtins.filter (x: x) ./file
builtins.filter (x: x) [ ]
builtins.filter (x: x) [ 1 ]
builtins.filter (x: x) { }
builtins.filter (x: x) { a = 1; }
builtins.filter (x: x) (x: x)
builtins.filter (x: x) toString
builtins.filter (x: x) (builtins.add 1)
builtins.filter (x: x) { outPath = "/o"; }
builtins.filter (x: x) { __toString = s: "t"; }
builtins.filter (x: x) { __functor = s: x: x; }
builtins.filter (x: x) (throw "T")
builtins.filter 1 null
builtins.filter 1 true
builtins.filter 1 1
builtins.filter 1 1.5
builtins.filter 1 "a"
builtins.filter 1 ./file
builtins.filter 1 [ ]
builtins.filter 1 [ 1 ]
builtins.filter 1 { }
builtins.filter 1 { a = 1; }
builtins.filter 1 (x: x)
builtins.filter 1 toString
builtins.filter 1 (builtins.add 1)
builtins.filter 1 { outPath = "/o"; }
builtins.filter 1 { __toString = s: "t"; }
builtins.filter 1 { __functor = s: x: x; }
builtins.filter 1 (throw "T")
builtins.map (x: x) null
builtins.map (x: x) true
builtins.map (x: x) 1
builtins.map (x: x) 1.5
builtins.map (x: x) "a"
builtins.map (x: x) ./file
builtins.map (x: x) [ ]
builtins.map (x: x) [ 1 ]
builtins.map (x: x) { }
builtins.map (x: x) { a = 1; }
builtins.map (x: x) (x: x)
builtins.map (x: x) toString
builtins.map (x: x) (builtins.add 1)
builtins.map (x: x) { outPath = "/o"; }
builtins.map (x: x) { __toString = s: "t"; }
builtins.map (x: x) { __functor = s: x: x; }
builtins.map (x: x) (throw "T")
builtins.map 1 null
builtins.map 1 true
builtins.map 1 1
builtins.map 1 1.5
builtins.map 1 "a"
builtins.map 1 ./file
builtins.map 1 [ ]
builtins.map 1 [ 1 ]
builtins.map 1 { }
builtins.map 1 { a = 1; }
builtins.map 1 (x: x)
builtins.map 1 toString
builtins.map 1 (builtins.add 1)
builtins.map 1 { outPath = "/o"; }
builtins.map 1 { __toString = s: "t"; }
builtins.map 1 { __functor = s: x: x; }
builtins.map 1 (throw "T")
builtins.map { __functor = 1; } null
builtins.map { __functor = 1; } true
builtins.map { __functor = 1; } 1
builtins.map { __functor = 1; } 1.5
builtins.map { __functor = 1; } "a"
builtins.map { __functor = 1; } ./file
builtins.map { __functor = 1; } [ ]
builtins.map { __functor = 1; } [ 1 ]
builtins.map { __functor = 1; } { }
builtins.map { __functor = 1; } { a = 1; }
builtins.map { __functor = 1; } (x: x)
builtins.map { __functor = 1; } toString
builtins.map { __functor = 1; } (builtins.add 1)
builtins.map { __functor = 1; } { outPath = "/o"; }
builtins.map { __functor = 1; } { __toString = s: "t"; }
builtins.map { __functor = 1; } { __functor = s: x: x; }
builtins.map { __functor = 1; } (throw "T")
builtins.concatMap (x: x) null
builtins.concatMap (x: x) true
builtins.concatMap (x: x) 1
builtins.concatMap (x: x) 1.5
builtins.concatMap (x: x) "a"
builtins.concatMap (x: x) ./file
builtins.concatMap (x: x) [ ]
builtins.concatMap (x: x) [ 1 ]
builtins.concatMap (x: x) { }
builtins.concatMap (x: x) { a = 1; }
builtins.concatMap (x: x) (x: x)
builtins.concatMap (x: x) toString
builtins.concatMap (x: x) (builtins.add 1)
builtins.concatMap (x: x) { outPath = "/o"; }
builtins.concatMap (x: x) { __toString = s: "t"; }
builtins.concatMap (x: x) { __functor = s: x: x; }
builtins.concatMap (x: x) (throw "T")
builtins.concatMap (x: [ x ]) null
builtins.concatMap (x: [ x ]) true
builtins.concatMap (x: [ x ]) 1
builtins.concatMap (x: [ x ]) 1.5
builtins.concatMap (x: [ x ]) "a"
builtins.concatMap (x: [ x ]) ./file
builtins.concatMap (x: [ x ]) [ ]
builtins.concatMap (x: [ x ]) [ 1 ]
builtins.concatMap (x: [ x ]) { }
builtins.concatMap (x: [ x ]) { a = 1; }
builtins.concatMap (x: [ x ]) (x: x)
builtins.concatMap (x: [ x ]) toString
builtins.concatMap (x: [ x ]) (builtins.add 1)
builtins.concatMap (x: [ x ]) { outPath = "/o"; }
builtins.concatMap (x: [ x ]) { __toString = s: "t"; }
builtins.concatMap (x: [ x ]) { __functor = s: x: x; }
builtins.concatMap (x: [ x ]) (throw "T")
builtins.concatMap 1 null
builtins.concatMap 1 true
builtins.concatMap 1 1
builtins.concatMap 1 1.5
builtins.concatMap 1 "a"
builtins.concatMap 1 ./file
builtins.concatMap 1 [ ]
builtins.concatMap 1 [ 1 ]
builtins.concatMap 1 { }
builtins.concatMap 1 { a = 1; }
builtins.concatMap 1 (x: x)
builtins.concatMap 1 toString
builtins.concatMap 1 (builtins.add 1)
builtins.concatMap 1 { outPath = "/o"; }
builtins.concatMap 1 { __toString = s: "t"; }
builtins.concatMap 1 { __functor = s: x: x; }
builtins.concatMap 1 (throw "T")
builtins.partition (x: true) null
builtins.partition (x: true) true
builtins.partition (x: true) 1
builtins.partition (x: true) 1.5
builtins.partition (x: true) "a"
builtins.partition (x: true) ./file
builtins.partition (x: true) [ ]
builtins.partition (x: true) [ 1 ]
builtins.partition (x: true) { }
builtins.partition (x: true) { a = 1; }
builtins.partition (x: true) (x: x)
builtins.partition (x: true) toString
builtins.partition (x: true) (builtins.add 1)
builtins.partition (x: true) { outPath = "/o"; }
builtins.partition (x: true) { __toString = s: "t"; }
builtins.partition (x: true) { __functor = s: x: x; }
builtins.partition (x: true) (throw "T")
builtins.partition 1 null
builtins.partition 1 true
builtins.partition 1 1
builtins.partition 1 1.5
builtins.partition 1 "a"
builtins.partition 1 ./file
builtins.partition 1 [ ]
builtins.partition 1 [ 1 ]
builtins.partition 1 { }
builtins.partition 1 { a = 1; }
builtins.partition 1 (x: x)
builtins.partition 1 toString
builtins.partition 1 (builtins.add 1)
builtins.partition 1 { outPath = "/o"; }
builtins.partition 1 { __toString = s: "t"; }
builtins.partition 1 { __functor = s: x: x; }
builtins.partition 1 (throw "T")
builtins.groupBy (x: "k") null
builtins.groupBy (x: "k") true
builtins.groupBy (x: "k") 1
builtins.groupBy (x: "k") 1.5
builtins.groupBy (x: "k") "a"
builtins.groupBy (x: "k") ./file
builtins.groupBy (x: "k") [ ]
builtins.groupBy (x: "k") [ 1 ]
builtins.groupBy (x: "k") { }
builtins.groupBy (x: "k") { a = 1; }
builtins.groupBy (x: "k") (x: x)
builtins.groupBy (x: "k") toString
builtins.groupBy (x: "k") (builtins.add 1)
builtins.groupBy (x: "k") { outPath = "/o"; }
builtins.groupBy (x: "k") { __toString = s: "t"; }
builtins.groupBy (x: "k") { __functor = s: x: x; }
builtins.groupBy (x: "k") (throw "T")
builtins.groupBy (x: x) null
builtins.groupBy (x: x) true
builtins.groupBy (x: x) 1
builtins.groupBy (x: x) 1.5
builtins.groupBy (x: x) "a"
builtins.groupBy (x: x) ./file
builtins.groupBy (x: x) [ ]
builtins.groupBy (x: x) [ 1 ]
builtins.groupBy (x: x) { }
builtins.groupBy (x: x) { a = 1; }
builtins.groupBy (x: x) (x: x)
builtins.groupBy (x: x) toString
builtins.groupBy (x: x) (builtins.add 1)
builtins.groupBy (x: x) { outPath = "/o"; }
builtins.groupBy (x: x) { __toString = s: "t"; }
builtins.groupBy (x: x) { __functor = s: x: x; }
builtins.groupBy (x: x) (throw "T")
builtins.groupBy 1 null
builtins.groupBy 1 true
builtins.groupBy 1 1
builtins.groupBy 1 1.5
builtins.groupBy 1 "a"
builtins.groupBy 1 ./file
builtins.groupBy 1 [ ]
builtins.groupBy 1 [ 1 ]
builtins.groupBy 1 { }
builtins.groupBy 1 { a = 1; }
builtins.groupBy 1 (x: x)
builtins.groupBy 1 toString
builtins.groupBy 1 (builtins.add 1)
builtins.groupBy 1 { outPath = "/o"; }
builtins.groupBy 1 { __toString = s: "t"; }
builtins.groupBy 1 { __functor = s: x: x; }
builtins.groupBy 1 (throw "T")
builtins.genList (i: i) null
builtins.genList (i: i) true
builtins.genList (i: i) 1
builtins.genList (i: i) 1.5
builtins.genList (i: i) "a"
builtins.genList (i: i) ./file
builtins.genList (i: i) [ ]
builtins.genList (i: i) [ 1 ]
builtins.genList (i: i) { }
builtins.genList (i: i) { a = 1; }
builtins.genList (i: i) (x: x)
builtins.genList (i: i) toString
builtins.genList (i: i) (builtins.add 1)
builtins.genList (i: i) { outPath = "/o"; }
builtins.genList (i: i) { __toString = s: "t"; }
builtins.genList (i: i) { __functor = s: x: x; }
builtins.genList (i: i) (throw "T")
builtins.genList 1 null
builtins.genList 1 true
builtins.genList 1 1
builtins.genList 1 1.5
builtins.genList 1 "a"
builtins.genList 1 ./file
builtins.genList 1 [ ]
builtins.genList 1 [ 1 ]
builtins.genList 1 { }
builtins.genList 1 { a = 1; }
builtins.genList 1 (x: x)
builtins.genList 1 toString
builtins.genList 1 (builtins.add 1)
builtins.genList 1 { outPath = "/o"; }
builtins.genList 1 { __toString = s: "t"; }
builtins.genList 1 { __functor = s: x: x; }
builtins.genList 1 (throw "T")
builtins.sort (a: b: a < b) null
builtins.sort (a: b: a < b) true
builtins.sort (a: b: a < b) 1
builtins.sort (a: b: a < b) 1.5
builtins.sort (a: b: a < b) "a"
builtins.sort (a: b: a < b) ./file
builtins.sort (a: b: a < b) [ ]
builtins.sort (a: b: a < b) [ 1 ]
builtins.sort (a: b: a < b) { }
builtins.sort (a: b: a < b) { a = 1; }
builtins.sort (a: b: a < b) (x: x)
builtins.sort (a: b: a < b) toString
builtins.sort (a: b: a < b) (builtins.add 1)
builtins.sort (a: b: a < b) { outPath = "/o"; }
builtins.sort (a: b: a < b) { __toString = s: "t"; }
builtins.sort (a: b: a < b) { __functor = s: x: x; }
builtins.sort (a: b: a < b) (throw "T")
builtins.sort 1 null
builtins.sort 1 true
builtins.sort 1 1
builtins.sort 1 1.5
builtins.sort 1 "a"
builtins.sort 1 ./file
builtins.sort 1 [ ]
builtins.sort 1 [ 1 ]
builtins.sort 1 { }
builtins.sort 1 { a = 1; }
builtins.sort 1 (x: x)
builtins.sort 1 toString
builtins.sort 1 (builtins.add 1)
builtins.sort 1 { outPath = "/o"; }
builtins.sort 1 { __toString = s: "t"; }
builtins.sort 1 { __functor = s: x: x; }
builtins.sort 1 (throw "T")
builtins.sort (a: 1) null
builtins.sort (a: 1) true
builtins.sort (a: 1) 1
builtins.sort (a: 1) 1.5
builtins.sort (a: 1) "a"
builtins.sort (a: 1) ./file
builtins.sort (a: 1) [ ]
builtins.sort (a: 1) [ 1 ]
builtins.sort (a: 1) { }
builtins.sort (a: 1) { a = 1; }
builtins.sort (a: 1) (x: x)
builtins.sort (a: 1) toString
builtins.sort (a: 1) (builtins.add 1)
builtins.sort (a: 1) { outPath = "/o"; }
builtins.sort (a: 1) { __toString = s: "t"; }
builtins.sort (a: 1) { __functor = s: x: x; }
builtins.sort (a: 1) (throw "T")
builtins.elem 1 null
builtins.elem 1 true
builtins.elem 1 1
builtins.elem 1 1.5
builtins.elem 1 "a"
builtins.elem 1 ./file
builtins.elem 1 [ ]
builtins.elem 1 [ 1 ]
builtins.elem 1 { }
builtins.elem 1 { a = 1; }
builtins.elem 1 (x: x)
builtins.elem 1 toString
builtins.elem 1 (builtins.add 1)
builtins.elem 1 { outPath = "/o"; }
builtins.elem 1 { __toString = s: "t"; }
builtins.elem 1 { __functor = s: x: x; }
builtins.elem 1 (throw "T")
builtins.elem "a" null
builtins.elem "a" true
builtins.elem "a" 1
builtins.elem "a" 1.5
builtins.elem "a" "a"
builtins.elem "a" ./file
builtins.elem "a" [ ]
builtins.elem "a" [ 1 ]
builtins.elem "a" { }
builtins.elem "a" { a = 1; }
builtins.elem "a" (x: x)
builtins.elem "a" toString
builtins.elem "a" (builtins.add 1)
builtins.elem "a" { outPath = "/o"; }
builtins.elem "a" { __toString = s: "t"; }
builtins.elem "a" { __functor = s: x: x; }
builtins.elem "a" (throw "T")
builtins.elem (x: x) null
builtins.elem (x: x) true
builtins.elem (x: x) 1
builtins.elem (x: x) 1.5
builtins.elem (x: x) "a"
builtins.elem (x: x) ./file
builtins.elem (x: x) [ ]
builtins.elem (x: x) [ 1 ]
builtins.elem (x: x) { }
builtins.elem (x: x) { a = 1; }
builtins.elem (x: x) (x: x)
builtins.elem (x: x) toString
builtins.elem (x: x) (builtins.add 1)
builtins.elem (x: x) { outPath = "/o"; }
builtins.elem (x: x) { __toString = s: "t"; }
builtins.elem (x: x) { __functor = s: x: x; }
builtins.elem (x: x) (throw "T")
builtins.elem (throw "e") null
builtins.elem (throw "e") true
builtins.elem (throw "e") 1
builtins.elem (throw "e") 1.5
builtins.elem (throw "e") "a"
builtins.elem (throw "e") ./file
builtins.elem (throw "e") [ ]
builtins.elem (throw "e") [ 1 ]
builtins.elem (throw "e") { }
builtins.elem (throw "e") { a = 1; }
builtins.elem (throw "e") (x: x)
builtins.elem (throw "e") toString
builtins.elem (throw "e") (builtins.add 1)
builtins.elem (throw "e") { outPath = "/o"; }
builtins.elem (throw "e") { __toString = s: "t"; }
builtins.elem (throw "e") { __functor = s: x: x; }
builtins.elem (throw "e") (throw "T")
builtins.elemAt [ 1 2 ] null
builtins.elemAt [ 1 2 ] true
builtins.elemAt [ 1 2 ] 1
builtins.elemAt [ 1 2 ] 1.5
builtins.elemAt [ 1 2 ] "a"
builtins.elemAt [ 1 2 ] ./file
builtins.elemAt [ 1 2 ] [ ]
builtins.elemAt [ 1 2 ] [ 1 ]
builtins.elemAt [ 1 2 ] { }
builtins.elemAt [ 1 2 ] { a = 1; }
builtins.elemAt [ 1 2 ] (x: x)
builtins.elemAt [ 1 2 ] toString
builtins.elemAt [ 1 2 ] (builtins.add 1)
builtins.elemAt [ 1 2 ] { outPath = "/o"; }
builtins.elemAt [ 1 2 ] { __toString = s: "t"; }
builtins.elemAt [ 1 2 ] { __functor = s: x: x; }
builtins.elemAt [ 1 2 ] (throw "T")
builtins.elemAt 1 null
builtins.elemAt 1 true
builtins.elemAt 1 1
builtins.elemAt 1 1.5
builtins.elemAt 1 "a"
builtins.elemAt 1 ./file
builtins.elemAt 1 [ ]
builtins.elemAt 1 [ 1 ]
builtins.elemAt 1 { }
builtins.elemAt 1 { a = 1; }
builtins.elemAt 1 (x: x)
builtins.elemAt 1 toString
builtins.elemAt 1 (builtins.add 1)
builtins.elemAt 1 { outPath = "/o"; }
builtins.elemAt 1 { __toString = s: "t"; }
builtins.elemAt 1 { __functor = s: x: x; }
builtins.elemAt 1 (throw "T")
builtins.catAttrs "a" null
builtins.catAttrs "a" true
builtins.catAttrs "a" 1
builtins.catAttrs "a" 1.5
builtins.catAttrs "a" "a"
builtins.catAttrs "a" ./file
builtins.catAttrs "a" [ ]
builtins.catAttrs "a" [ 1 ]
builtins.catAttrs "a" { }
builtins.catAttrs "a" { a = 1; }
builtins.catAttrs "a" (x: x)
builtins.catAttrs "a" toString
builtins.catAttrs "a" (builtins.add 1)
builtins.catAttrs "a" { outPath = "/o"; }
builtins.catAttrs "a" { __toString = s: "t"; }
builtins.catAttrs "a" { __functor = s: x: x; }
builtins.catAttrs "a" (throw "T")
builtins.catAttrs 1 null
builtins.catAttrs 1 true
builtins.catAttrs 1 1
builtins.catAttrs 1 1.5
builtins.catAttrs 1 "a"
builtins.catAttrs 1 ./file
builtins.catAttrs 1 [ ]
builtins.catAttrs 1 [ 1 ]
builtins.catAttrs 1 { }
builtins.catAttrs 1 { a = 1; }
builtins.catAttrs 1 (x: x)
builtins.catAttrs 1 toString
builtins.catAttrs 1 (builtins.add 1)
builtins.catAttrs 1 { outPath = "/o"; }
builtins.catAttrs 1 { __toString = s: "t"; }
builtins.catAttrs 1 { __functor = s: x: x; }
builtins.catAttrs 1 (throw "T")
builtins.getAttr "a" null
builtins.getAttr "a" true
builtins.getAttr "a" 1
builtins.getAttr "a" 1.5
builtins.getAttr "a" "a"
builtins.getAttr "a" ./file
builtins.getAttr "a" [ ]
builtins.getAttr "a" [ 1 ]
builtins.getAttr "a" { }
builtins.getAttr "a" { a = 1; }
builtins.getAttr "a" (x: x)
builtins.getAttr "a" toString
builtins.getAttr "a" (builtins.add 1)
builtins.getAttr "a" { outPath = "/o"; }
builtins.getAttr "a" { __toString = s: "t"; }
builtins.getAttr "a" { __functor = s: x: x; }
builtins.getAttr "a" (throw "T")
builtins.getAttr "b" null
builtins.getAttr "b" true
builtins.getAttr "b" 1
builtins.getAttr "b" 1.5
builtins.getAttr "b" "a"
builtins.getAttr "b" ./file
builtins.getAttr "b" [ ]
builtins.getAttr "b" [ 1 ]
builtins.getAttr "b" { }
builtins.getAttr "b" { a = 1; }
builtins.getAttr "b" (x: x)
builtins.getAttr "b" toString
builtins.getAttr "b" (builtins.add 1)
builtins.getAttr "b" { outPath = "/o"; }
builtins.getAttr "b" { __toString = s: "t"; }
builtins.getAttr "b" { __functor = s: x: x; }
builtins.getAttr "b" (throw "T")
builtins.getAttr 1 null
builtins.getAttr 1 true
builtins.getAttr 1 1
builtins.getAttr 1 1.5
builtins.getAttr 1 "a"
builtins.getAttr 1 ./file
builtins.getAttr 1 [ ]
builtins.getAttr 1 [ 1 ]
builtins.getAttr 1 { }
builtins.getAttr 1 { a = 1; }
builtins.getAttr 1 (x: x)
builtins.getAttr 1 toString
builtins.getAttr 1 (builtins.add 1)
builtins.getAttr 1 { outPath = "/o"; }
builtins.getAttr 1 { __toString = s: "t"; }
builtins.getAttr 1 { __functor = s: x: x; }
builtins.getAttr 1 (throw "T")
builtins.hasAttr "a" null
builtins.hasAttr "a" true
builtins.hasAttr "a" 1
builtins.hasAttr "a" 1.5
builtins.hasAttr "a" "a"
builtins.hasAttr "a" ./file
builtins.hasAttr "a" [ ]
builtins.hasAttr "a" [ 1 ]
builtins.hasAttr "a" { }
builtins.hasAttr "a" { a = 1; }
builtins.hasAttr "a" (x: x)
builtins.hasAttr "a" toString
builtins.hasAttr "a" (builtins.add 1)
builtins.hasAttr "a" { outPath = "/o"; }
builtins.hasAttr "a" { __toString = s: "t"; }
builtins.hasAttr "a" { __functor = s: x: x; }
builtins.hasAttr "a" (throw "T")
builtins.hasAttr 1 null
builtins.hasAttr 1 true
builtins.hasAttr 1 1
builtins.hasAttr 1 1.5
builtins.hasAttr 1 "a"
builtins.hasAttr 1 ./file
builtins.hasAttr 1 [ ]
builtins.hasAttr 1 [ 1 ]
builtins.hasAttr 1 { }
builtins.hasAttr 1 { a = 1; }
builtins.hasAttr 1 (x: x)
builtins.hasAttr 1 toString
builtins.hasAttr 1 (builtins.add 1)
builtins.hasAttr 1 { outPath = "/o"; }
builtins.hasAttr 1 { __toString = s: "t"; }
builtins.hasAttr 1 { __functor = s: x: x; }
builtins.hasAttr 1 (throw "T")
builtins.intersectAttrs { a = 2; } null
builtins.intersectAttrs { a = 2; } true
builtins.intersectAttrs { a = 2; } 1
builtins.intersectAttrs { a = 2; } 1.5
builtins.intersectAttrs { a = 2; } "a"
builtins.intersectAttrs { a = 2; } ./file
builtins.intersectAttrs { a = 2; } [ ]
builtins.intersectAttrs { a = 2; } [ 1 ]
builtins.intersectAttrs { a = 2; } { }
builtins.intersectAttrs { a = 2; } { a = 1; }
builtins.intersectAttrs { a = 2; } (x: x)
builtins.intersectAttrs { a = 2; } toString
builtins.intersectAttrs { a = 2; } (builtins.add 1)
builtins.intersectAttrs { a = 2; } { outPath = "/o"; }
builtins.intersectAttrs { a = 2; } { __toString = s: "t"; }
builtins.intersectAttrs { a = 2; } { __functor = s: x: x; }
builtins.intersectAttrs { a = 2; } (throw "T")
builtins.intersectAttrs 1 null
builtins.intersectAttrs 1 true
builtins.intersectAttrs 1 1
builtins.intersectAttrs 1 1.5
builtins.intersectAttrs 1 "a"
builtins.intersectAttrs 1 ./file
builtins.intersectAttrs 1 [ ]
builtins.intersectAttrs 1 [ 1 ]
builtins.intersectAttrs 1 { }
builtins.intersectAttrs 1 { a = 1; }
builtins.intersectAttrs 1 (x: x)
builtins.intersectAttrs 1 toString
builtins.intersectAttrs 1 (builtins.add 1)
builtins.intersectAttrs 1 { outPath = "/o"; }
builtins.intersectAttrs 1 { __toString = s: "t"; }
builtins.intersectAttrs 1 { __functor = s: x: x; }
builtins.intersectAttrs 1 (throw "T")
builtins.removeAttrs { a = 1; b = 2; } null
builtins.removeAttrs { a = 1; b = 2; } true
builtins.removeAttrs { a = 1; b = 2; } 1
builtins.removeAttrs { a = 1; b = 2; } 1.5
builtins.removeAttrs { a = 1; b = 2; } "a"
builtins.removeAttrs { a = 1; b = 2; } ./file
builtins.removeAttrs { a = 1; b = 2; } [ ]
builtins.removeAttrs { a = 1; b = 2; } [ 1 ]
builtins.removeAttrs { a = 1; b = 2; } { }
builtins.removeAttrs { a = 1; b = 2; } { a = 1; }
builtins.removeAttrs { a = 1; b = 2; } (x: x)
builtins.removeAttrs { a = 1; b = 2; } toString
builtins.removeAttrs { a = 1; b = 2; } (builtins.add 1)
builtins.removeAttrs { a = 1; b = 2; } { outPath = "/o"; }
builtins.removeAttrs { a = 1; b = 2; } { __toString = s: "t"; }
builtins.removeAttrs { a = 1; b = 2; } { __functor = s: x: x; }
builtins.removeAttrs { a = 1; b = 2; } (throw "T")
builtins.removeAttrs 1 null
builtins.removeAttrs 1 true
builtins.removeAttrs 1 1
builtins.removeAttrs 1 1.5
builtins.removeAttrs 1 "a"
builtins.removeAttrs 1 ./file
builtins.removeAttrs 1 [ ]
builtins.removeAttrs 1 [ 1 ]
builtins.removeAttrs 1 { }
builtins.removeAttrs 1 { a = 1; }
builtins.removeAttrs 1 (x: x)
builtins.removeAttrs 1 toString
builtins.removeAttrs 1 (builtins.add 1)
builtins.removeAttrs 1 { outPath = "/o"; }
builtins.removeAttrs 1 { __toString = s: "t"; }
builtins.removeAttrs 1 { __functor = s: x: x; }
builtins.removeAttrs 1 (throw "T")
builtins.mapAttrs (n: v: n) null
builtins.mapAttrs (n: v: n) true
builtins.mapAttrs (n: v: n) 1
builtins.mapAttrs (n: v: n) 1.5
builtins.mapAttrs (n: v: n) "a"
builtins.mapAttrs (n: v: n) ./file
builtins.mapAttrs (n: v: n) [ ]
builtins.mapAttrs (n: v: n) [ 1 ]
builtins.mapAttrs (n: v: n) { }
builtins.mapAttrs (n: v: n) { a = 1; }
builtins.mapAttrs (n: v: n) (x: x)
builtins.mapAttrs (n: v: n) toString
builtins.mapAttrs (n: v: n) (builtins.add 1)
builtins.mapAttrs (n: v: n) { outPath = "/o"; }
builtins.mapAttrs (n: v: n) { __toString = s: "t"; }
builtins.mapAttrs (n: v: n) { __functor = s: x: x; }
builtins.mapAttrs (n: v: n) (throw "T")
builtins.mapAttrs 1 null
builtins.mapAttrs 1 true
builtins.mapAttrs 1 1
builtins.mapAttrs 1 1.5
builtins.mapAttrs 1 "a"
builtins.mapAttrs 1 ./file
builtins.mapAttrs 1 [ ]
builtins.mapAttrs 1 [ 1 ]
builtins.mapAttrs 1 { }
builtins.mapAttrs 1 { a = 1; }
builtins.mapAttrs 1 (x: x)
builtins.mapAttrs 1 toString
builtins.mapAttrs 1 (builtins.add 1)
builtins.mapAttrs 1 { outPath = "/o"; }
builtins.mapAttrs 1 { __toString = s: "t"; }
builtins.mapAttrs 1 { __functor = s: x: x; }
builtins.mapAttrs 1 (throw "T")
builtins.zipAttrsWith (n: v: v) null
builtins.zipAttrsWith (n: v: v) true
builtins.zipAttrsWith (n: v: v) 1
builtins.zipAttrsWith (n: v: v) 1.5
builtins.zipAttrsWith (n: v: v) "a"
builtins.zipAttrsWith (n: v: v) ./file
builtins.zipAttrsWith (n: v: v) [ ]
builtins.zipAttrsWith (n: v: v) [ 1 ]
builtins.zipAttrsWith (n: v: v) { }
builtins.zipAttrsWith (n: v: v) { a = 1; }
builtins.zipAttrsWith (n: v: v) (x: x)
builtins.zipAttrsWith (n: v: v) toString
builtins.zipAttrsWith (n: v: v) (builtins.add 1)
builtins.zipAttrsWith (n: v: v) { outPath = "/o"; }
builtins.zipAttrsWith (n: v: v) { __toString = s: "t"; }
builtins.zipAttrsWith (n: v: v) { __functor = s: x: x; }
builtins.zipAttrsWith (n: v: v) (throw "T")
builtins.zipAttrsWith 1 null
builtins.zipAttrsWith 1 true
builtins.zipAttrsWith 1 1
builtins.zipAttrsWith 1 1.5
builtins.zipAttrsWith 1 "a"
builtins.zipAttrsWith 1 ./file
builtins.zipAttrsWith 1 [ ]
builtins.zipAttrsWith 1 [ 1 ]
builtins.zipAttrsWith 1 { }
builtins.zipAttrsWith 1 { a = 1; }
builtins.zipAttrsWith 1 (x: x)
builtins.zipAttrsWith 1 toString
builtins.zipAttrsWith 1 (builtins.add 1)
builtins.zipAttrsWith 1 { outPath = "/o"; }
builtins.zipAttrsWith 1 { __toString = s: "t"; }
builtins.zipAttrsWith 1 { __functor = s: x: x; }
builtins.zipAttrsWith 1 (throw "T")
builtins.concatStringsSep "," null
builtins.concatStringsSep "," true
builtins.concatStringsSep "," 1
builtins.concatStringsSep "," 1.5
builtins.concatStringsSep "," "a"
builtins.concatStringsSep "," ./file
builtins.concatStringsSep "," [ ]
builtins.concatStringsSep "," [ 1 ]
builtins.concatStringsSep "," { }
builtins.concatStringsSep "," { a = 1; }
builtins.concatStringsSep "," (x: x)
builtins.concatStringsSep "," toString
builtins.concatStringsSep "," (builtins.add 1)
builtins.concatStringsSep "," { outPath = "/o"; }
builtins.concatStringsSep "," { __toString = s: "t"; }
builtins.concatStringsSep "," { __functor = s: x: x; }
builtins.concatStringsSep "," (throw "T")
builtins.concatStringsSep 1 null
builtins.concatStringsSep 1 true
builtins.concatStringsSep 1 1
builtins.concatStringsSep 1 1.5
builtins.concatStringsSep 1 "a"
builtins.concatStringsSep 1 ./file
builtins.concatStringsSep 1 [ ]
builtins.concatStringsSep 1 [ 1 ]
builtins.concatStringsSep 1 { }
builtins.concatStringsSep 1 { a = 1; }
builtins.concatStringsSep 1 (x: x)
builtins.concatStringsSep 1 toString
builtins.concatStringsSep 1 (builtins.add 1)
builtins.concatStringsSep 1 { outPath = "/o"; }
builtins.concatStringsSep 1 { __toString = s: "t"; }
builtins.concatStringsSep 1 { __functor = s: x: x; }
builtins.concatStringsSep 1 (throw "T")
builtins.concatStringsSep ./file null
builtins.concatStringsSep ./file true
builtins.concatStringsSep ./file 1
builtins.concatStringsSep ./file 1.5
builtins.concatStringsSep ./file "a"
builtins.concatStringsSep ./file ./file
builtins.concatStringsSep ./file [ ]
builtins.concatStringsSep ./file [ 1 ]
builtins.concatStringsSep ./file { }
builtins.concatStringsSep ./file { a = 1; }
builtins.concatStringsSep ./file (x: x)
builtins.concatStringsSep ./file toString
builtins.concatStringsSep ./file (builtins.add 1)
builtins.concatStringsSep ./file { outPath = "/o"; }
builtins.concatStringsSep ./file { __toString = s: "t"; }
builtins.concatStringsSep ./file { __functor = s: x: x; }
builtins.concatStringsSep ./file (throw "T")
builtins.compareVersions "1.0" null
builtins.compareVersions "1.0" true
builtins.compareVersions "1.0" 1
builtins.compareVersions "1.0" 1.5
builtins.compareVersions "1.0" "a"
builtins.compareVersions "1.0" ./file
builtins.compareVersions "1.0" [ ]
builtins.compareVersions "1.0" [ 1 ]
builtins.compareVersions "1.0" { }
builtins.compareVersions "1.0" { a = 1; }
builtins.compareVersions "1.0" (x: x)
builtins.compareVersions "1.0" toString
builtins.compareVersions "1.0" (builtins.add 1)
builtins.compareVersions "1.0" { outPath = "/o"; }
builtins.compareVersions "1.0" { __toString = s: "t"; }
builtins.compareVersions "1.0" { __functor = s: x: x; }
builtins.compareVersions "1.0" (throw "T")
builtins.compareVersions 1 null
builtins.compareVersions 1 true
builtins.compareVersions 1 1
builtins.compareVersions 1 1.5
builtins.compareVersions 1 "a"
builtins.compareVersions 1 ./file
builtins.compareVersions 1 [ ]
builtins.compareVersions 1 [ 1 ]
builtins.compareVersions 1 { }
builtins.compareVersions 1 { a = 1; }
builtins.compareVersions 1 (x: x)
builtins.compareVersions 1 toString
builtins.compareVersions 1 (builtins.add 1)
builtins.compareVersions 1 { outPath = "/o"; }
builtins.compareVersions 1 { __toString = s: "t"; }
builtins.compareVersions 1 { __functor = s: x: x; }
builtins.compareVersions 1 (throw "T")
builtins.match "a" null
builtins.match "a" true
builtins.match "a" 1
builtins.match "a" 1.5
builtins.match "a" "a"
builtins.match "a" ./file
builtins.match "a" [ ]
builtins.match "a" [ 1 ]
builtins.match "a" { }
builtins.match "a" { a = 1; }
builtins.match "a" (x: x)
builtins.match "a" toString
builtins.match "a" (builtins.add 1)
builtins.match "a" { outPath = "/o"; }
builtins.match "a" { __toString = s: "t"; }
builtins.match "a" { __functor = s: x: x; }
builtins.match "a" (throw "T")
builtins.match 1 null
builtins.match 1 true
builtins.match 1 1
builtins.match 1 1.5
builtins.match 1 "a"
builtins.match 1 ./file
builtins.match 1 [ ]
builtins.match 1 [ 1 ]
builtins.match 1 { }
builtins.match 1 { a = 1; }
builtins.match 1 (x: x)
builtins.match 1 toString
builtins.match 1 (builtins.add 1)
builtins.match 1 { outPath = "/o"; }
builtins.match 1 { __toString = s: "t"; }
builtins.match 1 { __functor = s: x: x; }
builtins.match 1 (throw "T")
builtins.match "(" null
builtins.match "(" true
builtins.match "(" 1
builtins.match "(" 1.5
builtins.match "(" "a"
builtins.match "(" ./file
builtins.match "(" [ ]
builtins.match "(" [ 1 ]
builtins.match "(" { }
builtins.match "(" { a = 1; }
builtins.match "(" (x: x)
builtins.match "(" toString
builtins.match "(" (builtins.add 1)
builtins.match "(" { outPath = "/o"; }
builtins.match "(" { __toString = s: "t"; }
builtins.match "(" { __functor = s: x: x; }
builtins.match "(" (throw "T")
builtins.split "a" null
builtins.split "a" true
builtins.split "a" 1
builtins.split "a" 1.5
builtins.split "a" "a"
builtins.split "a" ./file
builtins.split "a" [ ]
builtins.split "a" [ 1 ]
builtins.split "a" { }
builtins.split "a" { a = 1; }
builtins.split "a" (x: x)
builtins.split "a" toString
builtins.split "a" (builtins.add 1)
builtins.split "a" { outPath = "/o"; }
builtins.split "a" { __toString = s: "t"; }
builtins.split "a" { __functor = s: x: x; }
builtins.split "a" (throw "T")
builtins.split 1 null
builtins.split 1 true
builtins.split 1 1
builtins.split 1 1.5
builtins.split 1 "a"
builtins.split 1 ./file
builtins.split 1 [ ]
builtins.split 1 [ 1 ]
builtins.split 1 { }
builtins.split 1 { a = 1; }
builtins.split 1 (x: x)
builtins.split 1 toString
builtins.split 1 (builtins.add 1)
builtins.split 1 { outPath = "/o"; }
builtins.split 1 { __toString = s: "t"; }
builtins.split 1 { __functor = s: x: x; }
builtins.split 1 (throw "T")
builtins.split "(" null
builtins.split "(" true
builtins.split "(" 1
builtins.split "(" 1.5
builtins.split "(" "a"
builtins.split "(" ./file
builtins.split "(" [ ]
builtins.split "(" [ 1 ]
builtins.split "(" { }
builtins.split "(" { a = 1; }
builtins.split "(" (x: x)
builtins.split "(" toString
builtins.split "(" (builtins.add 1)
builtins.split "(" { outPath = "/o"; }
builtins.split "(" { __toString = s: "t"; }
builtins.split "(" { __functor = s: x: x; }
builtins.split "(" (throw "T")
builtins.hashString "sha256" null
builtins.hashString "sha256" true
builtins.hashString "sha256" 1
builtins.hashString "sha256" 1.5
builtins.hashString "sha256" "a"
builtins.hashString "sha256" ./file
builtins.hashString "sha256" [ ]
builtins.hashString "sha256" [ 1 ]
builtins.hashString "sha256" { }
builtins.hashString "sha256" { a = 1; }
builtins.hashString "sha256" (x: x)
builtins.hashString "sha256" toString
builtins.hashString "sha256" (builtins.add 1)
builtins.hashString "sha256" { outPath = "/o"; }
builtins.hashString "sha256" { __toString = s: "t"; }
builtins.hashString "sha256" { __functor = s: x: x; }
builtins.hashString "sha256" (throw "T")
builtins.hashString "nope" null
builtins.hashString "nope" true
builtins.hashString "nope" 1
builtins.hashString "nope" 1.5
builtins.hashString "nope" "a"
builtins.hashString "nope" ./file
builtins.hashString "nope" [ ]
builtins.hashString "nope" [ 1 ]
builtins.hashString "nope" { }
builtins.hashString "nope" { a = 1; }
builtins.hashString "nope" (x: x)
builtins.hashString "nope" toString
builtins.hashString "nope" (builtins.add 1)
builtins.hashString "nope" { outPath = "/o"; }
builtins.hashString "nope" { __toString = s: "t"; }
builtins.hashString "nope" { __functor = s: x: x; }
builtins.hashString "nope" (throw "T")
builtins.hashString 1 null
builtins.hashString 1 true
builtins.hashString 1 1
builtins.hashString 1 1.5
builtins.hashString 1 "a"
builtins.hashString 1 ./file
builtins.hashString 1 [ ]
builtins.hashString 1 [ 1 ]
builtins.hashString 1 { }
builtins.hashString 1 { a = 1; }
builtins.hashString 1 (x: x)
builtins.hashString 1 toString
builtins.hashString 1 (builtins.add 1)
builtins.hashString 1 { outPath = "/o"; }
builtins.hashString 1 { __toString = s: "t"; }
builtins.hashString 1 { __functor = s: x: x; }
builtins.hashString 1 (throw "T")
builtins.seq 1 null
builtins.seq 1 true
builtins.seq 1 1
builtins.seq 1 1.5
builtins.seq 1 "a"
builtins.seq 1 ./file
builtins.seq 1 [ ]
builtins.seq 1 [ 1 ]
builtins.seq 1 { }
builtins.seq 1 { a = 1; }
builtins.seq 1 (x: x)
builtins.seq 1 toString
builtins.seq 1 (builtins.add 1)
builtins.seq 1 { outPath = "/o"; }
builtins.seq 1 { __toString = s: "t"; }
builtins.seq 1 { __functor = s: x: x; }
builtins.seq 1 (throw "T")
builtins.seq (throw "s") null
builtins.seq (throw "s") true
builtins.seq (throw "s") 1
builtins.seq (throw "s") 1.5
builtins.seq (throw "s") "a"
builtins.seq (throw "s") ./file
builtins.seq (throw "s") [ ]
builtins.seq (throw "s") [ 1 ]
builtins.seq (throw "s") { }
builtins.seq (throw "s") { a = 1; }
builtins.seq (throw "s") (x: x)
builtins.seq (throw "s") toString
builtins.seq (throw "s") (builtins.add 1)
builtins.seq (throw "s") { outPath = "/o"; }
builtins.seq (throw "s") { __toString = s: "t"; }
builtins.seq (throw "s") { __functor = s: x: x; }
builtins.seq (throw "s") (throw "T")
builtins.deepSeq [ (throw "s") ] null
builtins.deepSeq [ (throw "s") ] true
builtins.deepSeq [ (throw "s") ] 1
builtins.deepSeq [ (throw "s") ] 1.5
builtins.deepSeq [ (throw "s") ] "a"
builtins.deepSeq [ (throw "s") ] ./file
builtins.deepSeq [ (throw "s") ] [ ]
builtins.deepSeq [ (throw "s") ] [ 1 ]
builtins.deepSeq [ (throw "s") ] { }
builtins.deepSeq [ (throw "s") ] { a = 1; }
builtins.deepSeq [ (throw "s") ] (x: x)
builtins.deepSeq [ (throw "s") ] toString
builtins.deepSeq [ (throw "s") ] (builtins.add 1)
builtins.deepSeq [ (throw "s") ] { outPath = "/o"; }
builtins.deepSeq [ (throw "s") ] { __toString = s: "t"; }
builtins.deepSeq [ (throw "s") ] { __functor = s: x: x; }
builtins.deepSeq [ (throw "s") ] (throw "T")
builtins.addErrorContext "c" null
builtins.addErrorContext "c" true
builtins.addErrorContext "c" 1
builtins.addErrorContext "c" 1.5
builtins.addErrorContext "c" "a"
builtins.addErrorContext "c" ./file
builtins.addErrorContext "c" [ ]
builtins.addErrorContext "c" [ 1 ]
builtins.addErrorContext "c" { }
builtins.addErrorContext "c" { a = 1; }
builtins.addErrorContext "c" (x: x)
builtins.addErrorContext "c" toString
builtins.addErrorContext "c" (builtins.add 1)
builtins.addErrorContext "c" { outPath = "/o"; }
builtins.addErrorContext "c" { __toString = s: "t"; }
builtins.addErrorContext "c" { __functor = s: x: x; }
builtins.addErrorContext "c" (throw "T")
builtins.addErrorContext 1 null
builtins.addErrorContext 1 true
builtins.addErrorContext 1 1
builtins.addErrorContext 1 1.5
builtins.addErrorContext 1 "a"
builtins.addErrorContext 1 ./file
builtins.addErrorContext 1 [ ]
builtins.addErrorContext 1 [ 1 ]
builtins.addErrorContext 1 { }
builtins.addErrorContext 1 { a = 1; }
builtins.addErrorContext 1 (x: x)
builtins.addErrorContext 1 toString
builtins.addErrorContext 1 (builtins.add 1)
builtins.addErrorContext 1 { outPath = "/o"; }
builtins.addErrorContext 1 { __toString = s: "t"; }
builtins.addErrorContext 1 { __functor = s: x: x; }
builtins.addErrorContext 1 (throw "T")
builtins.addErrorContext { } null
builtins.addErrorContext { } true
builtins.addErrorContext { } 1
builtins.addErrorContext { } 1.5
builtins.addErrorContext { } "a"
builtins.addErrorContext { } ./file
builtins.addErrorContext { } [ ]
builtins.addErrorContext { } [ 1 ]
builtins.addErrorContext { } { }
builtins.addErrorContext { } { a = 1; }
builtins.addErrorContext { } (x: x)
builtins.addErrorContext { } toString
builtins.addErrorContext { } (builtins.add 1)
builtins.addErrorContext { } { outPath = "/o"; }
builtins.addErrorContext { } { __toString = s: "t"; }
builtins.addErrorContext { } { __functor = s: x: x; }
builtins.addErrorContext { } (throw "T")
builtins.appendContext "s" null
builtins.appendContext "s" true
builtins.appendContext "s" 1
builtins.appendContext "s" 1.5
builtins.appendContext "s" "a"
builtins.appendContext "s" ./file
builtins.appendContext "s" [ ]
builtins.appendContext "s" [ 1 ]
builtins.appendContext "s" { }
builtins.appendContext "s" { a = 1; }
builtins.appendContext "s" (x: x)
builtins.appendContext "s" toString
builtins.appendContext "s" (builtins.add 1)
builtins.appendContext "s" { outPath = "/o"; }
builtins.appendContext "s" { __toString = s: "t"; }
builtins.appendContext "s" { __functor = s: x: x; }
builtins.appendContext "s" (throw "T")
builtins.appendContext 1 null
builtins.appendContext 1 true
builtins.appendContext 1 1
builtins.appendContext 1 1.5
builtins.appendContext 1 "a"
builtins.appendContext 1 ./file
builtins.appendContext 1 [ ]
builtins.appendContext 1 [ 1 ]
builtins.appendContext 1 { }
builtins.appendContext 1 { a = 1; }
builtins.appendContext 1 (x: x)
builtins.appendContext 1 toString
builtins.appendContext 1 (builtins.add 1)
builtins.appendContext 1 { outPath = "/o"; }
builtins.appendContext 1 { __toString = s: "t"; }
builtins.appendContext 1 { __functor = s: x: x; }
builtins.appendContext 1 (throw "T")
builtins.scopedImport { } null
builtins.scopedImport { } true
builtins.scopedImport { } 1
builtins.scopedImport { } 1.5
builtins.scopedImport { } "a"
builtins.scopedImport { } ./file
builtins.scopedImport { } [ ]
builtins.scopedImport { } [ 1 ]
builtins.scopedImport { } { }
builtins.scopedImport { } { a = 1; }
builtins.scopedImport { } (x: x)
builtins.scopedImport { } toString
builtins.scopedImport { } (builtins.add 1)
builtins.scopedImport { } { outPath = "/o"; }
builtins.scopedImport { } { __toString = s: "t"; }
builtins.scopedImport { } { __functor = s: x: x; }
builtins.scopedImport { } (throw "T")
builtins.scopedImport 1 null
builtins.scopedImport 1 true
builtins.scopedImport 1 1
builtins.scopedImport 1 1.5
builtins.scopedImport 1 "a"
builtins.scopedImport 1 ./file
builtins.scopedImport 1 [ ]
builtins.scopedImport 1 [ 1 ]
builtins.scopedImport 1 { }
builtins.scopedImport 1 { a = 1; }
builtins.scopedImport 1 (x: x)
builtins.scopedImport 1 toString
builtins.scopedImport 1 (builtins.add 1)
builtins.scopedImport 1 { outPath = "/o"; }
builtins.scopedImport 1 { __toString = s: "t"; }
builtins.scopedImport 1 { __functor = s: x: x; }
builtins.scopedImport 1 (throw "T")
builtins.findFile [ ] null
builtins.findFile [ ] true
builtins.findFile [ ] 1
builtins.findFile [ ] 1.5
builtins.findFile [ ] "a"
builtins.findFile [ ] ./file
builtins.findFile [ ] [ ]
builtins.findFile [ ] [ 1 ]
builtins.findFile [ ] { }
builtins.findFile [ ] { a = 1; }
builtins.findFile [ ] (x: x)
builtins.findFile [ ] toString
builtins.findFile [ ] (builtins.add 1)
builtins.findFile [ ] { outPath = "/o"; }
builtins.findFile [ ] { __toString = s: "t"; }
builtins.findFile [ ] { __functor = s: x: x; }
builtins.findFile [ ] (throw "T")
builtins.findFile 1 null
builtins.findFile 1 true
builtins.findFile 1 1
builtins.findFile 1 1.5
builtins.findFile 1 "a"
builtins.findFile 1 ./file
builtins.findFile 1 [ ]
builtins.findFile 1 [ 1 ]
builtins.findFile 1 { }
builtins.findFile 1 { a = 1; }
builtins.findFile 1 (x: x)
builtins.findFile 1 toString
builtins.findFile 1 (builtins.add 1)
builtins.findFile 1 { outPath = "/o"; }
builtins.findFile 1 { __toString = s: "t"; }
builtins.findFile 1 { __functor = s: x: x; }
builtins.findFile 1 (throw "T")
builtins.findFile [ { path = "/"; } ] null
builtins.findFile [ { path = "/"; } ] true
builtins.findFile [ { path = "/"; } ] 1
builtins.findFile [ { path = "/"; } ] 1.5
builtins.findFile [ { path = "/"; } ] "a"
builtins.findFile [ { path = "/"; } ] ./file
builtins.findFile [ { path = "/"; } ] [ ]
builtins.findFile [ { path = "/"; } ] [ 1 ]
builtins.findFile [ { path = "/"; } ] { }
builtins.findFile [ { path = "/"; } ] { a = 1; }
builtins.findFile [ { path = "/"; } ] (x: x)
builtins.findFile [ { path = "/"; } ] toString
builtins.findFile [ { path = "/"; } ] (builtins.add 1)
builtins.findFile [ { path = "/"; } ] { outPath = "/o"; }
builtins.findFile [ { path = "/"; } ] { __toString = s: "t"; }
builtins.findFile [ { path = "/"; } ] { __functor = s: x: x; }
builtins.findFile [ { path = "/"; } ] (throw "T")
builtins.findFile [ { } ] null
builtins.findFile [ { } ] true
builtins.findFile [ { } ] 1
builtins.findFile [ { } ] 1.5
builtins.findFile [ { } ] "a"
builtins.findFile [ { } ] ./file
builtins.findFile [ { } ] [ ]
builtins.findFile [ { } ] [ 1 ]
builtins.findFile [ { } ] { }
builtins.findFile [ { } ] { a = 1; }
builtins.findFile [ { } ] (x: x)
builtins.findFile [ { } ] toString
builtins.findFile [ { } ] (builtins.add 1)
builtins.findFile [ { } ] { outPath = "/o"; }
builtins.findFile [ { } ] { __toString = s: "t"; }
builtins.findFile [ { } ] { __functor = s: x: x; }
builtins.findFile [ { } ] (throw "T")
builtins.toFile "n" null
builtins.toFile "n" true
builtins.toFile "n" 1
builtins.toFile "n" 1.5
builtins.toFile "n" "a"
builtins.toFile "n" ./file
builtins.toFile "n" [ ]
builtins.toFile "n" [ 1 ]
builtins.toFile "n" { }
builtins.toFile "n" { a = 1; }
builtins.toFile "n" (x: x)
builtins.toFile "n" toString
builtins.toFile "n" (builtins.add 1)
builtins.toFile "n" { outPath = "/o"; }
builtins.toFile "n" { __toString = s: "t"; }
builtins.toFile "n" { __functor = s: x: x; }
builtins.toFile "n" (throw "T")
builtins.toFile 1 null
builtins.toFile 1 true
builtins.toFile 1 1
builtins.toFile 1 1.5
builtins.toFile 1 "a"
builtins.toFile 1 ./file
builtins.toFile 1 [ ]
builtins.toFile 1 [ 1 ]
builtins.toFile 1 { }
builtins.toFile 1 { a = 1; }
builtins.toFile 1 (x: x)
builtins.toFile 1 toString
builtins.toFile 1 (builtins.add 1)
builtins.toFile 1 { outPath = "/o"; }
builtins.toFile 1 { __toString = s: "t"; }
builtins.toFile 1 { __functor = s: x: x; }
builtins.toFile 1 (throw "T")
builtins.toFile "a/b" null
builtins.toFile "a/b" true
builtins.toFile "a/b" 1
builtins.toFile "a/b" 1.5
builtins.toFile "a/b" "a"
builtins.toFile "a/b" ./file
builtins.toFile "a/b" [ ]
builtins.toFile "a/b" [ 1 ]
builtins.toFile "a/b" { }
builtins.toFile "a/b" { a = 1; }
builtins.toFile "a/b" (x: x)
builtins.toFile "a/b" toString
builtins.toFile "a/b" (builtins.add 1)
builtins.toFile "a/b" { outPath = "/o"; }
builtins.toFile "a/b" { __toString = s: "t"; }
builtins.toFile "a/b" { __functor = s: x: x; }
builtins.toFile "a/b" (throw "T")
builtins.toFile "" null
builtins.toFile "" true
builtins.toFile "" 1
builtins.toFile "" 1.5
builtins.toFile "" "a"
builtins.toFile "" ./file
builtins.toFile "" [ ]
builtins.toFile "" [ 1 ]
builtins.toFile "" { }
builtins.toFile "" { a = 1; }
builtins.toFile "" (x: x)
builtins.toFile "" toString
builtins.toFile "" (builtins.add 1)
builtins.toFile "" { outPath = "/o"; }
builtins.toFile "" { __toString = s: "t"; }
builtins.toFile "" { __functor = s: x: x; }
builtins.toFile "" (throw "T")
builtins.toFile ".." null
builtins.toFile ".." true
builtins.toFile ".." 1
builtins.toFile ".." 1.5
builtins.toFile ".." "a"
builtins.toFile ".." ./file
builtins.toFile ".." [ ]
builtins.toFile ".." [ 1 ]
builtins.toFile ".." { }
builtins.toFile ".." { a = 1; }
builtins.toFile ".." (x: x)
builtins.toFile ".." toString
builtins.toFile ".." (builtins.add 1)
builtins.toFile ".." { outPath = "/o"; }
builtins.toFile ".." { __toString = s: "t"; }
builtins.toFile ".." { __functor = s: x: x; }
builtins.toFile ".." (throw "T")
builtins.toFile "a b" null
builtins.toFile "a b" true
builtins.toFile "a b" 1
builtins.toFile "a b" 1.5
builtins.toFile "a b" "a"
builtins.toFile "a b" ./file
builtins.toFile "a b" [ ]
builtins.toFile "a b" [ 1 ]
builtins.toFile "a b" { }
builtins.toFile "a b" { a = 1; }
builtins.toFile "a b" (x: x)
builtins.toFile "a b" toString
builtins.toFile "a b" (builtins.add 1)
builtins.toFile "a b" { outPath = "/o"; }
builtins.toFile "a b" { __toString = s: "t"; }
builtins.toFile "a b" { __functor = s: x: x; }
builtins.toFile "a b" (throw "T")
builtins.filterSource (p: t: true) null
builtins.filterSource (p: t: true) true
builtins.filterSource (p: t: true) 1
builtins.filterSource (p: t: true) 1.5
builtins.filterSource (p: t: true) "a"
builtins.filterSource (p: t: true) [ ]
builtins.filterSource (p: t: true) [ 1 ]
builtins.filterSource (p: t: true) { }
builtins.filterSource (p: t: true) { a = 1; }
builtins.filterSource (p: t: true) (x: x)
builtins.filterSource (p: t: true) toString
builtins.filterSource (p: t: true) (builtins.add 1)
builtins.filterSource (p: t: true) { outPath = "/o"; }
builtins.filterSource (p: t: true) { __toString = s: "t"; }
builtins.filterSource (p: t: true) { __functor = s: x: x; }
builtins.filterSource (p: t: true) (throw "T")
builtins.filterSource 1 null
builtins.filterSource 1 true
builtins.filterSource 1 1
builtins.filterSource 1 1.5
builtins.filterSource 1 "a"
builtins.filterSource 1 [ ]
builtins.filterSource 1 [ 1 ]
builtins.filterSource 1 { }
builtins.filterSource 1 { a = 1; }
builtins.filterSource 1 (x: x)
builtins.filterSource 1 toString
builtins.filterSource 1 (builtins.add 1)
builtins.filterSource 1 { outPath = "/o"; }
builtins.filterSource 1 { __toString = s: "t"; }
builtins.filterSource 1 { __functor = s: x: x; }
builtins.filterSource 1 (throw "T")
builtins.hashFile "sha256" null
builtins.hashFile "sha256" true
builtins.hashFile "sha256" 1
builtins.hashFile "sha256" 1.5
builtins.hashFile "sha256" "a"
builtins.hashFile "sha256" ./file
builtins.hashFile "sha256" [ ]
builtins.hashFile "sha256" [ 1 ]
builtins.hashFile "sha256" { }
builtins.hashFile "sha256" { a = 1; }
builtins.hashFile "sha256" (x: x)
builtins.hashFile "sha256" toString
builtins.hashFile "sha256" (builtins.add 1)
builtins.hashFile "sha256" { outPath = "/o"; }
builtins.hashFile "sha256" { __toString = s: "t"; }
builtins.hashFile "sha256" { __functor = s: x: x; }
builtins.hashFile "sha256" (throw "T")
builtins.hashFile "nope" null
builtins.hashFile "nope" true
builtins.hashFile "nope" 1
builtins.hashFile "nope" 1.5
builtins.hashFile "nope" "a"
builtins.hashFile "nope" ./file
builtins.hashFile "nope" [ ]
builtins.hashFile "nope" [ 1 ]
builtins.hashFile "nope" { }
builtins.hashFile "nope" { a = 1; }
builtins.hashFile "nope" (x: x)
builtins.hashFile "nope" toString
builtins.hashFile "nope" (builtins.add 1)
builtins.hashFile "nope" { outPath = "/o"; }
builtins.hashFile "nope" { __toString = s: "t"; }
builtins.hashFile "nope" { __functor = s: x: x; }
builtins.hashFile "nope" (throw "T")
builtins.hashFile 1 null
builtins.hashFile 1 true
builtins.hashFile 1 1
builtins.hashFile 1 1.5
builtins.hashFile 1 "a"
builtins.hashFile 1 ./file
builtins.hashFile 1 [ ]
builtins.hashFile 1 [ 1 ]
builtins.hashFile 1 { }
builtins.hashFile 1 { a = 1; }
builtins.hashFile 1 (x: x)
builtins.hashFile 1 toString
builtins.hashFile 1 (builtins.add 1)
builtins.hashFile 1 { outPath = "/o"; }
builtins.hashFile 1 { __toString = s: "t"; }
builtins.hashFile 1 { __functor = s: x: x; }
builtins.hashFile 1 (throw "T")
