import { lazy, Suspense, useState } from "react";
import { Box, Copy, ExternalLink, Layers, LayoutGrid, Package, Plus, Trash2 } from "lucide-react";
import { Dialog } from "./Dialog";
import { api, type Model, type Params, type Printer, type Project, err, millimetres } from "./data";

const DraftViewer = lazy(() =>
  import("./Viewer").then(m => ({ default: m.BaseplateDraftViewer })),
);
const SavedViewer = lazy(() =>
  import("./Viewer").then(m => ({ default: m.BaseplateViewer })),
);
const DrawerPreview = lazy(() => import("./DrawerPreview"));

export type PlateView = "plan" | "3d" | "drawer";

export function ProjectForm({
  collectionRoot,
  printer,
  initial,
  close,
  done,
}: {
  collectionRoot: string;
  printer: Printer;
  initial?: Params;
  close: () => void;
  done: (p: Project) => void;
}) {
  const [p, set] = useState<Params>(() => initial
    ? { ...initial, name: initial.name + " (Kopie)" }
    : {
        name: "",
        width: 480,
        height: 360,
        printerName: printer.name,
        bedWidth: printer.bedWidth,
        bedHeight: printer.bedHeight,
        alignX: 0.5,
        alignY: 0.5,
        connector: "intersection",
        magnets: false,
      });
  const [busy, setBusy] = useState(false),
    [error, setError] = useState("");
  const [preview, setPreview] = useState(false);
  const crossings = p.connector === "intersection" || p.connector === "both";
  const edges = p.connector === "edge" || p.connector === "both";
  function setConnectors(atCrossings: boolean, atEdges: boolean) {
    const connector = atCrossings ? (atEdges ? "both" : "intersection") : (atEdges ? "edge" : "none");
    set({ ...p, connector });
  }
  const canPreview = [p.width, p.height, p.bedWidth, p.bedHeight].every(v => v >= 0.1);
  const measure = (
    key: "width" | "height" | "bedWidth" | "bedHeight",
    label: string,
  ) => (
    <label>
      {label}
      <div className="unit-input">
        <input
          type="number"
          required
          min=".1"
          step="any"
          value={p[key] || ""}
          onChange={(e) => set({ ...p, [key]: Number(e.target.value) })}
        />
        <span>mm</span>
      </div>
    </label>
  );
  const align = (key: "alignX" | "alignY", label: string) => (
    <label>
      {label}
      <select
        value={p[key]}
        onChange={(e) => set({ ...p, [key]: +e.target.value })}
      >
        <option value={0}>Am Anfang</option>
        <option value={0.5}>Beidseitig</option>
        <option value={1}>Am Ende</option>
      </select>
    </label>
  );
  return (
    <Dialog title="Grundplatte erstellen" close={close} busy={busy}>
      <form
        className="generator-editor"
        onSubmit={async (e) => {
          e.preventDefault();
          setBusy(true);
          setError("");
          try {
            done(await api<Project>("generate", p, collectionRoot));
          } catch (e) {
            setError(err(e));
          } finally {
            setBusy(false);
          }
        }}
      >
        <div className="dialog-body form-grid generator-form">
          <label>
            Name der Grundplatte
            <input
              data-initial-focus
              required
              value={p.name}
              onChange={(e) => set({ ...p, name: e.target.value })}
              placeholder="z. B. Werkzeugschublade"
            />
          </label>
          <fieldset>
            <legend>Abmessungen</legend>
            <div className="two-fields">
              {measure("width", "Breite")}
              {measure("height", "Tiefe")}
            </div>
          </fieldset>
          <fieldset className="grid-fields">
            <legend>Druckfläche</legend>
            <label>
              Druckername (optional)
              <input
                value={p.printerName ?? ""}
                onChange={e => set({ ...p, printerName: e.target.value })}
              />
            </label>
            <div className="two-fields">
              {measure("bedWidth", "Nutzbare Breite")}
              {measure("bedHeight", "Nutzbare Tiefe")}
            </div>
          </fieldset>
          <fieldset>
            <legend>Randaufteilung</legend>
            <div className="two-fields">
              {align("alignX", "X-Richtung")}
              {align("alignY", "Y-Richtung")}
            </div>
          </fieldset>
          <fieldset>
            <legend>Puzzleverbinder</legend>
            <div className="two-fields">
              <label className="check">
                <input type="checkbox" checked={crossings} onChange={e => setConnectors(e.target.checked, edges)} />
                An Kreuzungen
              </label>
              <label className="check">
                <input type="checkbox" checked={edges} onChange={e => setConnectors(crossings, e.target.checked)} />
                An Kanten
              </label>
            </div>
          </fieldset>
          <fieldset>
            <legend>Ausstattung</legend>
            <label className="check">
              <input type="checkbox" checked={p.magnets} onChange={e => set({ ...p, magnets: e.target.checked })} />
              Magnetaufnahmen
            </label>
          </fieldset>
          {busy && (
            <p role="status">OpenSCAD berechnet und prüft die Segmente …</p>
          )}
          {error && (
            <p className="warn" data-tone="error" role="alert">
              {error}
            </p>
          )}
        </div>
        <footer>
          <button
            type="button"
            className="secondary"
            onClick={close}
            disabled={busy}
          >
            Abbrechen
          </button>
          <button type="button" className="secondary" disabled={busy || !canPreview}
            onClick={() => setPreview(true)}>
            <Box size={16} /> 3D-Vorschau
          </button>
          <button className="primary" disabled={busy}>
            <Plus size={16} />
            {busy ? "Wird erzeugt …" : "Grundplatte erstellen"}
          </button>
        </footer>
      </form>
      {preview && (
        <Dialog title="3D-Vorschau" close={() => setPreview(false)} wide>
          <div className="dialog-body generator-preview">
            <Suspense fallback={<p role="status">3D-Ansicht wird geladen …</p>}>
              <DraftViewer params={p} />
            </Suspense>
          </div>
        </Dialog>
      )}
    </Dialog>
  );
}
export function ProjectPlan({
  p,
  open,
}: {
  p: Project;
  open?: (path: string) => void;
}) {
  return (
    <div
      className={"plan " + (open ? "interactive" : "")}
      style={{ aspectRatio: `${p.params.width}/${p.params.height}` }}
    >
      {p.segments.map((s) => {
        const style = {
          left: `${(100 * s.x) / p.params.width}%`,
          bottom: `${(100 * s.y) / p.params.height}%`,
          width: `${(100 * s.width) / p.params.width}%`,
          height: `${(100 * s.height) / p.params.height}%`,
        };
        return open ? (
          <button
            key={s.number}
            style={style}
            title={`Segment ${s.number} im Slicer öffnen · ${millimetres.format(s.printWidth)} × ${millimetres.format(s.printHeight)} mm`}
            onClick={() => open(p.folder + "/" + s.file)}
          >
            {s.number}
            <ExternalLink size={12} />
          </button>
        ) : (
          <span key={s.number} style={style}>
            {s.number}
          </span>
        );
      })}
    </div>
  );
}
export function ProjectDetails({
  p,
  close,
  open,
  openAll,
  collectionRoot,
  revision,
  clone,
  remove,
  plan,
  view,
  setView,
  models,
  drawerRevision,
}: {
  p: Project;
  plan: () => void;
  view: PlateView;
  setView: (view: PlateView) => void;
  models: Model[];
  drawerRevision: number;
  close: () => void;
  open: (path: string) => void;
  openAll: () => Promise<void>;
  collectionRoot: string;
  revision: string;
  clone: () => void;
  remove: () => void;
}) {
  const [opening, setOpening] = useState(false);
  const [planned, setPlanned] = useState<boolean>();
  return (
    <Dialog title={p.params.name} close={close} wide>
      <div className="dialog-body baseplate-details">
        <div className="view-toggle baseplate-views" role="group" aria-label="Ansicht der Grundplatte">
          <button type="button" aria-pressed={view === "plan"} onClick={() => setView("plan")}>
            <LayoutGrid size={16} /> Draufsicht
          </button>
          <button type="button" aria-pressed={view === "3d"} onClick={() => setView("3d")}>
            <Box size={16} /> 3D-Ansicht
          </button>
          <button type="button" aria-pressed={view === "drawer"} onClick={() => setView("drawer")}>
            <Package size={16} /> Schublade
          </button>
        </div>
        {view === "drawer" ? (
          <Suspense fallback={<p role="status">Anordnung wird geladen …</p>}>
            <DrawerPreview project={p} root={collectionRoot} models={models} revision={drawerRevision}
              loaded={setPlanned} />
          </Suspense>
        ) : view === "3d" ? (
          <Suspense fallback={<p role="status">3D-Ansicht wird geladen …</p>}>
            <SavedViewer project={p} collectionRoot={collectionRoot} revision={revision} />
          </Suspense>
        ) : (
          <>
            <div className="plan-wrap">
              <ProjectPlan p={p} open={open} />
            </div>
            <p className="muted">Wähle eine Nummer, um dieses Segment im Slicer zu öffnen.</p>
          </>
        )}
        {view !== "drawer" && <>
        <div className="facts">
          <span>
            Grundplattenmaß
            <strong>
              {millimetres.format(p.params.width)} × {millimetres.format(p.params.height)} mm
            </strong>
          </span>
          {p.params.printerName && <span>Drucker<strong>{p.params.printerName}</strong></span>}
          <span>
            Druckfläche
            <strong>
              {millimetres.format(p.params.bedWidth)} × {millimetres.format(p.params.bedHeight)} mm
            </strong>
          </span>
          <span>
            Segmente<strong>{p.segments.length}</strong>
          </span>
          {p.generator && (
            <span>
              GridFlock-Version
              <strong className="wrap" title={p.generator}>
                {/^[a-f0-9]{40}$/i.test(p.generator) ? p.generator.slice(0, 8) : p.generator}
              </strong>
            </span>
          )}
        </div>
        <p className="muted">
          {p.segments.length > 36 ? "OrcaSlicer unterstützt bis zu 36 Druckplatten pro Datei. Öffne die Segmente über die Draufsicht."
            : "Beim gemeinsamen Öffnen erhält jedes Segment eine eigene Druckplatte in OrcaSlicer."}
        </p>
        </>}
      </div>
      <footer>
        <button className="secondary delete-action" onClick={remove}>
          <Trash2 size={15} /> Grundplatte löschen
        </button>
        <button className="secondary" onClick={clone}>
          <Copy size={16} /> Einstellungen übernehmen
        </button>
        {view === "drawer" ? (
          <button className="primary" onClick={plan}>
            <Package size={16} /> {planned ? "Schublade bearbeiten" : "Schublade planen"}
          </button>
        ) : <button className="primary" disabled={opening || p.segments.length === 0 || p.segments.length > 36}
          onClick={async () => {
            setOpening(true);
            try { await openAll(); } finally { setOpening(false); }
          }}>
          <ExternalLink size={16} /> {opening ? "3MF wird vorbereitet …" : "Alle Segmente im Slicer öffnen"}
        </button>}
      </footer>
    </Dialog>
  );
}
export function ProjectCard({ p, select }: { p: Project; select: () => void }) {
  return (
    <button className="card" onClick={select}>
      <div className="project-thumb">
        <ProjectPlan p={p} />
      </div>
      <div className="card-info">
        <strong>{p.params.name}</strong>
        <small>
          <Layers size={13} />
          GridFlock · {p.segments.length} {p.segments.length === 1 ? "Segment" : "Segmente"} · {millimetres.format(p.params.width)} × {millimetres.format(p.params.height)} mm
        </small>
      </div>
    </button>
  );
}
