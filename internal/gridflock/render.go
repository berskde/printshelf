package gridflock

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"printshelf/internal/mesh"
)

type generator struct {
	cli, script, scratch string
	params               Params
}

func vector(x, y float64) string {
	return "[" + strconv.FormatFloat(x, 'f', -1, 64) + "," + strconv.FormatFloat(y, 'f', -1, 64) + "]"
}

func (g generator) run(ctx context.Context, out string, options ...string) error {
	p := g.params
	var args []string
	for _, d := range []string{
		"plate_size=" + vector(p.Width, p.Height),
		"bed_size=" + vector(p.BedWidth, p.BedHeight),
		"alignment=" + vector(p.AlignX, p.AlignY),
		"connector_intersection_puzzle=" + strconv.FormatBool(p.Connector == "intersection" || p.Connector == "both"),
		"connector_edge_puzzle=" + strconv.FormatBool(p.Connector == "edge" || p.Connector == "both"),
		"magnets=" + strconv.FormatBool(p.Magnets),
	} {
		args = append(args, "-D", d)
	}
	return runOpenSCAD(ctx, g.cli, g.script, out, append(args, options...)...)
}

func runOpenSCAD(ctx context.Context, cli, script, out string, options ...string) error {
	args := append([]string{"--hardwarnings", "--backend=Manifold", "-o", out}, options...)
	cmd := exec.CommandContext(ctx, cli, append(args, script)...)
	cmd.Dir = filepath.Dir(script)
	hideConsole(cmd)
	log, err := cmd.CombinedOutput()
	if err != nil || strings.Contains(string(log), "ERROR:") {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("OpenSCAD (%v): %s", err, strings.TrimSpace(string(log)))
	}
	return nil
}

func (g generator) plan(ctx context.Context) ([]Segment, error) {
	out := filepath.Join(g.scratch, "layout.echo")
	// The manifest records the assembled positions for the numbered plan.
	if err := g.run(ctx, out, "-D", "printshelf_plan=true", "-D", "_segment_gap=0"); err != nil {
		return nil, err
	}
	file, err := os.Open(out)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	segments := []Segment{}
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "ERROR:") {
			return nil, fmt.Errorf("Aufteilung: %s", line)
		}
		raw, found := strings.CutPrefix(line, "ECHO: PRINTSHELF = ")
		if !found {
			continue
		}
		var a []float64
		if err = json.Unmarshal([]byte(raw), &a); err != nil || len(a) != 5 || a[0] != float64(len(segments)+1) || a[3] <= 0 || a[4] <= 0 {
			return nil, fmt.Errorf("ungültige GridFlock-Aufteilung: %s", raw)
		}
		segments = append(segments, Segment{Number: int(a[0]), X: a[1], Y: a[2], Width: a[3], Height: a[4]})
	}
	if err = scanner.Err(); err != nil {
		return nil, err
	}
	if len(segments) == 0 {
		return nil, fmt.Errorf("GridFlock konnte die Grundplatte %.2f × %.2f mm bei diesem Druckbett nicht aufteilen", g.params.Width, g.params.Height)
	}
	return segments, nil
}

func (g generator) render(ctx context.Context, s *Segment, dst string) error {
	out := filepath.Join(g.scratch, "segment.3mf")
	if err := g.run(ctx, out, "-D", "printshelf_number="+strconv.Itoa(s.Number)); err != nil {
		return err
	}
	instances, err := mesh.Read(out)
	if err != nil {
		return err
	}
	if len(instances) != 1 {
		return fmt.Errorf("GridFlock hat %d statt eines Segments exportiert", len(instances))
	}
	lo, hi := mesh.Bounds(instances)
	width := float64(hi[0] - lo[0])
	height := float64(hi[1] - lo[1])
	// Place the model centrally on the usable bed, with its bottom at Z=0.
	delta := [3]float32{float32((g.params.BedWidth-width)/2) - lo[0], float32((g.params.BedHeight-height)/2) - lo[1], -lo[2]}
	s.AssemblyOffset = &[2]float64{s.X + s.Width/2 - float64(delta[0]), s.Y + s.Height/2 - float64(delta[1])}
	for i := range instances[0].Vertices {
		for j := range delta {
			instances[0].Vertices[i][j] += delta[j]
		}
	}
	if err = mesh.Write3MF(instances[0], dst); err != nil {
		return err
	}
	checked, err := mesh.Read(dst)
	if err != nil {
		return err
	}
	lo, hi = mesh.Bounds(checked)
	s.PrintWidth, s.PrintHeight = float64(hi[0]-lo[0]), float64(hi[1]-lo[1])
	// Float32 coordinates returned by lib3mf can round a built edge.
	const epsilon = 0.0001
	if len(checked) != 1 || lo[0] < -epsilon || lo[1] < -epsilon || float64(hi[0]) > g.params.BedWidth+epsilon || float64(hi[1]) > g.params.BedHeight+epsilon || lo[2] < -epsilon || lo[2] > epsilon {
		return fmt.Errorf("Segment einschließlich Verbinder misst %.3f × %.3f mm, Druckbett %.3f × %.3f mm – Passmaß oder Auflage ungültig", s.PrintWidth, s.PrintHeight, g.params.BedWidth, g.params.BedHeight)
	}
	return nil
}
