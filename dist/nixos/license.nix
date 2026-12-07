# capsule's licence, as Nix describes one. It is source available, not free
# software, and says so: each version becomes Apache 2.0 two years after its
# release. Nix refuses a package marked this way until the user allows it;
# capsule's flake allows its own two packages (see flake.nix), so nobody who
# uses the flake is asked.
{
  fullName = "Functional Source License, Version 1.1, ALv2 Future License";
  shortName = "FSL-1.1-ALv2";
  spdxId = "FSL-1.1-ALv2";
  url = "https://fsl.software/";
  free = false;
  redistributable = true;
}
