# Derivations and string contexts.
let d = (derivation { name = "n"; system = "s"; builder = "b";  }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "s"; builder = "b"; args = [ ]; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "s"; builder = "b"; args = [ 1 null true [ "x" ] ]; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "s"; builder = "b"; args = 1; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "s"; builder = "b"; x = 1; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "s"; builder = "b"; x = null; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "s"; builder = "b"; x = null; __ignoreNulls = true; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "s"; builder = "b"; x = 1.5; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "s"; builder = "b"; x = [ 1 2 ]; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "s"; builder = "b"; x = { }; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "s"; builder = "b"; x = x: x; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "s"; builder = "b"; outputs = [ "out" "dev" ]; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "s"; builder = "b"; outputs = [ "dev" ]; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "s"; builder = "b"; outputs = [ ]; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "s"; builder = "b"; outputs = [ "out" "out" ]; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "s"; builder = "b"; outputs = [ "drvPath" ]; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "s"; builder = "b"; outputs = [ "a b" ]; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "s"; builder = "b"; outputs = [ 1 ]; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "s"; builder = "b"; outputs = "out"; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "s"; builder = "b"; outputs = null; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "s"; builder = "b"; __structuredAttrs = true; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "s"; builder = "b"; __structuredAttrs = 1; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "s"; builder = "b"; __structuredAttrs = false; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "s"; builder = "b"; __structuredAttrs = true; x = { a = [ 1 null 1.5 true ]; }; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "s"; builder = "b"; __structuredAttrs = true; x = x: x; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "s"; builder = "b"; __structuredAttrs = true; outputs = [ "out" "dev" ]; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "s"; builder = "b"; __structuredAttrs = true; outputs = "out"; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "s"; builder = "b"; __structuredAttrs = true; outputs = [ ]; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "s"; builder = "b"; __structuredAttrs = true; outputs = [ "a" "a" ]; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "s"; builder = "b"; __structuredAttrs = true; args = [ 1 ]; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "s"; builder = "b"; __structuredAttrs = true; x = null; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "s"; builder = "b"; __structuredAttrs = true; __ignoreNulls = true; x = null; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "s"; builder = "b"; __ignoreNulls = 1; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "s"; builder = "b"; outputHash = ""; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "s"; builder = "b"; outputHash = ""; outputHashAlgo = "sha256"; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "s"; builder = "b"; outputHash = null; outputHashAlgo = "sha256"; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "s"; builder = "b"; outputHash = null; outputHashAlgo = "sha256"; __structuredAttrs = true; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "s"; builder = "b"; outputHash = "abc"; outputHashAlgo = "sha256"; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "s"; builder = "b"; outputHash = "sha256-abc="; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "s"; builder = "b"; outputHash = "sha256-AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "s"; builder = "b"; outputHash = "sha256-AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="; outputHashAlgo = "sha1"; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "s"; builder = "b"; outputHash = "sha256-AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="; outputHashAlgo = "nope"; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "s"; builder = "b"; outputHash = "0000000000000000000000000000000000000000000000000000"; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "s"; builder = "b"; outputHash = "0000000000000000000000000000000000000000000000000000"; outputHashAlgo = "sha256"; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "s"; builder = "b"; outputHash = "sha256-AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="; outputHashMode = "recursive"; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "s"; builder = "b"; outputHash = "sha256-AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="; outputHashMode = "nar"; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "s"; builder = "b"; outputHash = "sha256-AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="; outputHashMode = "flat"; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "s"; builder = "b"; outputHash = "sha256-AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="; outputHashMode = ""; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "s"; builder = "b"; outputHash = "sha256-AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="; outputHashMode = "x"; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "s"; builder = "b"; outputHash = "sha256-AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="; outputs = [ "a" ]; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "s"; builder = "b"; outputHashMode = ""; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "s"; builder = "b"; outputHashMode = "flat"; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "s"; builder = "b"; outputHashMode = "text"; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "s"; builder = "b"; outputHashMode = "git"; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "s"; builder = "b"; __contentAddressed = true; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "s"; builder = "b"; __contentAddressed = false; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "s"; builder = "b"; __contentAddressed = 1; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "s"; builder = "b"; __impure = true; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "s"; builder = "b"; __impure = false; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "s"; builder = "b"; outputHashAlgo = "nope"; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "s"; builder = "b"; __structuredAttrs = true; outputHashMode = "x"; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "s"; builder = "b"; __structuredAttrs = true; outputHash = "sha256-AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "s"; builder = "b"; x = "\t\"\\\n"; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "s"; builder = "b"; x = "é"; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "s"; builder = "b"; __structuredAttrs = true; x = "é\t\""; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "s"; builder = "b"; x = derivation { name = "m"; system = "s"; builder = "b"; }; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "s"; builder = "b"; x = (derivation { name = "m"; system = "s"; builder = "b"; }).drvPath; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "s"; builder = "b"; __structuredAttrs = true; x = derivation { name = "m"; system = "s"; builder = "b"; }; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "s"; builder = "b"; x = DIR/file; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "s"; builder = "b"; __structuredAttrs = true; x = DIR/file; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "s"; builder = "b"; x = DIR/none; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "s"; builder = "b"; x = throw "X"; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "s"; builder = "b"; meta = throw "X"; }); in [ d.drvPath d.outPath ]
(derivation { }).drvPath
derivationStrict { }
(derivation { name = "n"; }).drvPath
derivationStrict { name = "n"; }
(derivation { name = "n"; builder = "b"; }).drvPath
derivationStrict { name = "n"; builder = "b"; }
(derivation { name = "n"; system = "s"; }).drvPath
derivationStrict { name = "n"; system = "s"; }
(derivation { name = ""; system = "s"; builder = "b"; }).drvPath
derivationStrict { name = ""; system = "s"; builder = "b"; }
(derivation { name = 1; system = "s"; builder = "b"; }).drvPath
derivationStrict { name = 1; system = "s"; builder = "b"; }
(derivation { name = "a b"; system = "s"; builder = "b"; }).drvPath
derivationStrict { name = "a b"; system = "s"; builder = "b"; }
(derivation { name = ".."; system = "s"; builder = "b"; }).drvPath
derivationStrict { name = ".."; system = "s"; builder = "b"; }
(derivation { name = "..-x"; system = "s"; builder = "b"; }).drvPath
derivationStrict { name = "..-x"; system = "s"; builder = "b"; }
(derivation { name = "x.drv"; system = "s"; builder = "b"; }).drvPath
derivationStrict { name = "x.drv"; system = "s"; builder = "b"; }
(derivation { name = "é"; system = "s"; builder = "b"; }).drvPath
derivationStrict { name = "é"; system = "s"; builder = "b"; }
(derivation { name = "n"; system = ""; builder = "b"; }).drvPath
derivationStrict { name = "n"; system = ""; builder = "b"; }
(derivation { name = "n"; system = "s"; builder = ""; }).drvPath
derivationStrict { name = "n"; system = "s"; builder = ""; }
(derivation { name = "n"; system = 1; builder = "b"; }).drvPath
derivationStrict { name = "n"; system = 1; builder = "b"; }
(derivation { name = "n"; system = "s"; builder = 1; }).drvPath
derivationStrict { name = "n"; system = "s"; builder = 1; }
(derivation { name = "n"; system = 1; builder = "b"; __structuredAttrs = true; }).drvPath
derivationStrict { name = "n"; system = 1; builder = "b"; __structuredAttrs = true; }
(derivation { name = "n"; system = "s"; builder = 1; __structuredAttrs = true; }).drvPath
derivationStrict { name = "n"; system = "s"; builder = 1; __structuredAttrs = true; }
(derivation { name = null; __ignoreNulls = true; system = "s"; builder = "b"; }).drvPath
derivationStrict { name = null; __ignoreNulls = true; system = "s"; builder = "b"; }
(derivation { name = builtins.concatStringsSep "" (builtins.genList (x: "a") 207); system = "s"; builder = "b"; }).drvPath
derivationStrict { name = builtins.concatStringsSep "" (builtins.genList (x: "a") 207); system = "s"; builder = "b"; }
(derivation { name = builtins.concatStringsSep "" (builtins.genList (x: "a") 208); system = "s"; builder = "b"; }).drvPath
derivationStrict { name = builtins.concatStringsSep "" (builtins.genList (x: "a") 208); system = "s"; builder = "b"; }
(derivation { name = builtins.concatStringsSep "" (builtins.genList (x: "a") 212); system = "s"; builder = "b"; }).drvPath
derivationStrict { name = builtins.concatStringsSep "" (builtins.genList (x: "a") 212); system = "s"; builder = "b"; }
(derivation 1).drvPath
derivationStrict 1
let d = derivation { name = "n"; system = "s"; builder = "b"; outputs = [ "out" "dev" ]; }; in builtins.attrNames d
let d = derivation { name = "n"; system = "s"; builder = "b"; outputs = [ "out" "dev" ]; }; in d.type
let d = derivation { name = "n"; system = "s"; builder = "b"; outputs = [ "out" "dev" ]; }; in d.outputName
let d = derivation { name = "n"; system = "s"; builder = "b"; outputs = [ "out" "dev" ]; }; in d.dev.outputName
let d = derivation { name = "n"; system = "s"; builder = "b"; outputs = [ "out" "dev" ]; }; in d.dev.outPath
let d = derivation { name = "n"; system = "s"; builder = "b"; outputs = [ "out" "dev" ]; }; in d.drvAttrs
let d = derivation { name = "n"; system = "s"; builder = "b"; outputs = [ "out" "dev" ]; }; in d == d.out
let d = derivation { name = "n"; system = "s"; builder = "b"; outputs = [ "out" "dev" ]; }; in d == d.dev
let d = derivation { name = "n"; system = "s"; builder = "b"; outputs = [ "out" "dev" ]; }; in d.all == [ d.out d.dev ]
let d = derivation { name = "n"; system = "s"; builder = "b"; outputs = [ "out" "dev" ]; }; in builtins.getContext d.outPath
let d = derivation { name = "n"; system = "s"; builder = "b"; outputs = [ "out" "dev" ]; }; in builtins.getContext d.dev.outPath
let d = derivation { name = "n"; system = "s"; builder = "b"; outputs = [ "out" "dev" ]; }; in builtins.getContext d.drvPath
let d = derivation { name = "n"; system = "s"; builder = "b"; outputs = [ "out" "dev" ]; }; in builtins.getContext "${d}${d.dev}${d.drvPath}"
let d = derivation { name = "n"; system = "s"; builder = "b"; outputs = [ "out" "dev" ]; }; in builtins.hasContext "${d}"
let d = derivation { name = "n"; system = "s"; builder = "b"; outputs = [ "out" "dev" ]; }; in builtins.unsafeDiscardStringContext d.drvPath
let d = derivation { name = "n"; system = "s"; builder = "b"; outputs = [ "out" "dev" ]; }; in builtins.getContext (builtins.unsafeDiscardOutputDependency d.drvPath)
let d = derivation { name = "n"; system = "s"; builder = "b"; outputs = [ "out" "dev" ]; }; in builtins.getContext (builtins.addDrvOutputDependencies (builtins.unsafeDiscardOutputDependency d.drvPath))
let d = derivation { name = "n"; system = "s"; builder = "b"; outputs = [ "out" "dev" ]; }; in builtins.addDrvOutputDependencies d.outPath
let d = derivation { name = "n"; system = "s"; builder = "b"; outputs = [ "out" "dev" ]; }; in builtins.addDrvOutputDependencies "x"
let d = derivation { name = "n"; system = "s"; builder = "b"; outputs = [ "out" "dev" ]; }; in builtins.toFile "x" "${d}"
let d = derivation { name = "n"; system = "s"; builder = "b"; outputs = [ "out" "dev" ]; }; in builtins.toFile "x" d.drvPath
let d = derivation { name = "n"; system = "s"; builder = "b"; outputs = [ "out" "dev" ]; }; in "${d}/x"
let d = derivation { name = "n"; system = "s"; builder = "b"; outputs = [ "out" "dev" ]; }; in d + "/x"
let d = derivation { name = "n"; system = "s"; builder = "b"; outputs = [ "out" "dev" ]; }; in builtins.substring 0 0 "${d}"
let d = derivation { name = "n"; system = "s"; builder = "b"; outputs = [ "out" "dev" ]; }; in builtins.getContext (builtins.substring 0 0 "${d}")
let d = derivation { name = "n"; system = "s"; builder = "b"; outputs = [ "out" "dev" ]; }; in builtins.getContext (builtins.replaceStrings [ "x" ] [ "${d}" ] "abc")
let d = derivation { name = "n"; system = "s"; builder = "b"; outputs = [ "out" "dev" ]; }; in builtins.getContext (builtins.replaceStrings [ "b" ] [ "${d}" ] "abc")
let d = derivation { name = "n"; system = "s"; builder = "b"; outputs = [ "out" "dev" ]; }; in builtins.getAttr "${d}" { }
let d = derivation { name = "n"; system = "s"; builder = "b"; outputs = [ "out" "dev" ]; }; in { "${d}" = 1; }
let d = derivation { name = "n"; system = "s"; builder = "b"; outputs = [ "out" "dev" ]; }; in builtins.hashString "md5" "${d}"
let d = derivation { name = "n"; system = "s"; builder = "b"; outputs = [ "out" "dev" ]; }; in builtins.match "(.*)" "${d}"
let d = derivation { name = "n"; system = "s"; builder = "b"; outputs = [ "out" "dev" ]; }; in builtins.getContext (builtins.head (builtins.match "(.*)" "${d}"))
let d = derivation { name = "n"; system = "s"; builder = "b"; outputs = [ "out" "dev" ]; }; in builtins.fromJSON "\"${d}\""
let d = derivation { name = "n"; system = "s"; builder = "b"; outputs = [ "out" "dev" ]; }; in builtins.getContext (builtins.toJSON d)
let d = derivation { name = "n"; system = "s"; builder = "b"; outputs = [ "out" "dev" ]; }; in builtins.toJSON d
let d = derivation { name = "n"; system = "s"; builder = "b"; outputs = [ "out" "dev" ]; }; in builtins.toXML { inherit (d) outPath; }
let d = derivation { name = "n"; system = "s"; builder = "b"; outputs = [ "out" "dev" ]; }; in builtins.appendContext "x" (builtins.getContext "${d}")
let d = derivation { name = "n"; system = "s"; builder = "b"; outputs = [ "out" "dev" ]; }; in builtins.getContext (builtins.appendContext "x" (builtins.getContext "${d}${d.drvPath}"))
let d = derivation { name = "n"; system = "s"; builder = "b"; outputs = [ "out" "dev" ]; }; in builtins.functionArgs derivation
let d = derivation { name = "n"; system = "s"; builder = "b"; outputs = [ "out" "dev" ]; }; in builtins.unsafeGetAttrPos "drvPath" d
let d = derivation { name = "n"; system = "s"; builder = "b"; outputs = [ "out" "dev" ]; }; in builtins.parseDrvName "${d}"
let d = derivation { name = "n"; system = "s"; builder = "b"; outputs = [ "out" "dev" ]; }; in builtins.compareVersions "${d}" "1"
let d = derivation { name = "n"; system = "s"; builder = "b"; outputs = [ "out" "dev" ]; }; in builtins.placeholder "${d}"
let d = derivation { name = "n"; system = "s"; builder = "b"; outputs = [ "out" "dev" ]; }; in builtins.isFunction derivation
let d = derivation { name = "n"; system = "s"; builder = "b"; outputs = [ "out" "dev" ]; }; in builtins.typeOf derivation
let d = derivation { name = "goonix-never-instantiated"; system = "s"; builder = "b"; outputs = [ "out" "dev" ]; }; in builtins.readFile d
let d = derivation { name = "goonix-never-instantiated"; system = "s"; builder = "b"; outputs = [ "out" "dev" ]; }; in builtins.pathExists d
let d = derivation { name = "goonix-never-instantiated"; system = "s"; builder = "b"; outputs = [ "out" "dev" ]; }; in import d
builtins.appendContext "x" { a = 1; }
builtins.appendContext "x" { a = { }; }
builtins.appendContext "x" { "/nix/store/x" = { }; }
builtins.appendContext "x" { "/nix/store/00000000000000000000000000000000-x" = { }; }
builtins.appendContext "x" { "/nix/store/00000000000000000000000000000000-x" = 1; }
builtins.appendContext "x" { "/nix/store/00000000000000000000000000000000-x" = { path = true; }; }
builtins.appendContext "x" { "/nix/store/00000000000000000000000000000000-x" = { path = 1; }; }
builtins.appendContext "x" { "/nix/store/00000000000000000000000000000000-x" = { allOutputs = true; }; }
builtins.appendContext "x" { "/nix/store/00000000000000000000000000000000-x.drv" = { allOutputs = true; }; }
builtins.appendContext "x" { "/nix/store/00000000000000000000000000000000-x" = { outputs = [ "out" ]; }; }
builtins.appendContext "x" { "/nix/store/00000000000000000000000000000000-x.drv" = { outputs = [ "out" 1 ]; }; }
builtins.appendContext "x" { "/nix/store/00000000000000000000000000000000-x.drv" = { outputs = 1; }; }
(derivation { name = "n"; system = "s"; builder = "b"; outputs = [ "out" "name" ]; }).drvPath
(derivation { name = "n"; system = "s"; builder = "b"; outputs = [ "name" ]; }).outPath
(derivation { name = "n"; system = "s"; builder = "b"; outputs = [ "system" "out" ]; }).drvPath
(derivation { name = "n"; system = "s"; builder = "b"; __structuredAttrs = true; Name = 1; }).drvPath
(derivation { name = "n"; system = "s"; builder = "b"; __structuredAttrs = true; outputs = [ "__json" "out" ]; }).drvPath
(derivation { name = "n"; system = "s"; builder = "b"; __structuredAttrs = true; __json = "q"; }).drvPath
(derivation { name = "n"; system = "s"; builder = "b"; __json = "q"; }).drvPath
(derivation { name = "n"; system = "s"; builder = "b"; __json = ""; }).drvPath
(derivation { name = "n"; system = "s"; builder = "b"; outputs = [ "name" ]; outputHash = "sha256-47DEQpj8HBSa+/TImW+5JCeuQeRkm5NMpJWZG3hSuFU="; }).drvPath
let f = x: x; g = f; in (derivation { name = if [ f ] == [ g ] then "same" else "different"; system = "s"; builder = "b"; }).drvPath
derivationStrict { name = "t"; system = "x86_64-linux"; builder = "/bin/sh"; }
let d = (derivation { name = "n"; system = "x86_64-linux"; builder = "/bin/sh"; __structuredAttrs = true; outputs = [ "dev" "out" "a" ]; x.y.z = [ [ ] { } ]; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "x86_64-linux"; builder = "/bin/sh"; __structuredAttrs = true; args = [ "-c" "echo" "" ]; env = { A = "1"; B = 2; }; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "x86_64-linux"; builder = "/bin/sh"; __structuredAttrs = true; x = [ { b = 1; a = [ 2 ]; } "é" ]; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "x86_64-linux"; builder = "/bin/sh"; __structuredAttrs = true; x = -1; y = 1.0e30; z = false; "with space" = "$out"; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "x86_64-linux"; builder = "/bin/sh"; __structuredAttrs = true; x = builtins.toFile "f" "text"; y = [ (builtins.toFile "g" "more") ]; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "x86_64-linux"; builder = "/bin/sh"; __structuredAttrs = true; outputHash = "sha256-47DEQpj8HBSa+/TImW+5JCeuQeRkm5NMpJWZG3hSuFU="; outputHashMode = "recursive"; x = 1; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "x86_64-linux"; builder = "/bin/sh"; __structuredAttrs = true; exportReferencesGraph.g = [ (derivation { name = "m"; system = "s"; builder = "b"; }) ]; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "x86_64-linux"; builder = "/bin/sh"; __structuredAttrs = true; outputChecks.out.allowedReferences = [ "out" ]; x = null; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "x86_64-linux"; builder = "/bin/sh"; __structuredAttrs = true; passAsFile = [ "x" ]; x = "long"; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "x86_64-linux"; builder = "/bin/sh"; __structuredAttrs = true; x = { outPath = "/a"; b = throw "x"; }; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "x86_64-linux"; builder = "/bin/sh"; __structuredAttrs = true; x = { __toString = self: "s"; }; }); in [ d.drvPath d.outPath ]
let d = (derivation { name = "n"; system = "x86_64-linux"; builder = "/bin/sh"; __structuredAttrs = true; allowSubstitutes = false; preferLocalBuild = true; requiredSystemFeatures = [ "kvm" ]; }); in [ d.drvPath d.outPath ]
