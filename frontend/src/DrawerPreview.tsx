import { useEffect, useMemo, useRef, useState } from "react";
import { MousePointer2, Package, TriangleAlert } from "lucide-react";
import { api, err, millimetres, type DrawerState, type Model, type Project } from "./data";
import { area, catalog, cells, extent, stack } from "./drawerLayout";
import { DrawerScene, sceneItems } from "./DrawerScene";
import { ViewCube, type CubeHandle } from "./ViewCube";

/** The saved drawer layout of a baseplate, to look at in 3D. */
export default function DrawerPreview({ project, root, models, revision, loaded }: {
  project: Project;
  root: string;
  models: Model[];
  /** Changes whenever the layout may have been saved again. */
  revision: number;
  /** Reports whether a layout with bins exists. */
  loaded: (planned: boolean) => void;
}) {
  const [state, setState] = useState<DrawerState>();
  const [error, setError] = useState("");
  const [status, setStatus] = useState<{ message: string; error?: boolean }>({ message: "Grundplatte wird geladen …" });
  const [seat, setSeat] = useState(0);
  const host = useRef<HTMLDivElement>(null), scene = useRef<DrawerScene>(null), cube = useRef<CubeHandle>(null);
  const report = useRef(loaded);
  report.current = loaded;

  useEffect(() => {
    let live = true;
    setError("");
    api<DrawerState>("drawer", { folder: project.folder }, root).then(s => {
      if (!live) return;
      setState(s);
      report.current(s.drawer.items.length > 0);
    }, e => live && setError(err(e)));
    return () => { live = false; };
  }, [project.folder, root, revision]);

  const bins = useMemo(() => new Map(catalog(models).bins.map(b => [b.path, b])), [models]);
  const byPath = useMemo(() => new Map(models.map(m => [m.path, m])), [models]);
  const grid = state?.grid, items = state?.drawer.items ?? [], height = state?.drawer.height ?? 0;
  const placed = useMemo(() => (grid ? stack(items, grid) : []), [items, grid]);
  const shown = useMemo(() => sceneItems(placed, byPath, bins, null, height, seat), [placed, byPath, bins, height, seat]);
  const planned = items.length > 0;

  const { folder } = project, { width, height: depth } = project.params;
  const latest = useRef(shown);
  latest.current = shown;
  useEffect(() => {
    if (!grid || !planned || !host.current) return;
    const query = new URLSearchParams({ folder, root, assembled: "1" });
    const s = new DrawerScene(host.current, {
      readonly: true,
      width, height: depth, grid,
      plate: `/baseplate-mesh?${query}`,
      select: () => {}, move: () => {}, drop: () => {},
      status: (message, error) => setStatus({ message, error }),
      seat: setSeat,
      orient: view => cube.current?.orient(view),
    });
    s.setItems(latest.current);
    scene.current = s;
    return () => {
      scene.current = null;
      s.dispose();
    };
  }, [grid, planned, folder, width, depth, root]);
  useEffect(() => scene.current?.setItems(shown), [shown]);
  useEffect(() => scene.current?.setDrawerHeight(height), [height, planned]);

  if (error) return <p className="warn" data-tone="error" role="alert">{error}</p>;
  if (!state) return <p role="status" className="muted">Anordnung wird geladen …</p>;
  if (!planned)
    return (
      <div className="drawer-empty">
        <Package size={34} />
        <h3>Noch keine Schublade geplant</h3>
        <p className="muted">
          Setze deine Gridfinity-Einsätze in 3D auf diese Grundplatte, stapele sie und prüfe, ob alles in die Schublade passt.
          Die Anordnung wird mit der Grundplatte gespeichert.
        </p>
      </div>
    );

  const floor = new Set(placed.filter(p => p.z === 0).flatMap(p => cells(p).map(c => c.join(","))));
  const size = extent(state.grid);
  const peak = placed.reduce((h, p) => Math.max(h, p.peak), 0);
  const issues = shown.filter(p => p.issue).length;
  const missing = items.filter(it => !it.model).length;
  return (
    <>
      <div className="viewer drawer-preview">
        <div ref={host} className="viewport" />
        {status.message && (
          <div className="viewer-msg" role={status.error ? "alert" : "status"} data-tone={status.error ? "error" : "neutral"}>{status.message}</div>
        )}
        <ViewCube handle={cube} look={dir => scene.current?.lookFrom(dir)} roll={d => scene.current?.roll(d)} home={() => scene.current?.home()} />
        <div className="viewer-help"><MousePointer2 size={13} /> Ziehen zum Drehen · Rechtsziehen zum Verschieben · Scrollen zum Zoomen</div>
      </div>
      <div className="facts">
        <span>Behälter<strong>{items.length}</strong></span>
        <span>Belegt<strong>{millimetres.format(area(floor.size))} von {millimetres.format(size.w * size.d)} Feldern</strong></span>
        <span>Höchster Punkt<strong>{millimetres.format(seat + peak)} mm</strong></span>
        {height > 0 && <span>Nutzbare Höhe<strong>{millimetres.format(height)} mm</strong></span>}
        {missing > 0 && <span>Noch ohne Datei<strong>{missing}</strong></span>}
      </div>
      {issues > 0 && (
        <p className="warn" role="status">
          <TriangleAlert size={18} />
          <span>{issues === 1 ? "Ein Behälter ist" : `${issues} Behälter sind`} rot markiert. Öffne die Planung, um den Grund zu sehen.</span>
        </p>
      )}
    </>
  );
}
