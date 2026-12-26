# See TestStorePathsMatchNix. src is a directory in the store, and drv makes a
# derivation. Building is not possible here.
src
builtins.pathExists "${src}/a"
builtins.pathExists "${src}/nope"
builtins.readFile "${src}/a"
builtins.readFile "${src}/l"
builtins.readDir "${src}"
builtins.readDir "${src}/sub"
builtins.hashFile "sha256" "${src}/a"
builtins.readFileType "${src}/l"
builtins.readFileType "${src}/sub"
import src
import "${src}"
builtins.path { path = "${src}/sub"; name = "sub"; }
builtins.path { path = "${src}/a"; recursive = false; }
builtins.filterSource (p: t: baseNameOf p != "a") "${src}"
builtins.storePath src
builtins.getContext (builtins.storePath "${src}/sub/b")
builtins.storePath "/nix/store/0000000000000000000000000000000z-x"
builtins.storePath "/nix/store/00000000000000000000000000000000-x"
builtins.storePath (drv "unbuilt" { })
builtins.storePath (drv "unbuilt" { }).drvPath
builtins.appendContext "x" { "/nix/store/0000000000000000000000000000000z-x" = { path = true; }; }
builtins.appendContext "x" { "/nix/store/00000000000000000000000000000000-x" = { outputs = [ ]; }; }
builtins.appendContext "x" { ${builtins.unsafeDiscardStringContext src} = { path = true; }; }
(drv "y" { a = builtins.storePath src; }).drvPath
(drv "y" { a = (drv "x" { a = builtins.storePath src; }).drvPath; }).drvPath
(drv "y" { a = (drv "x" { a = builtins.toFile "goonix-ref" "${src}"; }).drvPath; }).drvPath
(drv "y" { a = (drv "x" { a = builtins.storePath (builtins.toFile "goonix-ref" "${src}"); }).drvPath; }).drvPath
builtins.toFile "goonix-a.drv" "b"
builtins.path { path = "${src}/a"; name = "goonix-a.drv"; }
builtins.pathExists "${builtins.toFile "goonix-file" "x"}"
builtins.pathExists "${builtins.toFile "goonix-file" "x"}/y"
builtins.readFile (builtins.toFile "goonix-file" "x")
import (builtins.toFile "goonix-file.nix" "1 + 1")
builtins.readFile (drv "d" { }).drvPath
builtins.pathExists (drv "d" { }).drvPath
let out = builtins.unsafeDiscardStringContext (drv "v" { }).outPath; in builtins.toFile "goonix-w.drv" ''Derive([("out","${out}","","")],[],[],"s","b",[],[("out","${out}")])''
let out = builtins.unsafeDiscardStringContext (drv "v" { }).outPath; in builtins.toFile "goonix-v.drv" ''Derive([("out","${out}","","")],[],[],"s","b",[],[("builder","b"),("name","goonix-v"),("out","${out}"),("system","s")])''
let out = builtins.unsafeDiscardStringContext (drv "v" { }).outPath; in builtins.toFile "goonix-v.drv" ''Derive([("out","${out}","","")],[],[],"s","b",[],[("builder","b"),("name","goonix-v"),("system","s")])''
let out = builtins.unsafeDiscardStringContext (drv "v" { }).outPath; in builtins.toFile "goonix-v.drv" ''Derive([("out","${out}","r:sha256","e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855")],[],[],"s","b",[],[("out","${out}")])''
(drv "y" { a = builtins.appendContext "x" { ${builtins.unsafeDiscardStringContext (drv "x" { }).drvPath} = { outputs = [ "nope" ]; }; }; }).drvPath
builtins.scopedImport { a = 1; } (builtins.toFile "goonix-file.nix" "a")
builtins.toFile "goonix-x.drv" ''Derive([("dev","/nix/store/00000000000000000000000000000000-x","r:sha256","e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855")],[],[],"s","b",[],[])''
builtins.toFile "goonix-x.drv" ''Derive([("dev","/nix/store/00000000000000000000000000000000-x","r:sha256","e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"),("out","/nix/store/00000000000000000000000000000000-x","r:sha256","e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855")],[],[],"s","b",[],[])''
builtins.toFile "goonix-x.drv" ''Derive([("dev","/nix/store/00000000000000000000000000000000-x","",""),("out","/nix/store/00000000000000000000000000000000-x","r:sha256","e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855")],[],[],"s","b",[],[])''
