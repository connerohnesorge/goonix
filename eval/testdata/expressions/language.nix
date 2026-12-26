# Scopes, laziness, functions, sets and the finer points of the built-in functions.
rec { a = b; b = 1; c = { inherit a; }; }
let a = 1; b = a; in { inherit a b; }
let x = 1; in { x = x; y = rec { x = 2; z = x; }; }
with { a = 1; }; with { a = 2; }; a
let a = 0; in with { a = 1; }; a
with { b = 1; }; a
with throw "w"; 1
with { a = throw "a"; }; 1
rec { a = a; }.a
let x = x; in x
let x = y; y = x; in x
rec { x = { y = x.y; }; }.x.y
(rec { a = 1; __overrides = { a = 2; b = 3; }; })
(rec { a = b; b = 1; __overrides = { b = 3; }; }).a
(rec { __overrides = 1; })
{ __overrides = { a = 1; }; }
{ a.b = 1; a.c = 2; }
{ a = { b = 1; }; a.c = 2; }
{ ${null} = 1; b = 2; }
{ ${"a" + "b"} = 1; }
{ ${"a"} = 1; a = 2; }
{ ${"a"} = 1; ${"a"} = 2; }
{ a = 1; ${"a"} = 2; }
rec { ${"a"} = 1; b = a; }
let ${"a"} = 1; in a
{ inherit (throw "x") a; }.a
{ inherit (throw "x") a; } ? a
{ inherit ({ a = 1; }) a b; }
{ inherit ({ a = 1; }) a; }
({ a, b ? a }: b) { a = 1; }
({ a ? b, b ? a }: a) { }
({ a }: a) { }
({ a }: a) { a = 1; b = 2; }
({ a, ... }: a) { a = 1; b = 2; }
({ a, b }: a) { b = 2; c = 3; }
({ ... }@x: x) { b = 2; }
(x@{ a ? 5, ... }: x) { }
(x@{ a ? x.b, ... }: a) { b = 7; }
let f = { a }: a; in f { }
let f = { a }: a; in f { a = 1; q = 2; }
let f = { abc ? 1 }: abc; in f { abd = 2; }
let s = { f = { a }: a; }; in s.f { }
(x: x x) (x: 1)
let f = x: y: x + y; in f 1 2
let f = x: y: x + y; in f 1 2 3
let s = { __functor = self: x: self.a + x; a = 1; }; in s 2
let s = { __functor = self: 1; }; in s 2
let s = { __functor = 1; }; in s 2
{ __functor = s: s; } 1
builtins.map { __functor = self: x: x + 1; } [ 1 2 ]
builtins.isFunction { __functor = s: x: x; }
builtins.functionArgs { __functor = s: { a, b ? 1 }: 1; }
builtins.functionArgs (x: x)
builtins.functionArgs ({ a, b ? 1, ... }: a)
builtins.functionArgs builtins.add
assert 1 == 1; 2
assert 1 == 2; 2
assert { a = 1; b = 2; } == { a = 1; b = 3; }; 2
assert [ 1 2 ] == [ 1 ]; 2
assert "a" == "b"; 2
assert { a = 1; } == { b = 1; }; 2
assert { a = 1; } == { a = 1; b = 1; }; 2
assert { a.b = [ 1 { c = 2; } ]; } == { a.b = [ 1 { c = 3; } ]; }; 2
assert 1 == "a"; 2
assert 1.0 == 2; 2
assert (x: x) == (x: x); 2
assert null == false; 2
assert (assert false; true); 1
builtins.tryEval (assert false; 1)
builtins.tryEval (throw "a")
builtins.tryEval (abort "a")
builtins.tryEval (1 + "a")
builtins.tryEval { a = throw "x"; }
builtins.tryEval (builtins.deepSeq { a = throw "x"; } 1)
builtins.tryEval (builtins.toString (throw "x"))
builtins.tryEval (builtins.addErrorContext "c" (throw "x"))
builtins.tryEval (let x = x; in x)
builtins.tryEval ({ }.a)
builtins.tryEval (import /nonexistent)
abort "stop"
throw "a\nb"
throw { outPath = "/x"; }
throw { __toString = s: "t"; }
throw [ 1 ]
let f = x: x; in f == f
let f = x: x; in [ f ] == [ f ]
let f = x: x; in { a = f; } == { a = f; }
let s = { f = x: x; }; in s == s
let s = { f = x: x; }; in s.f == s.f
let s = { f = x: x; }; in [ s.f ] == [ s.f ]
[ builtins.add ] == [ builtins.add ]
builtins.add == builtins.add
let l = [ (throw "x") ]; in l == l
let s = { a = throw "x"; }; in [ s ] == [ s ]
let s = { type = "derivation"; outPath = "a"; x = 1; }; in s == (s // { x = 2; })
{ type = "derivation"; } == { type = "derivation"; }
1 == 1.0
[ 1 ] == [ 1.0 ]
{ a = 1; } == { a = 1.0; }
"a" == ./a
/a == "/a"
/a/../b == /b
1 < 1.5
[ 1 2 ] < [ 1 3 ]
[ 1 ] < [ 1 2 ]
[ ] < [ ]
[ "a" ] < [ 1 ]
[ [ 1 ] ] < [ [ 2 ] ]
/a < /b
/a < "b"
"a" < "b"
"é" > "z"
null < null
true && 1
false && 1
true || 1
1 && true
false -> 1
true -> 1
!1
1 ++ [ ]
[ ] ++ 1
[ 1 ] ++ [ 2 ] ++ [ 3 ]
{ a = 1; } // 1
1 // { }
{ a = 1; b = 1; } // { b = 2; }
9223372036854775807
9223372036854775808
9223372036854775807 + 1
(-9223372036854775807 - 2)
4611686018427387904 * 2
(-9223372036854775807 - 1) / (-1)
9223372036854775807 + 1.0
1 / 0
1.0 / 0
1 / 0.0
7 / 2
(-7) / 2
7 / 2.0
1.5 + 1
1e400
1e-400
0.1 + 0.2
1.0
100000000.0
1234567.0
123456.789
1e100
(-0.0)
builtins.toString 1.0
builtins.toString 0.1
builtins.toString 1e10
builtins.toString (1.0 / 3)
builtins.toString [ 1 [ 2 3 ] [ ] 4 ]
builtins.toString [ [ ] ]
builtins.toString [ [ ] [ ] 1 ]
builtins.toString [ null true false 1.5 "a" /b ]
builtins.toString (-1)
"${1.5}"
"${[ ]}"
"a${"b" + "c"}d"
"a" + 1
1 + "a"
"a" + /b
/a + "b"
/a + "/../b"
/a + /b
/a + 1
/. + "a"
./. + "/../eval"
"a" + { outPath = "b"; }
{ outPath = "b"; } + "a"
{ a = 1; } + { b = 1; }
[ 1 ] + [ 2 ]
/a + { outPath = "/b"; }
''
''a
  b''
"\n\t\r\\\"\${x}\q"
''\n''$''${x}'''
"$"
"$$"
"$${x}"
"\$x"
__curPos
[ __curPos ]
builtins.unsafeGetAttrPos "a" { a = 1; }
builtins.unsafeGetAttrPos "b" { a = 1; }
builtins.elemAt [ 1 2 ] (-1)
builtins.elemAt [ 1 2 ] 2
builtins.elemAt [ 1 2 ] 9223372036854775807
builtins.head [ ]
builtins.tail [ ]
builtins.tail [ 1 (throw "x") ]
builtins.length [ (throw "x") ]
builtins.filter (x: x > 1) [ 1 2 3 ]
builtins.filter (x: "a") [ 1 ]
builtins.partition (x: x > 1) [ 1 2 3 ]
builtins.partition (x: 1) [ 1 ]
builtins.concatLists [ [ 1 ] [ 2 ] ]
builtins.concatLists [ [ 1 ] 2 ]
builtins.concatMap (x: [ x x ]) [ 1 2 ]
builtins.concatMap (x: x) [ 1 2 ]
builtins.concatMap 1 [ ]
builtins.foldl' (a: b: a + b) 0 [ 1 2 3 ]
builtins.foldl' (a: b: b) (throw "z") [ 1 ]
builtins.foldl' (a: b: a) (throw "z") [ 1 ]
builtins.foldl' (a: b: b) 0 [ (throw "y") 1 ]
builtins.foldl' (a: b: { }) 0 [ (throw "y") 1 ]
builtins.foldl' 1 2 [ ]
builtins.any (x: x == 2) [ 1 2 (throw "x") ]
builtins.all (x: x == 1) [ 1 2 (throw "x") ]
builtins.any 1 [ ]
builtins.genList (x: x * x) 5
builtins.genList (x: throw "x") 0
builtins.genList (x: x) (-1)
builtins.genList (x: x) 9223372036854775807
builtins.sort builtins.lessThan [ 3 1 2 ]
builtins.sort (a: b: a > b) [ 3 1 2 5 4 9 8 7 6 0 ]
builtins.sort (a: b: true) [ 3 1 2 5 4 9 8 7 6 0 ]
builtins.sort (a: b: false) [ 3 1 2 5 4 9 8 7 6 0 ]
builtins.sort (a: b: a <= b) [ 3 1 2 1 3 2 1 3 2 1 3 2 2 1 ]
builtins.sort (a: b: a.k < b.k) [ { k = 2; v = 1; } { k = 1; v = 2; } { k = 2; v = 3; } { k = 1; v = 4; } ]
builtins.sort (a: b: a < b) [ 1 "a" ]
builtins.sort (a: b: a < b) [ (throw "x") ]
builtins.sort (a: b: a < b) [ 1 (throw "x") ]
builtins.sort 1 [ ]
builtins.sort 1 [ 1 ]
builtins.sort 1 [ 1 2 ]
builtins.sort (a: b: 1) [ 1 2 ]
builtins.genericClosure { startSet = [ { key = 1; } ]; operator = x: if x.key < 4 then [ { key = x.key + 1; } ] else [ ]; }
builtins.genericClosure { startSet = [ { key = 1; } { key = 1; a = 1; } ]; operator = x: [ ]; }
builtins.genericClosure { startSet = [ { key = 1; } { key = "a"; } ]; operator = x: [ ]; }
builtins.genericClosure { startSet = [ { key = 1; } { key = 1.0; } ]; operator = x: [ ]; }
builtins.genericClosure { startSet = [ { key = { }; } { key = { }; } ]; operator = x: [ ]; }
builtins.genericClosure { startSet = [ { key = { }; } ]; operator = x: [ ]; }
builtins.genericClosure { startSet = [ { key = [ 1 ]; } { key = [ 2 ]; } ]; operator = x: [ ]; }
builtins.genericClosure { startSet = [ { key = /a; } { key = /b; } ]; operator = x: [ ]; }
builtins.genericClosure { startSet = [ { } ]; operator = x: [ ]; }
builtins.genericClosure { startSet = [ { key = 1; } ]; operator = x: 1; }
builtins.genericClosure { startSet = [ { key = 1; } ]; operator = x: [ 1 ]; }
builtins.genericClosure { startSet = [ { key = 1; } ]; }
builtins.genericClosure { startSet = [ ]; }
builtins.genericClosure { operator = x: [ ]; }
builtins.genericClosure { startSet = 1; operator = x: [ ]; }
builtins.genericClosure { startSet = [ { key = throw "k"; } ]; operator = x: [ ]; }
builtins.attrNames { b = 1; a = 2; "c d" = 3; }
builtins.attrValues { b = 1; a = 2; "c d" = 3; }
builtins.getAttr "x" { y = 1; }
builtins.getAttr "abc" { abd = 1; }
{ abd = 1; }.abc
{ a.b = 1; }.a.c
{ a = 1; }.a.b
{ a = 1; }.a.b or 2
{ a = 1; } ? a.b
{ a.b = 1; } ? a.b
{ a.b = throw "x"; } ? a.b
{ a = throw "x"; } ? a.b
builtins.removeAttrs { a = 1; b = 2; } [ "a" "z" ]
builtins.removeAttrs { a = 1; } [ (throw "x") ]
builtins.removeAttrs { } [ 1 ]
builtins.listToAttrs [ { name = "a"; value = 1; } { name = "a"; value = 2; } ]
builtins.listToAttrs [ { name = "a"; value = 1; } { name = "a"; } ]
builtins.listToAttrs [ { name = "a"; } ]
builtins.listToAttrs [ { value = 1; } ]
builtins.listToAttrs [ { name = 1; value = 1; } ]
builtins.listToAttrs [ { name = "a"; value = throw "v"; } ]
builtins.intersectAttrs { a = 1; b = 2; } { b = 3; c = 4; }
builtins.catAttrs "a" [ { a = 1; } { b = 2; } { a = 3; } ]
builtins.catAttrs "a" [ { a = 1; } (throw "x") ]
builtins.catAttrs "a" [ 1 ]
builtins.mapAttrs (n: v: n + toString v) { a = 1; b = 2; }
builtins.mapAttrs 1 { }
builtins.mapAttrs 1 { a = 1; }
builtins.mapAttrs (n: throw "x") { a = 1; }
builtins.attrNames (builtins.mapAttrs (n: throw "x") { a = 1; })
builtins.zipAttrsWith (n: vs: vs) [ { a = 1; } { a = 2; b = 3; } ]
builtins.zipAttrsWith (n: vs: n) [ { a = throw "x"; } ]
builtins.zipAttrsWith (n: vs: n) [ 1 ]
builtins.zipAttrsWith 1 [ ]
builtins.groupBy (x: if x > 1 then "big" else "small") [ 1 2 3 ]
builtins.groupBy (x: 1) [ 1 ]
builtins.parseDrvName "nix-0.12pre12876"
builtins.parseDrvName "a-b-c"
builtins.parseDrvName "-1"
builtins.parseDrvName "hello-"
builtins.parseDrvName ""
builtins.compareVersions "1.0" "2.3"
builtins.compareVersions "2.1pre" "2.1"
builtins.compareVersions "2.3pre1" "2.3pre12"
builtins.compareVersions "1.a" "1.1"
builtins.compareVersions "1.0.0" "1.0"
builtins.compareVersions "1..0" "1.0"
builtins.compareVersions "" "pre"
builtins.compareVersions "007" "7"
builtins.compareVersions "99999999999999999999" "1"
builtins.splitVersion "1.2.3pre4-x..y"
builtins.splitVersion ""
builtins.substring 0 3 "hello"
builtins.substring 2 (-1) "hello"
builtins.substring 9 1 "hello"
builtins.substring 9 (-1) "hello"
builtins.substring (-1) 1 "hello"
builtins.substring 0 1 "é"
builtins.substring 4294967296 1 "hello"
builtins.substring 0 4294967297 "hello"
builtins.substring 9223372036854775807 9223372036854775807 "hello"
builtins.substring 0 0 1
builtins.stringLength "é"
builtins.stringLength 12
builtins.concatStringsSep "," [ "a" "b" ]
builtins.concatStringsSep "," [ [ 1 ] ]
builtins.concatStringsSep "," [ 1 ]
builtins.concatStringsSep "," [ { outPath = "x"; } ]
builtins.replaceStrings [ "a" "b" ] [ "b" "a" ] "abba"
builtins.replaceStrings [ "" ] [ "X" ] "abc"
builtins.replaceStrings [ "" "a" ] [ "X" "Y" ] "abc"
builtins.replaceStrings [ "a" "" ] [ "Y" "X" ] "abc"
builtins.replaceStrings [ "a" ] [ (throw "x") ] "b"
builtins.replaceStrings [ "a" ] [ (throw "x") ] "a"
builtins.replaceStrings [ "ab" "a" ] [ "1" "2" ] "aab"
builtins.replaceStrings [ "" ] [ "X" ] ""
builtins.replaceStrings [ "a" "b" ] [ "c" ] "x"
builtins.hashString "md5" ""
builtins.hashString "sha1" "a"
builtins.hashString "sha256" "a"
builtins.hashString "sha512" "a"
builtins.hashString "blake3" "a"
builtins.convertHash { hash = "sha256-ungWv48Bz+pBQUDeXa4iI7ADYaOWF3qctBD/YfIAFa0="; toHashFormat = "base16"; }
builtins.convertHash { hash = "sha256-ungWv48Bz+pBQUDeXa4iI7ADYaOWF3qctBD/YfIAFa0="; toHashFormat = "nix32"; }
builtins.convertHash { hash = "sha256-ungWv48Bz+pBQUDeXa4iI7ADYaOWF3qctBD/YfIAFa0="; toHashFormat = "base32"; }
builtins.convertHash { hash = "sha256-ungWv48Bz+pBQUDeXa4iI7ADYaOWF3qctBD/YfIAFa0="; toHashFormat = "base64"; }
builtins.convertHash { hash = "sha256-ungWv48Bz+pBQUDeXa4iI7ADYaOWF3qctBD/YfIAFa0="; toHashFormat = "sri"; }
builtins.convertHash { hash = "sha256-ungWv48Bz+pBQUDeXa4iI7ADYaOWF3qctBD/YfIAFa0="; toHashFormat = "x"; }
builtins.convertHash { hash = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"; toHashFormat = "sri"; }
builtins.convertHash { hash = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"; hashAlgo = "sha256"; toHashFormat = "sri"; }
builtins.convertHash { hash = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"; hashAlgo = "sha1"; toHashFormat = "sri"; }
builtins.convertHash { hash = "sha256:ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"; toHashFormat = "sri"; }
builtins.convertHash { hash = "md5:ba7816bf"; toHashFormat = "sri"; }
builtins.convertHash { hash = "x:ba7816bf"; toHashFormat = "sri"; }
builtins.convertHash { hash = "x-ba7816bf"; toHashFormat = "sri"; }
builtins.convertHash { hash = "sha256-!!"; toHashFormat = "sri"; }
builtins.convertHash { hash = "sha256-ungWv48Bz+pBQUDeXa4iI7ADYaOWF3qctBD/YfIAFa0="; hashAlgo = "sha512"; toHashFormat = "sri"; }
builtins.convertHash { hash = "sha256-ungWv48Bz+pBQUDeXa4iI7ADYaOWF3qctBD/YfIAFa0="; hashAlgo = "x"; toHashFormat = "sri"; }
builtins.convertHash { hash = "sha256-ungWv48Bz+pBQUDeXa4iI7ADYaOWF3qctBD/YfIAFa0="; }
builtins.convertHash { toHashFormat = "sri"; }
builtins.convertHash { hash = ""; toHashFormat = "sri"; }
builtins.ceil 1.5
builtins.ceil (-1.5)
builtins.floor (-1.5)
builtins.floor 1e30
builtins.ceil 1e30
builtins.floor 3
builtins.div 7 2
builtins.div 7 0
builtins.div 7.0 0
builtins.div (-9223372036854775807 - 1) (-1)
builtins.bitAnd (-1) 5
builtins.bitXor 6 3
builtins.bitOr 6.0 3
builtins.fromJSON "{\"a\":[1,2.5,null,true,\"x\"],\"a\":3}"
builtins.fromJSON "9223372036854775807"
builtins.fromJSON "9223372036854775808"
builtins.fromJSON "18446744073709551616"
builtins.fromJSON "-9223372036854775809"
builtins.fromJSON "1e3"
builtins.fromJSON "\"\\u00e9\\ud83d\\ude00\""
builtins.fromJSON "\"\\u0000\""
builtins.fromJSON "[ ]"
builtins.fromTOML "a = 1\n[b]\nc = 0xff"
builtins.toJSON { a = [ 1 2.5 null true "x\n" ]; b = { }; }
builtins.toJSON { __toString = s: "x"; }
builtins.toJSON { outPath = "x"; }
builtins.toJSON (1.0 / 3)
builtins.toJSON 1.0
builtins.toJSON 1e30
builtins.toJSON (builtins.add 1)
builtins.toXML { a = [ 1 2.5 null true "x\n" ]; b = { }; }
builtins.toXML (x: x)
builtins.toXML ({ a, b ? 1, ... }@c: x)
builtins.toXML builtins.add
builtins.toXML "<&>\""
builtins.typeOf 1.0
builtins.typeOf /a
builtins.typeOf (throw "x")
builtins.seq (throw "x") 1
builtins.seq { a = throw "x"; } 1
builtins.deepSeq { a = throw "x"; } 1
builtins.deepSeq (let x = { inherit x; }; in x) 1
builtins.trace "a" 1
builtins.trace { a = 1; } 1
builtins.trace (throw "x") 1
builtins.traceVerbose "a" 1
builtins.traceVerbose (throw "x") 1
builtins.warn "a" 1
builtins.warn 1 1
builtins.addErrorContext (throw "x") 1
builtins.addErrorContext "a" (abort "x")
builtins.langVersion
builtins.nixVersion
builtins.storeDir
builtins.currentSystem
builtins.null
builtins.true
builtins.isBool builtins.false
builtins.typeOf builtins.currentTime
builtins ? builtins
builtins.builtins.builtins ? add
builtins.attrNames builtins
builtins ? fetchTree
builtins ? getFlake
builtins ? fetchClosure
builtins.fetchTree { }
__add 1 2
__nope 1
map (x: x) [ 1 ]
isNull null
removeAttrs { } [ ]
derivationStrict
break 1
import
scopedImport
dirOf "/a/b"
dirOf "a/b"
dirOf "a"
dirOf "/a"
dirOf "/"
dirOf ""
dirOf "a/"
dirOf /a
dirOf /.
dirOf /a/b
baseNameOf "/a/b"
baseNameOf "/a/b/"
baseNameOf "/a/b//"
baseNameOf "a"
baseNameOf ""
baseNameOf "/"
baseNameOf "//"
baseNameOf /a/b
baseNameOf 1
builtins.placeholder "out"
builtins.placeholder ""
builtins.getEnv "GOONIX_UNSET_VARIABLE"
builtins.toPath "/a/../b"
builtins.toPath "a"
builtins.isPath /a
builtins.isString "a"
if 1 then 2 else 3
if null then 2 else 3
if throw "x" then 2 else 3
let { body = 1; }
let { x = 2; body = x; }
let { x = 2; }
a: a
[ (a: a) builtins.add (builtins.add 1) (throw "x") ]
{ a = a: a; b = { __functor = x: x; }; }
let x = { a = 1; }; in [ x x ]
let x = [ 1 ]; in [ x x ]
let x = [ 1 2 3 ]; in [ x x ]
let x = { y = x; }; in x
let x = [ x ]; in x
[ { } { } ]
[ [ ] [ ] ]
{ "a b" = 1; "1a" = 2; a-b = 3; "if" = 4; "" = 5; "a'" = 6; "or" = 7; }
"a
b"
"\r"
"${"\t"}"
/a/b/../c/./d
~/x
<nope>
<nope/a>
1 + 1.0 == 2
1.0 == 1.0000000000000001
builtins.lessThan 1 "a"
builtins.nope
(1).a
1 2
"a" "b"
{ } 1
(x: y: x) 1
1 + (throw "a")
(throw "a") + (throw "b")
(throw "a") == (throw "b")
(throw "a") < (throw "b")
(throw "a") // (throw "b")
(throw "a") ++ (throw "b")
(throw "a") * (throw "b")
(throw "a") - 1
"${throw "a"}${throw "b"}"
[ (throw "a") (throw "b") ]
{ a = 1 + null; }
let a = 1 + null; in a
[ 1 2 ] == [ 1 (throw "x") ]
[ 2 1 ] == [ 1 (throw "x") ]
{ a = 1; b = throw "x"; } == { a = 2; b = 1; }
{ b = 1; a = throw "x"; } == { b = 2; a = 1; }
builtins.fromJSON "1e400"
builtins.fromJSON "-0"
builtins.fromJSON "-0.0"
builtins.fromJSON "\"a\\u0000b\""
builtins.fromJSON "{\"a\":{\"b\":[]}}"
builtins.fromJSON "18446744073709551615"
let f = x: x; g = f; in [ f ] == [ g ]
let f = x: x; h = f; a = { fn = f; }; b = { fn = h; }; in a == b
rec { a = x: x; b = a; c = [ a ] == [ b ]; }.c
let f = x: x; in ({ y ? f }: [ y ] == [ f ]) { }
({ x ? (y: y), z ? x }: [ x ] == [ z ]) { }
(args@{ z ? args }: [ args ] == [ z ]) { }
let d = derivation; in [ d ] == [ derivation ]
let m = map; in [ m ] == [ builtins.map ]
let l = [ (throw "x") ]; m = l; in [ l ] == [ m ]
let s = { b = throw "x"; }; in [ (if true then s else s) ] == [ s ]
let l = [ (throw "x") 1 2 ]; t = { a = l; }; in [ t.a ] == [ l ]
let s = { b = throw "x"; }; in builtins.elem (if true then s else s) [ s ]
let s = { b = throw "x"; }; in builtins.elem s [ s ]
let i = 1.0e308 * 10; n = i - i; in [ (if true then n else 1) ] == [ n ]
let i = 1.0e308 * 10; n = i - i; in [ n ] == [ n ]
let s = { f = x: x; }; in with s; let g = f; in [ g ] == [ f ]
let s = { f = x: x; }; inherit (s) f; in [ f ] == [ s.f ]
let f = x: x; in let inherit f; in [ f ] == [ f ]
let s = { f = x: x; }; t = { inherit (s) f; }; in s == t
{ aa = 1; bb = throw "x"; } == { aa = 2; bb = throw "x"; }
(builtins.tryEval builtins).value == builtins
let s = { a = throw "x"; }; in [ (builtins.tryEval s).value ] == [ s ]
rec { a = 1; b = a; __overrides = { a = 2; }; }
rec { a = [ 1 2 3 ]; b = a; c = b; __overrides.a = 5; }
rec { a = x: x; b = a; __overrides.a = 5; }
rec { __overrides = o; o = { a = 7; }; a = 1; b = a; }
let a = 1; in rec { inherit a; b = a; __overrides.a = 5; }
rec { inherit (s) a; s.a = 1; b = a; __overrides.a = 5; }
# Nix goes through sets and scopes in the order in which their names came up first.
{ b = throw "b"; a = throw "a"; }
{ b = throw "b"; a = throw "a"; } == { b = 1; a = 2; }
{ a = throw "a"; b = throw "b"; } == { b = 1; a = 2; }
a: { b = throw "b"; a = throw "a"; }
builtins.deepSeq { name = throw "n"; meta = throw "m"; } 1
builtins.deepSeq { zz = throw "z"; map = throw "m"; } 1
let f = x: x; g = f; in [ f ] == [ g ]
let g = f; f = x: x; in [ f ] == [ g ]
let h = g; g = f; f = x: x; in [ [ f ] == [ g ] [ g ] == [ h ] [ f ] == [ h ] ]
let f = x: x; g = f; h = g; in [ [ f ] == [ g ] [ g ] == [ h ] [ f ] == [ h ] ]
rec { f = x: x; g = f; r = [ f ] == [ g ]; }.r
({ f, g ? f }: [ f ] == [ g ]) { f = x: x; }
({ g ? f, f }: [ f ] == [ g ]) { f = x: x; }
({ zz, yy }: 1) { }
({ yy, zz }: 1) { }
(zz: ({ yy, zz }: 1) { }) 1
({ x ? 1 }: 1) { q2 = 1; q1 = 2; }
builtins.fromJSON "{\"zb\": 1, \"za\": 2}" == { za = throw "za"; zb = throw "zb"; }
builtins.fromJSON "{\"zb\": {\"za\": 1}, \"za\": 2}" == { za = throw "za"; zb = throw "zb"; }
removeAttrs { } [ "zb" "za" ] == { } && { za = throw "za"; zb = throw "zb"; } == { zb = 1; za = 1; }
builtins.mapAttrs (n: v: throw n) { zb = 1; za = 2; } == { za = 1; zb = 2; }
builtins.intersectAttrs { zb = 1; za = 1; } { za = throw "za"; zb = throw "zb"; } == { za = 1; zb = 1; }
builtins.listToAttrs [ { name = "zb"; value = throw "zb"; } { name = "za"; value = throw "za"; } ] == { za = 1; zb = 1; }
builtins.groupBy (x: x) [ "zb" "za" ] == { za = throw "za"; zb = throw "zb"; }
builtins.zipAttrsWith (n: v: throw n) [ { zb = 1; } { za = 1; } ] == { za = 1; zb = 1; }
builtins.toXML { zb = throw "zb"; za = throw "za"; }
builtins.toJSON { zb = throw "zb"; za = throw "za"; }
assert { zb = 1; za = 1; } == { zb = 2; za = 2; }; 1
{ b = throw "A"; c = 1; } == { b = 1; name = 1; }
{ kk = 1; x = throw "A"; } == { x = 1; key = throw "B"; }
{ x = throw "A"; kk = 1; } == { x = 1; key = 2; }
builtins.mapAttrs (n: v: throw n) (builtins.groupBy (n: "p" + toString n) [ 5 3 1 6 2 4 ])
builtins.mapAttrs (n: v: throw n) (builtins.readDir DIR)
let outputOf = x: x; toFile = outputOf; in [ outputOf ] == [ toFile ]
let toFile = x: x; outputOf = toFile; in [ outputOf ] == [ toFile ]
let a = { name = { inherit a; zz = throw "N"; }; zz = throw "K"; }; in a
let u = with { }; ((p5 > p4) p3); in { p5 = throw "p5"; p4 = throw "p4"; p3 = throw "p3"; }

# The list in the message is not the one that its elements refer to where Nix has a copy.
let d = [d]; in d 1
let d = [d]; in d + 1
let d = [d]; in 1 + d
let d = [d]; in "${d}"
let d = [d]; in "a" + d
let d = [d]; in if d then 1 else 2
let d = [d]; in assert d; 1
let d = [d]; in !d
let d = [d]; in d && true
let d = [d]; in d // {}
let d = [d]; in {} // d
let d = [d]; in d.a
let d = [d]; in with d; a
let d = [d]; in -d
let d = [d]; in d * 2
let d = [d]; in 2 - d
let d = [d]; in d < 1
let d = [d]; in 1 < d
let d = [d]; in d ++ 1
let d = [d]; in 1 ++ d
let d = [d]; in { ${d} = 1; }
let d = [d]; in {}.${d}
let d = [d]; in builtins.stringLength d
let d = [d]; in builtins.attrNames d
let d = [d]; in builtins.map d [1]
let d = [d]; in builtins.map d d
let d = [d]; in builtins.head (map d [1])
let d = [d]; in builtins.substring d 1 ""
let d = [d]; in builtins.add d 1
let d = [d]; in builtins.foldl' d 1 [1]
let d = [d]; in builtins.filter d [1]
let d = [d]; in builtins.elemAt [1] d
let d = [d]; in ({a}: a) d
let d = [d]; in (x: x + 1) d
let d = [d]; in (x: x 1) d
let d = [d]; f = x: x; in (f d) 1
let d = [d]; in (builtins.head d) 1
let d = [d d]; in d 1
let d = [d d d]; in d 1
let d = [d d d]; in d + 1
let d = [d]; e = d; in e 1
let d = [d]; in builtins.concatStringsSep "" d
let d = [d]; in builtins.concatStringsSep d []
let d = [d]; in builtins.throw d
let d = [d]; in abort d
let d = [d]; in (if true then d else 1) + 1
let d = [d]; in { inherit (d) a; }.a
let d = [d]; in builtins.getAttr d {}
let d = [d]; in builtins.getAttr "a" d
let d = [d]; in { __functor = d; } 1
let d = [d]; in { __functor = x: d; } 1
let d = [d]; in builtins.toPath d
let d = [d]; in builtins.genList d 1
let d = [d]; in builtins.head (builtins.genList d 1)
let d = [d]; in builtins.listToAttrs [d]
let d = [d]; in builtins.listToAttrs [{name=d;value=1;}]
let d = [d]; in builtins.hasAttr d {}
let d = [d]; in d ? a.b
let d = [d]; in d -> true
let d = [d]; in import d
let d = [d]; in builtins.div 1 d
let d = [d]; in builtins.lessThan d 1
let d = [d]; in builtins.toFile d ""

# Of several undefined variables, the error names the one in the oldest name.
{ zz = u1; name = u2; }
rec { zz = u1; name = u2; inherit type; }
rec { inherit type; }
let zz = u1; name = u2; in u3
{ ${u1} = u2; zz = u3; }
{ inherit (u1) zz; name = u2; }
{ inherit u1 name; }
{ zz ? u1, name ? u2 }: u3
{ x = u1; y = { x = u2; }; }
u1 > u2

# So is a list that a function returns, and the names of merged sets are looked at once.
let d = [ d ]; in { __toString = x: d; } + ""
let d = [ d ]; in "${{ __toString = x: d; }}"
let d = [ d ]; in builtins.filter (x: d) [ 1 ]
let d = [ d ]; in builtins.filter (x: x) d
let d = [ d ]; in builtins.any (x: d) [ 1 ]
let d = [ d ]; in builtins.sort (a: b: d) [ 1 2 ]
let d = [ d ]; in builtins.partition (x: d) [ 1 ]
let d = [ d ]; in builtins.groupBy (x: d) [ 1 ]
let d = [ d ]; in builtins.groupBy (x: x) d
let d = [ (throw "a") ]; f = x: d; in d == f 1
let d = [ (throw "a") ]; f = x: d; in builtins.elem (f 1) [ d ]
let d = [ (throw "a") ]; f = x: d; e = f 1; in e == e
{ inherit ({ }) a; a = 1; }
{ a = { inherit ({ }) x; }; a = { inherit ({ }) x; }; }
{ a = { x = 1; }; a = { inherit ({ }) x; }; }
let a = { b = builtins.listToAttrs (map (n: { name = "p${toString n}"; value = throw "p${toString n}"; }) [ 1 2 ]); }; t = a.b.${"p" + "2"} or 1; in builtins.seq (builtins.tryEval t) (builtins.deepSeq a 1)
let a = { b = builtins.listToAttrs (map (n: { name = "p${toString n}"; value = throw "p${toString n}"; }) [ 1 2 ]); }; t = a.b.${"p" + "2"}; in builtins.seq (builtins.tryEval t) (builtins.deepSeq a 1)
builtins.fromTOML "[[p]]\nn = 1\n[[p.q]]\nm = 1\n[[p.q]]\nm = 2\n[[p]]\nn = 2\n[[p]]\n[p.r]\nx = 3"
(builtins.fromTOML "v = 0x9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08").v
(builtins.fromTOML "v = 0x8000000000000000").v
(builtins.fromTOML "v = 0x7fffffffffffffff").v
(builtins.fromTOML "v = 0b1111111111111111111111111111111111111111111111111111111111111111").v
(builtins.fromTOML "v = 0b10111111111111111111111111111111111111111111111111111111111111111111").v
(builtins.fromTOML "v = 0b0000000000000000000000000000000000000000000000000000000000000000000000001").v
(builtins.fromTOML "v = 0b1_01").v
(builtins.fromTOML "v = 0o1000000000000000000000").v
(builtins.fromTOML "v = 0o777777777777777777777").v
(builtins.fromTOML "v = 9223372036854775808").v
(builtins.fromTOML "v = +99999999999999999999").v
(builtins.fromTOML "v = -9223372036854775809").v
(builtins.fromTOML "v = -9223372036854775808").v
(builtins.fromTOML "v = -9_9").v
(builtins.fromTOML "v = +0").v
(builtins.fromTOML "v = 1e400").v
(builtins.fromTOML "v = -1e400").v
(builtins.fromTOML "v = 1e-400").v
(builtins.fromTOML "v = 5e-324").v
(builtins.fromTOML "v = 0xDEAD_beef").v
({ a }: 1) { a = 1; "b c" = 1; }
({ a }: 1) { a = 1; "" = 1; }
({ a }: 1) { a = 1; "if" = 1; }
({ a }: 1) { a = 1; "é" = 1; }
({ a }: 1) { a = 1; "a-b" = 1; }
({ a }: 1) { a = 1; "1a" = 1; }
<nix/fetchurl.nix>
[ <nix/fetchurl.nix> <nix/nope.nix> <nix/x/../fetchurl.nix> <nix/../../x> ]
toString <nix/fetchurl.nix>
builtins.toString [ <nix/nope.nix> ]
map builtins.pathExists [ <nix/fetchurl.nix> <nix/nope.nix> <nix/.> ]
builtins.dirOf <nix/fetchurl.nix>
builtins.dirOf (builtins.dirOf <nix/fetchurl.nix>)
<nix/fetchurl.nix> + "x"
<nix/fetchurl.nix> + <nix/fetchurl.nix>
"${<nix/fetchurl.nix>}"
"${<nix/nope.nix>}"
builtins.readFile <nix/nope.nix>
builtins.readFile <nix/.>
builtins.readDir <nix/fetchurl.nix>
builtins.hashFile "sha256" <nix/fetchurl.nix>
builtins.path { path = <nix/fetchurl.nix>; }
builtins.path { path = <nix/fetchurl.nix>; recursive = false; }
builtins.toXML <nix/fetchurl.nix>
builtins.toJSON <nix/fetchurl.nix>
builtins.toPath <nix/fetchurl.nix>
builtins.storePath <nix/fetchurl.nix>
builtins.baseNameOf <nix/fetchurl.nix>
builtins.findFile [ ] "nix/fetchurl.nix"
builtins.readFileType <nix/fetchurl.nix>
<nix/fetchurl.nix> == /fetchurl.nix
<nix/fetchurl.nix> < /a
<nix/fetchurl.nix> 1
import <nix/nope.nix>
import <nix/fetchurl.nix> { }
builtins.scopedImport { } <nix/fetchurl.nix> { }
builtins.unsafeGetAttrPos "name" (import <nix/fetchurl.nix> { url = "http://a/b"; hash = "sha256-47DEQpj8HBSa+/TImW+5JCeuQeRkm5NMpJWZG3hSuFU="; })
builtins.break 1
builtins.typeOf builtins.nixPath
builtins.baseNameOf (builtins.filterSource (p: t: true) <nix/fetchurl.nix>)
builtins.path { path = <nix/fetchurl.nix>; filter = p: t: true; }
builtins.path { path = dirOf <nix/fetchurl.nix>; name = "x"; filter = p: t: builtins.trace p (p != "/derivation-internal.nix"); }
builtins.path { path = <nix/fetchurl.nix>; sha256 = "sha256-AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="; }
