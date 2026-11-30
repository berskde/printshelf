# Gridfinity geometry reference

The checker compares each mesh instance with the standard bin profile from Gridfinity Rebuilt 2.0.0, commit `910e22d8607fd7f5f51ad5e5cbc5287a76810bfd`. It reads the units from the 3MF file and applies the component and build transforms in the order specified by 3MF. Before taking measurements, it aligns the geometry with the transformed object plane and the edges of the feet. The measurements retain the physical scale of the instance. [Gridfinity Rebuilt 2.0.0 release](https://github.com/kennetek/gridfinity-rebuilt-openscad/releases/tag/2.0.0)

| Feature | Measurement |
| --- | --- |
| Feet | The checker samples cross-sections from Z = 0.04 to 4.70 mm. The lower 45° chamfer widens the foot by 0.8 mm on each side. The straight wall extends to Z = 2.6 mm, followed by the upper chamfer up to Z = 4.75 mm. The corner radius increases from 0.8 to 3.75 mm. A standard foot is 41.5 mm wide at the top, and adjacent foot centers are 42 mm apart. |
| Half grid | With `half_grid` enabled, Rebuilt uses a 21 mm pitch and a 0.5 mm gap. Six feet arranged in three columns and two rows cover 1.5 × 1 Gridfinity units. |
| Quarter grid | Quarter-grid bins divide the grid by four: a 10.5 mm pitch with the same base profile and 0.5 mm gap. Three feet in one row cover 0.75 × 0.25 Gridfinity units. Rebuilt 2.0.0 has no switch for it; the fixture divides the grid by four instead of two. |
| Mounting holes | Screw holes, magnet pockets, threaded holes and the hollow Lite base introduce extra contours in a cross-section. On Refined bins, the side-loading magnet channels interrupt the perimeter. Between Z = 0.4 and 2.3 mm, the checker also measures the 5.86 mm wide magnet channel and the 2.5 mm wide ejector channel. Individual openings at the outer corners are allowed. |
| Height | One unit of grid height (1 U) is 7 mm. Continuous perimeter contours near the outer walls establish the reference height. The checker measures the entire mesh to report the overall height separately. Rebuilt also supports custom heights in millimeters. If the height falls outside the tolerance for a whole number of U, the report gives the measured value. |
| Stacking lip | The inner profile starts with a slope over a height of 0.7 mm, rises vertically for 1.8 mm, then slopes outward. Rebuilt rounds the nominal 4.4 mm high tip with a 0.6 mm radius. The exported 3 U bin measures 24.547928 mm including the lip. Eleven cross-sections between 0.08 and 3.50 mm above the nominal grid height check the inner and outer perimeters, including the rounded corners. For a bin without a lip, an additional cross-section just above the top edge checks whether the wall continues upward. |

The reference dimensions come from the Rebuilt source files. [standard.scad](https://github.com/kennetek/gridfinity-rebuilt-openscad/blob/2.0.0/src/core/standard.scad), [base.scad](https://github.com/kennetek/gridfinity-rebuilt-openscad/blob/2.0.0/src/core/base.scad), [gridfinity-rebuilt-holes.scad](https://github.com/kennetek/gridfinity-rebuilt-openscad/blob/2.0.0/src/core/gridfinity-rebuilt-holes.scad), [wall.scad](https://github.com/kennetek/gridfinity-rebuilt-openscad/blob/2.0.0/src/core/wall.scad)

## Tolerance

The ±0.12 mm tolerance applies to measurements of the digital model. Rebuilt uses a 0.02 mm overlap between solids. The height of the rounded lip tip also varies slightly with tessellation. For a quarter circle of radius 3.75 mm approximated by four straight segments, a chord can fall up to 0.072 mm inside the ideal arc. The tolerance covers this chord error, the overlap and a further 0.02 mm for coordinate rounding. The checker measures the geometry in the file.

## Reference files and limitations

The 3MF fixtures in `testdata` were exported with OpenSCAD 2026.11.23 using the Manifold backend. Run `sh internal/rebuilt/testdata/export.sh` to reproduce their geometry. OpenSCAD may write new package UUIDs or metadata when exporting again. The tests read the files with lib3mf. They cover standard bins with and without a lip, a Lite bin with mounting holes, a threaded Refined bin, half- and quarter-grid feet, an overhang, an incorrect foot profile and a lip on only two sides. Another fixture contains two differently placed instances of a nested assembly in centimeters.

For STL files and meshes with rotations baked into their vertex coordinates, the checker assumes the local Z axis is perpendicular to the base of the feet. It accounts for arbitrary rotations in 3MF placement matrices. A clipped foot, a disconnected spiral-vase base or a separately modeled lip can provide only a partial assessment of a bin. The detail view identifies missing reference contours and top edges obscured by tool-holder geometry. Because the checker samples discrete heights, a narrow defect between two cross-sections can go undetected.

When suggesting filenames for a pair of bins with and without a lip, `BodyKey` compares which parts of the foot and interior cross-sections contain material below the lip. It accounts for the 1.2 mm vertical offset of Rebuilt's compartments in the version without a lip. The user confirms the proposed match before renaming the files.
