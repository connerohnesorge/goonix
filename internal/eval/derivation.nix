drvAttrs @ { outputs ? [ "out" ], ... }:
let
  strict = derivationStrict drvAttrs;

  # What all outputs share.
  common = drvAttrs // builtins.listToAttrs results //
    {
      all = map (output: output.value) results;
      inherit drvAttrs;
    };

  results = map (outputName: {
      name = outputName;
      value = common // {
        outPath = builtins.getAttr outputName strict;
        drvPath = strict.drvPath;
        type = "derivation";
        inherit outputName;
      };
    }) outputs;
in
(builtins.head results).value
