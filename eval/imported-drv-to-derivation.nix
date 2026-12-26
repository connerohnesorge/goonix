# What `import` gives for a .drv file, as Nix does.
attrs@{
  drvPath,
  outputs,
  name,
  ...
}:
let
  output = outputName: {
    name = outputName;
    value = common // {
      outPath = attrs.${outputName};
      inherit outputName;
    };
  };
  all = map output outputs;
  common = builtins.listToAttrs all // {
    all = map (x: x.value) all;
    inherit drvPath name;
    type = "derivation";
  };
in
(builtins.head all).value
