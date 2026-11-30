import { lazy, Suspense, useState } from "react";
import { Box, Plus, TriangleAlert } from "lucide-react";
import { Dialog } from "./Dialog";
import { api, err, type BinParams } from "./data";

const DraftViewer = lazy(() => import("./Viewer").then(m => ({ default: m.BinDraftViewer })));
const initialBin: BinParams = {
  gridX: 2, gridY: 1, heightU: 3,
  compartmentsX: 1, compartmentsY: 1,
  stackingLip: true, magnetHoles: false,
};
type Count = "gridX" | "gridY" | "heightU" | "compartmentsX" | "compartmentsY";
type Result = { path: string; status: "ok" | "duplicate" | "conflict"; currentHash?: string };

export function BinForm({ root, initialFolder, folders, online, initialName = "", initialBin: start = initialBin, close, done }: {
  root: string;
  initialFolder: string;
  folders: string[];
  online: boolean;
  initialName?: string;
  initialBin?: BinParams;
  close: () => void;
  done: (path: string, duplicate: boolean) => void;
}) {
  const [bin, setBin] = useState(start);
  const [name, setName] = useState(initialName);
  const [folder, setFolder] = useState(initialFolder);
  const [preview, setPreview] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [conflict, setConflict] = useState<{ path: string; hash: string; changed: boolean }>();
  const limits: Record<Count, [number, number]> = {
    gridX: [1, 12], gridY: [1, 12], heightU: [2, 64],
    compartmentsX: [1, Math.min(12, 4 * Math.max(1, bin.gridX))],
    compartmentsY: [1, Math.min(12, 4 * Math.max(1, bin.gridY))],
  };
  function inRange(key: Count) {
    const [min, max] = limits[key];
    return Number.isInteger(bin[key]) && bin[key] >= min && bin[key] <= max;
  }
  const geometryValid = (Object.keys(limits) as Count[]).every(inRange);
  const canSave = online && !busy && geometryValid && Boolean(name.trim()) && folders.includes(folder);

  function numberField(key: Count, label: string) {
    const [min, max] = limits[key];
    const invalid = !inRange(key);
    return (
      <label>
        {label}
        <input type="number" required min={min} max={max} step={1} disabled={busy}
          aria-invalid={invalid} value={bin[key] || ""}
          onChange={e => setBin({ ...bin, [key]: e.target.valueAsNumber || 0 })} />
        {invalid && <small>Gib eine ganze Zahl von {min} bis {max} ein.</small>}
      </label>
    );
  }

  async function submit(replace: boolean) {
    if (!canSave || replace !== Boolean(conflict)) return;
    setBusy(true);
    setError("");
    try {
      const result = await api<Result>("createBin", {
        name: name.trim(), folder, bin,
        ...(replace && conflict && { replace: true, expectedHash: conflict.hash }),
      }, root);
      if (result.status === "conflict") {
        if (!result.currentHash) throw new Error("Die Zieldatei konnte nicht eindeutig geprüft werden.");
        setConflict({ path: result.path, hash: result.currentHash, changed: replace });
      } else {
        done(result.path, result.status === "duplicate");
      }
    } catch (e) {
      setError(err(e));
    } finally {
      setBusy(false);
    }
  }

  return (
    <Dialog title="Behälter erstellen" close={close} busy={busy}>
      <form className="generator-editor" onSubmit={e => { e.preventDefault(); void submit(false); }} onChange={() => {
        setConflict(undefined);
        setError("");
      }}>
        <div className="dialog-body form-grid generator-form">
          <label>
            Name des Behälters
            <input data-initial-focus required disabled={busy} value={name}
              placeholder="z. B. Unterlegscheiben" onChange={e => setName(e.target.value)} />
          </label>
          <label>
            Zielordner
            <select value={folder} disabled={busy} onChange={e => setFolder(e.target.value)}>
              {!folders.includes(folder) && <option disabled value={folder}>{folder} (nicht verfügbar)</option>}
              {folders.map(f => <option key={f} value={f}>{f}</option>)}
            </select>
          </label>
          <fieldset>
            <legend>Rastermaß und Höhe</legend>
            <div className="two-fields">
              {numberField("gridX", "Breite (Raster)")}
              {numberField("gridY", "Tiefe (Raster)")}
              {numberField("heightU", "Höhe (U)")}
            </div>
          </fieldset>
          <fieldset>
            <legend>Fächer</legend>
            <div className="two-fields">
              {numberField("compartmentsX", "Nebeneinander (X)")}
              {numberField("compartmentsY", "Hintereinander (Y)")}
            </div>
          </fieldset>
          <fieldset>
            <legend>Ausstattung</legend>
            <div className="two-fields">
              <label className="check">
                <input type="checkbox" checked={bin.stackingLip} disabled={busy}
                  onChange={e => setBin({ ...bin, stackingLip: e.target.checked })} />
                Stapelrand
              </label>
              <label className="check">
                <input type="checkbox" checked={bin.magnetHoles} disabled={busy}
                  onChange={e => setBin({ ...bin, magnetHoles: e.target.checked })} />
                Magnetaufnahmen (6 × 2 mm)
              </label>
            </div>
          </fieldset>
          {!online && <p className="warn" role="status">Die Sammlung ist offline. Speichern ist nach der Wiederverbindung möglich.</p>}
          {busy && <p role="status">OpenSCAD erzeugt und prüft die 3MF-Datei …</p>}
          {conflict && <div className="warn" role="alert">
            <TriangleAlert size={18} />
            <span className="wrap">
              {conflict.changed ? `„${conflict.path}“ wurde inzwischen geändert.` : `Unter „${conflict.path}“ liegt eine andere Datei.`}
              {" "}Ändere den Namen oder bestätige den Ersatz.
            </span>
          </div>}
          {error && <p className="warn" data-tone="error" role="alert">{error}</p>}
        </div>
        <footer>
          <button type="button" className="secondary" disabled={busy} onClick={close}>Abbrechen</button>
          <button type="button" className="secondary" disabled={busy || !geometryValid} onClick={() => setPreview(true)}>
            <Box size={16} /> 3D-Vorschau
          </button>
          {conflict ? (
            <button type="button" className="primary danger" onClick={() => void submit(true)} disabled={!canSave}>
              {busy ? "Wird ersetzt …" : "Aktuelle Datei ersetzen"}
            </button>
          ) : (
            <button type="submit" className="primary" disabled={!canSave}>
              <Plus size={16} /> {busy ? "Wird erzeugt …" : "Behälter erstellen"}
            </button>
          )}
        </footer>
      </form>
      {preview && <Dialog title="3D-Vorschau" close={() => setPreview(false)} wide>
        <div className="dialog-body generator-preview">
          <Suspense fallback={<p role="status">3D-Ansicht wird geladen …</p>}>
            <DraftViewer params={bin} />
          </Suspense>
        </div>
      </Dialog>}
    </Dialog>
  );
}
