// Acceptance fixtures derived from the unmodified 2 × 1, 3 U reference.
if (defect == "two-sides") {
    difference() {
        import("bin-true.3mf");
        // Trim the upper profiles of both short ends back to the grid plane.
        for (side = [-1, 1])
            translate([side * 44, 0, 26])
                cube([11, 60, 10], center=true);
    }
} else if (defect == "square-feet") {
    union() {
        import("bin-false.3mf");
        for (x = [-21, 21])
            translate([x, 0, 2.4])
                cube([37, 37, 4.8], center=true);
    }
} else if (defect == "overhang") {
    union() {
        import("bin-false.3mf");
        translate([39, 0, 18])
            cube([22, 8, 4], center=true);
    }
}
