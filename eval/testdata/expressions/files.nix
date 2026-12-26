# Functions that read files.
builtins.readFile DIR/file
builtins.readFile DIR/none
builtins.readFile DIR
builtins.readFile DIR/nul
builtins.readFile DIR/link
builtins.readFile DIR/abs
builtins.readFile DIR/dangle
builtins.readFile DIR/loop
builtins.readFile DIR/loop/x
builtins.readFile DIR/deep
builtins.readFile DIR/deep/x.nix
builtins.readFile DIR/linknix
builtins.readFile DIR/file/x
builtins.readFile "DIR/file/"
builtins.readFile "DIR/deep/"
builtins.readFile "DIR/deep/."
builtins.readFile "DIR/deep/.."
builtins.readFile "DIR//file"
builtins.readFile "DIR/"
builtins.readFile "DIR/none/"
builtins.readFile "file"
builtins.readFile "./file"
builtins.readFile ""
builtins.readFile "/"
builtins.readFile "DIR/dangle/"
builtins.readFile "DIR/loop/"
builtins.readFile DIR/bad.nix
builtins.readFile DIR/undefined.nix
builtins.readFile DIR/one.nix
builtins.readFile DIR/rel.nix
builtins.readFile DIR/sub
builtins.readFile DIR/empty
builtins.readFile { outPath = "DIR/file"; }
builtins.readFile { __toString = s: "DIR/file"; }
builtins.readFile { __toString = s: DIR/file; }
builtins.readDir DIR/file
builtins.readDir DIR/none
builtins.readDir DIR
builtins.readDir DIR/nul
builtins.readDir DIR/link
builtins.readDir DIR/abs
builtins.readDir DIR/dangle
builtins.readDir DIR/loop
builtins.readDir DIR/loop/x
builtins.readDir DIR/deep
builtins.readDir DIR/deep/x.nix
builtins.readDir DIR/linknix
builtins.readDir DIR/file/x
builtins.readDir "DIR/file/"
builtins.readDir "DIR/deep/"
builtins.readDir "DIR/deep/."
builtins.readDir "DIR/deep/.."
builtins.readDir "DIR//file"
builtins.readDir "DIR/"
builtins.readDir "DIR/none/"
builtins.readDir "file"
builtins.readDir "./file"
builtins.readDir ""
builtins.readDir "/"
builtins.readDir "DIR/dangle/"
builtins.readDir "DIR/loop/"
builtins.readDir DIR/bad.nix
builtins.readDir DIR/undefined.nix
builtins.readDir DIR/one.nix
builtins.readDir DIR/rel.nix
builtins.readDir DIR/sub
builtins.readDir DIR/empty
builtins.readDir { outPath = "DIR/file"; }
builtins.readDir { __toString = s: "DIR/file"; }
builtins.readDir { __toString = s: DIR/file; }
builtins.readFileType DIR/file
builtins.readFileType DIR/none
builtins.readFileType DIR
builtins.readFileType DIR/nul
builtins.readFileType DIR/link
builtins.readFileType DIR/abs
builtins.readFileType DIR/dangle
builtins.readFileType DIR/loop
builtins.readFileType DIR/loop/x
builtins.readFileType DIR/deep
builtins.readFileType DIR/deep/x.nix
builtins.readFileType DIR/linknix
builtins.readFileType DIR/file/x
builtins.readFileType "DIR/file/"
builtins.readFileType "DIR/deep/"
builtins.readFileType "DIR/deep/."
builtins.readFileType "DIR/deep/.."
builtins.readFileType "DIR//file"
builtins.readFileType "DIR/"
builtins.readFileType "DIR/none/"
builtins.readFileType "file"
builtins.readFileType "./file"
builtins.readFileType ""
builtins.readFileType "/"
builtins.readFileType "DIR/dangle/"
builtins.readFileType "DIR/loop/"
builtins.readFileType DIR/bad.nix
builtins.readFileType DIR/undefined.nix
builtins.readFileType DIR/one.nix
builtins.readFileType DIR/rel.nix
builtins.readFileType DIR/sub
builtins.readFileType DIR/empty
builtins.readFileType { outPath = "DIR/file"; }
builtins.readFileType { __toString = s: "DIR/file"; }
builtins.readFileType { __toString = s: DIR/file; }
builtins.pathExists DIR/file
builtins.pathExists DIR/none
builtins.pathExists DIR
builtins.pathExists DIR/nul
builtins.pathExists DIR/link
builtins.pathExists DIR/abs
builtins.pathExists DIR/dangle
builtins.pathExists DIR/loop
builtins.pathExists DIR/loop/x
builtins.pathExists DIR/deep
builtins.pathExists DIR/deep/x.nix
builtins.pathExists DIR/linknix
builtins.pathExists DIR/file/x
builtins.pathExists "DIR/file/"
builtins.pathExists "DIR/deep/"
builtins.pathExists "DIR/deep/."
builtins.pathExists "DIR/deep/.."
builtins.pathExists "DIR//file"
builtins.pathExists "DIR/"
builtins.pathExists "DIR/none/"
builtins.pathExists "file"
builtins.pathExists "./file"
builtins.pathExists ""
builtins.pathExists "/"
builtins.pathExists "DIR/dangle/"
builtins.pathExists "DIR/loop/"
builtins.pathExists DIR/bad.nix
builtins.pathExists DIR/undefined.nix
builtins.pathExists DIR/one.nix
builtins.pathExists DIR/rel.nix
builtins.pathExists DIR/sub
builtins.pathExists DIR/empty
builtins.pathExists { outPath = "DIR/file"; }
builtins.pathExists { __toString = s: "DIR/file"; }
builtins.pathExists { __toString = s: DIR/file; }
builtins.hashFile "sha256" DIR/file
builtins.hashFile "sha256" DIR/none
builtins.hashFile "sha256" DIR
builtins.hashFile "sha256" DIR/nul
builtins.hashFile "sha256" DIR/link
builtins.hashFile "sha256" DIR/abs
builtins.hashFile "sha256" DIR/dangle
builtins.hashFile "sha256" DIR/loop
builtins.hashFile "sha256" DIR/loop/x
builtins.hashFile "sha256" DIR/deep
builtins.hashFile "sha256" DIR/deep/x.nix
builtins.hashFile "sha256" DIR/linknix
builtins.hashFile "sha256" DIR/file/x
builtins.hashFile "sha256" "DIR/file/"
builtins.hashFile "sha256" "DIR/deep/"
builtins.hashFile "sha256" "DIR/deep/."
builtins.hashFile "sha256" "DIR/deep/.."
builtins.hashFile "sha256" "DIR//file"
builtins.hashFile "sha256" "DIR/"
builtins.hashFile "sha256" "DIR/none/"
builtins.hashFile "sha256" "file"
builtins.hashFile "sha256" "./file"
builtins.hashFile "sha256" ""
builtins.hashFile "sha256" "/"
builtins.hashFile "sha256" "DIR/dangle/"
builtins.hashFile "sha256" "DIR/loop/"
builtins.hashFile "sha256" DIR/bad.nix
builtins.hashFile "sha256" DIR/undefined.nix
builtins.hashFile "sha256" DIR/one.nix
builtins.hashFile "sha256" DIR/rel.nix
builtins.hashFile "sha256" DIR/sub
builtins.hashFile "sha256" DIR/empty
builtins.hashFile "sha256" { outPath = "DIR/file"; }
builtins.hashFile "sha256" { __toString = s: "DIR/file"; }
builtins.hashFile "sha256" { __toString = s: DIR/file; }
builtins.import DIR/file
builtins.import DIR/none
builtins.import DIR
builtins.import DIR/nul
builtins.import DIR/link
builtins.import DIR/abs
builtins.import DIR/dangle
builtins.import DIR/loop
builtins.import DIR/loop/x
builtins.import DIR/deep
builtins.import DIR/deep/x.nix
builtins.import DIR/linknix
builtins.import DIR/file/x
builtins.import "DIR/file/"
builtins.import "DIR/deep/"
builtins.import "DIR/deep/."
builtins.import "DIR/deep/.."
builtins.import "DIR//file"
builtins.import "DIR/"
builtins.import "DIR/none/"
builtins.import "file"
builtins.import "./file"
builtins.import ""
builtins.import "/"
builtins.import "DIR/dangle/"
builtins.import "DIR/loop/"
builtins.import DIR/bad.nix
builtins.import DIR/undefined.nix
builtins.import DIR/one.nix
builtins.import DIR/rel.nix
builtins.import DIR/sub
builtins.import DIR/empty
builtins.import { outPath = "DIR/file"; }
builtins.import { __toString = s: "DIR/file"; }
builtins.import { __toString = s: DIR/file; }
builtins.toString DIR/file
builtins.toString DIR/none
builtins.toString DIR
builtins.toString DIR/nul
builtins.toString DIR/link
builtins.toString DIR/abs
builtins.toString DIR/dangle
builtins.toString DIR/loop
builtins.toString DIR/loop/x
builtins.toString DIR/deep
builtins.toString DIR/deep/x.nix
builtins.toString DIR/linknix
builtins.toString DIR/file/x
builtins.toString "DIR/file/"
builtins.toString "DIR/deep/"
builtins.toString "DIR/deep/."
builtins.toString "DIR/deep/.."
builtins.toString "DIR//file"
builtins.toString "DIR/"
builtins.toString "DIR/none/"
builtins.toString "file"
builtins.toString "./file"
builtins.toString ""
builtins.toString "/"
builtins.toString "DIR/dangle/"
builtins.toString "DIR/loop/"
builtins.toString DIR/bad.nix
builtins.toString DIR/undefined.nix
builtins.toString DIR/one.nix
builtins.toString DIR/rel.nix
builtins.toString DIR/sub
builtins.toString DIR/empty
builtins.toString { outPath = "DIR/file"; }
builtins.toString { __toString = s: "DIR/file"; }
builtins.toString { __toString = s: DIR/file; }
builtins.baseNameOf DIR/file
builtins.baseNameOf DIR/none
builtins.baseNameOf DIR
builtins.baseNameOf DIR/nul
builtins.baseNameOf DIR/link
builtins.baseNameOf DIR/abs
builtins.baseNameOf DIR/dangle
builtins.baseNameOf DIR/loop
builtins.baseNameOf DIR/loop/x
builtins.baseNameOf DIR/deep
builtins.baseNameOf DIR/deep/x.nix
builtins.baseNameOf DIR/linknix
builtins.baseNameOf DIR/file/x
builtins.baseNameOf "DIR/file/"
builtins.baseNameOf "DIR/deep/"
builtins.baseNameOf "DIR/deep/."
builtins.baseNameOf "DIR/deep/.."
builtins.baseNameOf "DIR//file"
builtins.baseNameOf "DIR/"
builtins.baseNameOf "DIR/none/"
builtins.baseNameOf "file"
builtins.baseNameOf "./file"
builtins.baseNameOf ""
builtins.baseNameOf "/"
builtins.baseNameOf "DIR/dangle/"
builtins.baseNameOf "DIR/loop/"
builtins.baseNameOf DIR/bad.nix
builtins.baseNameOf DIR/undefined.nix
builtins.baseNameOf DIR/one.nix
builtins.baseNameOf DIR/rel.nix
builtins.baseNameOf DIR/sub
builtins.baseNameOf DIR/empty
builtins.baseNameOf { outPath = "DIR/file"; }
builtins.baseNameOf { __toString = s: "DIR/file"; }
builtins.baseNameOf { __toString = s: DIR/file; }
builtins.dirOf DIR/file
builtins.dirOf DIR/none
builtins.dirOf DIR
builtins.dirOf DIR/nul
builtins.dirOf DIR/link
builtins.dirOf DIR/abs
builtins.dirOf DIR/dangle
builtins.dirOf DIR/loop
builtins.dirOf DIR/loop/x
builtins.dirOf DIR/deep
builtins.dirOf DIR/deep/x.nix
builtins.dirOf DIR/linknix
builtins.dirOf DIR/file/x
builtins.dirOf "DIR/file/"
builtins.dirOf "DIR/deep/"
builtins.dirOf "DIR/deep/."
builtins.dirOf "DIR/deep/.."
builtins.dirOf "DIR//file"
builtins.dirOf "DIR/"
builtins.dirOf "DIR/none/"
builtins.dirOf "file"
builtins.dirOf "./file"
builtins.dirOf ""
builtins.dirOf "/"
builtins.dirOf "DIR/dangle/"
builtins.dirOf "DIR/loop/"
builtins.dirOf DIR/bad.nix
builtins.dirOf DIR/undefined.nix
builtins.dirOf DIR/one.nix
builtins.dirOf DIR/rel.nix
builtins.dirOf DIR/sub
builtins.dirOf DIR/empty
builtins.dirOf { outPath = "DIR/file"; }
builtins.dirOf { __toString = s: "DIR/file"; }
builtins.dirOf { __toString = s: DIR/file; }
builtins.tryEval <missing>
builtins.typeOf <nix/fetchurl.nix>
builtins.findFile [ { prefix = "x"; path = "DIR"; } ] "x/file"
builtins.findFile [ { prefix = "x"; path = "DIR"; } ] "y"
builtins.findFile [ { path = "DIR"; } ] "file"
builtins.findFile [ { path = DIR; } ] "none"
builtins.findFile [ { path = 1; } ] "none"
builtins.path { path = DIR/file; }
builtins.path { path = DIR/file; name = "n"; }
builtins.path { path = DIR/file; recursive = false; }
builtins.path { path = DIR/deep; }
builtins.path { path = DIR/link; }
builtins.path { path = DIR/dangle; }
builtins.path { path = DIR/none; }
builtins.path { }
builtins.path { path = DIR/file; x = 1; }
builtins.path { path = DIR/file; name = "a b"; }
builtins.path { path = DIR/file; filter = 1; }
builtins.path { path = DIR/file; sha256 = ""; }
builtins.path { path = DIR/file; sha256 = "x"; }
builtins.path { path = DIR/sub; filter = p: t: 1; }
builtins.path { path = DIR/sub; filter = p: t: baseNameOf p != "real"; }
builtins.path { path = DIR/file; recursive = 1; }
builtins.filterSource (p: t: throw "${toString p} ${t}") DIR/sub
builtins.filterSource (p: t: throw p) DIR/file
builtins.filterSource (p: t: true) DIR/sub
"${DIR/file}"
"${DIR/none}"
"${DIR/a.drv}"
"${DIR/dangle}"
"${DIR/link}"
builtins.toFile "x" "${DIR/file}"
builtins.getContext (builtins.toFile "x" "${DIR/file}")
builtins.toFile "x" "${derivation { name = "d"; system = "s"; builder = "b"; }}"
builtins.storePath DIR/file
builtins.storePath "/nix/store/x"
builtins.scopedImport { x = 5; } DIR/undefined.nix
builtins.scopedImport { nope = 5; } DIR/undefined.nix
builtins.scopedImport { true = 5; } DIR/one.nix
(builtins.tryEval <nix/missing>).success
builtins.filterSource (_: _: false) /.
builtins.path { path = /.; filter = _: _: false; }
builtins.path { path = DIR/missing; recursive = false; }
builtins.path { path = DIR/missing; }
builtins.path { path = DIR/file/x; recursive = false; }
builtins.path { path = DIR/sub; recursive = false; }
builtins.path { path = DIR/file; recursive = false; sha256 = "0000000000000000000000000000000000000000000000000000"; }
builtins.path { path = DIR/file; recursive = false; }
builtins.path { path = DIR/file; name = "bad name"; sha256 = "0000000000000000000000000000000000000000000000000000"; }
import DIR/loop2
import DIR/loop
import DIR/interp.nix
builtins.typeOf (DIR/sub + "/b")
builtins.typeOf ("pre-" + DIR/file)
builtins.getContext ("pre-" + DIR/file)
builtins.getContext (DIR + "/b")
DIR + (derivation { name = "x"; system = "x"; builder = "b"; }).outPath
let p = DIR/file; s = "${p}"; in { context = builtins.getContext s; inherit s; literal = toString p; literalContext = builtins.getContext (toString p); }
