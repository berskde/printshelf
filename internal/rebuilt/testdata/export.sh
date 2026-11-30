#!/bin/sh
# Rebuild acceptance geometries from fixed Rebuilt source and its submodules.
set -eu
here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
src=$(mktemp -d)
trap 'rm -rf "$src"' EXIT
git clone -q --branch 2.0.0 --depth 1 --recurse-submodules https://github.com/kennetek/gridfinity-rebuilt-openscad "$src"
[ "$(git -C "$src" rev-parse HEAD)" = 910e22d8607fd7f5f51ad5e5cbc5287a76810bfd ]
bin="$src/gridfinity-rebuilt-bins.scad"
for lip in true false; do
    openscad --backend Manifold -o "$here/bin-$lip.3mf" -D gridx=2 -D gridy=1 -D gridz=3 -D include_lip=$lip -D refined_holes=false "$bin"
done
for defect in two-sides square-feet overhang; do
    openscad --backend Manifold -o "$here/$defect.3mf" -D "defect=\"$defect\"" "$here/defects.scad"
done
openscad --backend Manifold -o "$here/half-grid.3mf" -D gridx=3 -D gridy=2 -D gridz=3 -D half_grid=true -D refined_holes=false "$bin"
# Rebuilt 2.0.0 has no quarter-grid switch. Divide its grid by four instead of two.
sed 's#GRID_DIMENSIONS_MM / (half_grid ? 2 : 1)#GRID_DIMENSIONS_MM / (half_grid ? 4 : 1)#' "$bin" > "$src/quarter-grid.scad"
openscad --backend Manifold -o "$here/quarter-grid.3mf" -D gridx=3 -D gridy=1 -D gridz=3 -D half_grid=true -D refined_holes=false "$src/quarter-grid.scad"
openscad --backend Manifold -o "$here/refined.3mf" -D gridx=1 -D gridy=1 -D gridz=2 -D enable_thumbscrew=true "$bin"
openscad --backend Manifold -o "$here/lite-magnets.3mf" -D gridx=1 -D gridy=1 -D gridz=3 -D divx=1 -D divy=1 "$src/gridfinity-rebuilt-lite.scad"
python3 "$here/assemblies.py"
