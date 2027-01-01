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
derivationStrict (let dep = derivationStrict { name = "mod09-dep"; system = "x86_64-linux"; builder = "/bin/sh"; }; in { name = "mod09-top"; system = "x86_64-linux"; builder = "/bin/sh"; depOut = dep.out; })
derivationStrict { name = "mod09-dep"; system = "x86_64-linux"; builder = "/bin/sh"; }
derivationStrict { name = "esc-arg-quote"; system = "x86_64-linux"; builder = "/bin/sh"; args = [ "a\"b" ]; }
derivationStrict { name = "esc-arg-bs"; system = "x86_64-linux"; builder = "/bin/sh"; args = [ "back\\slash" ]; }
derivationStrict { name = "esc-arg-nl"; system = "x86_64-linux"; builder = "/bin/sh"; args = [ "line\nbreak" ]; }
derivationStrict { name = "esc-arg-tab"; system = "x86_64-linux"; builder = "/bin/sh"; args = [ "tab\there" ]; }
derivationStrict { name = "esc-arg-cr"; system = "x86_64-linux"; builder = "/bin/sh"; args = [ "cr\rbreak" ]; }
derivationStrict { name = "esc-arg-mix"; system = "x86_64-linux"; builder = "/bin/sh"; args = [ "a\"b\nc\td" "\\" ]; }
derivationStrict { name = "esc-env-q"; system = "x86_64-linux"; builder = "/bin/sh"; FOO = "a\"b"; }
derivationStrict { name = "esc-env-mix"; system = "x86_64-linux"; builder = "/bin/sh"; FOO = "x\ny\tz"; }
derivationStrict { name = "esc-bytes"; system = "x86_64-linux"; builder = "/bin/sh"; args = [ "a\"b" "\n\t\r\\" ]; FOO = "v\"x"; }
derivationStrict { name = "esc-key"; system = "x86_64-linux"; builder = "/bin/sh"; "k\t" = "v"; }
derivationStrict { name = "na\"me"; system = "x86_64-linux"; builder = "/bin/sh"; }
derivationStrict { name = "na\\me"; system = "x86_64-linux"; builder = "/bin/sh"; }
let extends = o: f: final: let prev = f final; in prev // o final prev; gen = self: { pkg = self.cp ({ stdenv }: stdenv.mkDerivation { name = "p"; builder = "builtin:derivation"; }); cp = fn: a: gen self // { }; }; setLicense = n: super: super.${n}.overrideAttrs (o: o); mapNTA = f: ns: builtins.listToAttrs (map (n: { name = n; value = f n; }) ns); overlay = self: super: { } // (mapNTA (setLicense super) [ "pkg" ]); self = (extends overlay gen) self // { ok = 1; z = throw "forced"; }; in self.ok
derivationStrict { name = "a&b"; builder = "x"; system = "x86_64-linux"; }
derivationStrict { name = "multi-src-test"; system = "x86_64-linux"; builder = "/bin/sh"; paths = "/nix/store/aaaaaaa-foo /nix/store/bbbbbbb-bar"; }
let d = builtins.derivation { name = "lazy-strict-test"; system = "x86_64-linux"; builder = "/bin/sh"; bomb = builtins.throw "derivationStrict ran too early"; }; in d.name
let d = builtins.derivation { name = "lazy-strict-drvpath"; system = "x86_64-linux"; builder = "/bin/sh"; }; in d.drvPath
let d = builtins.derivation { name = "foo"; system = "x86_64-linux"; builder = "/bin/bash"; outputs = [ "out" "dev" ]; }; in { typeOut = builtins.typeOf d.out; hasOutPath = d ? outPath; outHasOutPath = d.out ? outPath; allLen = builtins.length d.all; }
let d = builtins.derivation { name = "foo"; system = "x86_64-linux"; builder = "/bin/bash"; shell = "/bin/bash"; }; in { hasShell = d ? shell; shell = d.shell or "missing"; envShell = d.env.shell or "missing"; }
derivationStrict { name = "rung09-dep"; system = "x86_64-linux"; builder = "/bin/sh"; }
derivationStrict { name = "rung05-empty"; system = "x86_64-linux"; builder = "/bin/sh"; __ignoreNulls = true; skip = null; empty = ""; keep = "yes"; }
derivationStrict { name = "rung01-minimal"; system = "x86_64-linux"; builder = "/bin/sh"; }
derivationStrict { name = "rung02-args"; system = "x86_64-linux"; builder = "/bin/sh"; args = [ "-c" "echo ok" ]; }
derivationStrict { name = "rung03-env"; system = "x86_64-linux"; builder = "/bin/sh"; FOO = "bar"; count = 42; }
derivationStrict { name = "rung04-multi"; system = "x86_64-linux"; builder = "/bin/sh"; outputs = [ "out" "dev" ]; }
derivationStrict { name = "rung05-null"; system = "x86_64-linux"; builder = "/bin/sh"; __ignoreNulls = true; skip = null; keep = "yes"; }
derivationStrict { name = "rung06-coerce"; system = "x86_64-linux"; builder = "/bin/sh"; b = true; i = 7; lst = [ "a" "b" ]; }
derivationStrict { name = "rung08-tofile"; system = "x86_64-linux"; builder = "/bin/sh"; doc = builtins.toFile "rung08-doc" "hello store"; }
derivationStrict (let dep = derivationStrict { name = "rung09-dep"; system = "x86_64-linux"; builder = "/bin/sh"; }; in { name = "rung09-top"; system = "x86_64-linux"; builder = "/bin/sh"; depOut = dep.out; })
derivationStrict { name = "rung10-fixed"; system = "x86_64-linux"; builder = "builtin:fetchurl"; outputHashAlgo = "sha256"; outputHash = "sha256-AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="; outputHashMode = "flat"; }
derivationStrict { name = "goonix-test"; system = "x86_64-linux"; builder = "bash"; args = [ "-c" "echo ok" ]; }
let stdenv = builtins.derivation { name = "s"; system = "x86_64-linux"; builder = "b"; shell = "/bin/sh"; } // { overrides = self: super: { boot = true; }; cc = { isGNU = true; }; hasCC = true; }; args = { stdenv = stdenv; }; merged = args // { stdenv = args.stdenv // { __bootPackages = { }; }; }; in { hasOnArgs = args.stdenv ? overrides; hasOnMerged = merged.stdenv ? overrides; ccStillSet = merged.stdenv.cc.isGNU or false; ccNotNull = merged.stdenv.cc != null; }
derivationStrict { name = "pkg-config-0.29.2.tar.gz"; system = "builtin"; builder = "builtin:fetchurl"; url = "https://pkg-config.freedesktop.org/releases/pkg-config-0.29.2.tar.gz"; urls = [ "https://pkg-config.freedesktop.org/releases/pkg-config-0.29.2.tar.gz" ]; outputHash = "14fmwzki1rlz8bs2p810lk6jqdxsk966d8drgsjmi54cd00rrikg"; outputHashAlgo = "sha256"; outputHashMode = "flat"; preferLocalBuild = true; impureEnvVars = [ "http_proxy" "https_proxy" "ftp_proxy" "all_proxy" "no_proxy" ]; }
let s = builtins.derivation { name = "stdenv-test"; system = "x86_64-linux"; builder = "/bin/sh"; shell = "/bin/sh"; } // { overrides = self: super: { bootGlibc = super.glibc or null; }; hasCC = false; cc = null; }; in { hasOverrides = s ? overrides; isFunction = builtins.isFunction (s.overrides or null); }
derivationStrict { __structuredAttrs = true; name = "structured-attrs-oracle"; system = "x86_64-linux"; builder = "/bin/sh"; nested = { foo = 1; bar = [ "a" null ]; inner = { x = true; }; }; }
derivationStrict { __structuredAttrs = true; name = "structured-attrs-checks"; system = "x86_64-linux"; builder = "/bin/sh"; outputs = [ "out" "dev" ]; outputChecks = { out = { maxSize = 10; allowedReferences = [ ]; }; }; unsafeDiscardReferences = { out = false; dev = true; }; greeting = "hi"; }
(derivationStrict { __structuredAttrs = true; name = "structured-attrs-oracle"; system = "x86_64-linux"; builder = "/bin/sh"; nested = { foo = 1; bar = [ "a" null ]; inner = { x = true; }; }; }).out
(derivationStrict { __structuredAttrs = true; name = "structured-attrs-checks"; system = "x86_64-linux"; builder = "/bin/sh"; outputs = [ "out" "dev" ]; outputChecks = { out = { maxSize = 10; allowedReferences = [ ]; }; }; unsafeDiscardReferences = { out = false; dev = true; }; greeting = "hi"; }).out
(derivation { name = "sa"; system = "x86_64-linux"; builder = "/bin/sh"; __structuredAttrs = true; allowedReferences = [ ]; }).drvPath
let d = import <nix/fetchurl.nix> { url = "https://ftpmirror.gnu.org/bison/bison-3.8.2.tar.gz"; hash = "sha256-BsnhO99+sk1M62tZIFpPZ8LH5yExGWREMP6C+9FKCrs="; }; in [ d.drvPath d.outputHashAlgo d.builder d.system ]
