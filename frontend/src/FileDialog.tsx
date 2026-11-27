import { useEffect, useState, type FormEvent } from "react";
import { ArrowRight, FileBox, TriangleAlert, Upload } from "lucide-react";
import { GridfinityFields, lipLabel } from "./Gridfinity";
import { Dialog } from "./Dialog";
import {
  api,
  basename,
  type Model,
  type Manual,
  type Pair,
  err,
  gridfinityPath,
  modelTitle,
  platePath,
} from "./data";

export type Task =
  | { kind: "category"; folder: string }
  | { kind: "import"; paths: string[]; folder: string }
  | { kind: "move" | "metadata" | "rename" | "convert"; model: Model };
function modelStem(name: string) {
  return name.replace(/(?:\.3mf)+$/i, "");
}
type Suggestion = {
  name: string;
  title: string;
  pattern: string;
  paired?: Pair;
};
function applyName(pattern: string, title: string) {
  const slug = title
    .toLowerCase()
    .replaceAll("ä", "ae")
    .replaceAll("ö", "oe")
    .replaceAll("ü", "ue")
    .replaceAll("ß", "ss")
    .replace(/[^a-z0-9_-]+/g, "_")
    .replace(/_+/g, "_")
    .replace(/^[-_]+|[-_]+$/g, "");
  return pattern.replace("{name}", slug || "modell");
}

type Props = {
  task: Task;
  collectionRoot: string;
  folders: string[];
  close: () => void;
  done: (message: string, path?: string, tone?: "neutral" | "success") => void;
};
export default function FileDialog({
  task,
  folders,
  collectionRoot,
  close,
  done,
}: Props) {
  const model = "model" in task ? task.model : undefined;
  const source = task.kind === "import" ? task.paths[0] : model?.path || "";
  const [folder, setFolder] = useState(
    "folder" in task ? task.folder : model?.folder || "",
  );
  const [enteredName, setName] = useState<string>(),
    [override, setOverride] = useState<string>(),
    [unit, setUnit] = useState("mm"),
    [suggestion, setSuggestion] = useState<Suggestion>();
  const [manual, setManual] = useState<Manual>({
    grid: "",
    u: "",
    notes: "",
    ...model?.manual,
    lip: lipLabel(model?.manual?.lip || ""),
  });
  const [conflict, setConflict] = useState(""),
    [busy, setBusy] = useState(false),
    [loading, setLoading] = useState(false),
    [error, setError] = useState("");
  const [retry, setRetry] = useState(0);
  const [currentHash, setCurrentHash] = useState("");
  const fileOp = ["import", "convert", "rename"].includes(task.kind);
  const name = enteredName ?? suggestion?.title ?? "";
  const title = name
    .trim()
    .replace(/(?:\.(?:3mf|stl))+$/i, "")
    .trim();
  const proposed = suggestion
    ? title === suggestion.title
      ? suggestion.name
      : applyName(suggestion.pattern, title)
    : "";
  const stem = modelStem((override ?? proposed).trim());
  const targetName = fileOp ? stem && stem + ".3mf" : name;
  const incomplete = fileOp && (!suggestion || !title || !stem);
  let paired = suggestion?.paired;
  if (paired?.pattern && suggestion && title !== suggestion.title) {
    paired = { ...paired, name: applyName(paired.pattern, title) };
  }
  useEffect(() => {
    if (!fileOp) return;
    let live = true;
    setLoading(true);
    setConflict("");
    setError("");
    setSuggestion(undefined);
    setOverride(undefined);
    api<Suggestion>("suggest", { source, folder, unit }, collectionRoot)
      .then((s) => {
        if (live) {
          setSuggestion(s);
        }
      })
      .catch((e) => {
        if (live) setError(err(e));
      })
      .finally(() => {
        if (live) setLoading(false);
      });
    return () => {
      live = false;
    };
  }, [source, folder, fileOp, unit, retry, collectionRoot]);
  const isPlate = platePath(model?.folder ?? folder);
  const item = isPlate ? "Grundplatte" : "Modell";
  const details = isPlate ? "Notizen" : "Modellangaben";
  const titles = {
    category: "Ordner erstellen",
    move: `${item} verschieben`,
    metadata: `${details} bearbeiten`,
    import:
      task.kind === "import" && task.paths.length > 1
        ? `${isPlate ? "Grundplatten" : "Modelle"} importieren`
        : `${item} importieren`,
    convert: "In 3MF umwandeln",
    rename: "Datei umbenennen",
  };
  const labels = {
    category: "Ordner erstellen",
    move: "Verschieben",
    metadata: "Speichern",
    import: "Importieren",
    convert: "In 3MF umwandeln",
    rename: "Umbenennen",
  };
  const folderList = [...new Set(["", ...folders, folder])].sort();
  async function submit(e: FormEvent) {
    e.preventDefault();
    if (busy || loading || incomplete) return;
    setError("");
    setBusy(true);
    try {
      if (task.kind === "import" || task.kind === "convert") {
        const body = {
          source,
          path: model?.path,
          name: targetName,
          title,
          unit,
          folder,
          replace: Boolean(conflict),
          expectedHash: conflict ? currentHash : undefined,
          paired,
        };
        const result = await api<{
          status: string;
          path: string;
          currentHash?: string;
        }>(task.kind, body, collectionRoot);
        if (result.status === "conflict") {
          setCurrentHash(result.currentHash || "");
          setConflict(conflict
            ? "Die Zieldatei hat sich erneut geändert. Bitte prüfe den Ersatz noch einmal."
            : "Im Zielordner liegt eine Datei mit diesem Namen und anderem Inhalt. Soll sie ersetzt werden?"
          );
          return;
        }
        if (result.status === "duplicate") {
          done("Bereits vorhanden", result.path, "neutral");
        } else {
          done(task.kind === "import" ? `${item} importiert` : "STL in 3MF umgewandelt", result.path);
        }
      } else {
        const result = await api<{ path?: string }>(
          task.kind,
          {
            path: model?.path,
            folder,
            name: targetName,
            title: fileOp ? title : undefined,
            manual,
            paired,
          },
          collectionRoot,
        );
        done(
          {
            move: `${item} verschoben`,
            metadata: `${details} gespeichert`,
            category: "Ordner angelegt",
            rename: "Datei umbenannt",
          }[task.kind],
          result.path,
        );
      }
    } catch (e) {
      setError(err(e));
    } finally {
      setBusy(false);
    }
  }
  return (
    <Dialog title={titles[task.kind]} close={close} busy={busy}>
      <form onSubmit={submit}>
        <div className="dialog-body form-grid">
          {source && (
            <div className="file-label">
              <FileBox size={23} />
              <div>
                <strong>{model ? modelTitle(model) : basename(source)}</strong>
                <small>{source}</small>
              </div>
            </div>
          )}
          {task.kind === "import" && task.paths.length > 1 && (
            <p>{task.paths.length} Dateien ausstehend</p>
          )}
          {(task.kind === "category" ||
            task.kind === "import" ||
            task.kind === "move") && (
            <label>
              {task.kind === "category"
                ? "Übergeordneter Ordner"
                : "Zielordner"}
              <select
                value={folder}
                onChange={(e) => setFolder(e.target.value)}
              >
                {folderList.map((f) => (
                  <option key={f} value={f}>
                    {f || "Sammlungsordner"}
                  </option>
                ))}
              </select>
            </label>
          )}
          {fileOp &&
            source.toLowerCase().endsWith(".stl") &&
            task.kind !== "rename" && (
              <label>
                Einheit der STL-Datei
                <select value={unit} onChange={(e) => setUnit(e.target.value)}>
                  <option value="mm">Millimeter (mm)</option>
                  <option value="cm">Zentimeter (cm)</option>
                  <option value="in">Zoll (in)</option>
                </select>
              </label>
            )}
          {(fileOp || task.kind === "category") && (
            <label>
              {task.kind === "category"
                ? "Ordnername"
                : isPlate
                  ? "Name der Grundplatte"
                  : "Modellname"}
              <input
                data-initial-focus
                required
                value={name}
                disabled={loading}
                placeholder={loading ? "Vorschlag wird ermittelt …" : ""}
                onBlur={() => {
                  if (fileOp && enteredName !== undefined) setName(title);
                }}
                onChange={(e) => {
                  setName(e.target.value);
                  setConflict("");
                }}
              />
            </label>
          )}
          {fileOp && suggestion && (
            <>
              <div className="filename-preview">
                <small>Dateiname in der Sammlung</small>
                <strong>{(title && targetName) || "—"}</strong>
              </div>
              <details className="filename-override">
                <summary>Dateinamen anpassen</summary>
                <label>
                  Dateiname ohne Endung
                  <input
                    value={override ?? modelStem(proposed)}
                    onChange={(e) => {
                      setOverride(e.target.value);
                      setConflict("");
                    }}
                    onBlur={() => {
                      if (override !== undefined) setOverride(stem);
                    }}
                  />
                </label>
                {override !== undefined && (
                  <button
                    type="button"
                    className="text-btn"
                    onClick={() => {
                      setOverride(undefined);
                      setConflict("");
                    }}
                  >
                    Vorlage verwenden
                  </button>
                )}
              </details>
            </>
          )}
          {paired && (
            <div className="notice">
              <strong>Zusammengehörige Varianten</strong>
              <p>
                {basename(paired.path)} <ArrowRight size={13} /> {paired.name}
              </p>
              <p>
                {basename(source)} <ArrowRight size={13} /> {targetName}
              </p>
            </div>
          )}
          {task.kind === "convert" && (
            <p className="muted">
              Die STL-Datei wird nach erfolgreicher Prüfung durch die neue 3MF
              ersetzt.
            </p>
          )}
          {task.kind === "metadata" && (
            <>
              {model && gridfinityPath(model.folder) && (
                <GridfinityFields manual={manual} setManual={setManual} />
              )}
              <label>
                Notizen
                <textarea
                  rows={3}
                  value={manual.notes}
                  onChange={(e) =>
                    setManual({ ...manual, notes: e.target.value })
                  }
                />
              </label>
            </>
          )}
          {conflict && (
            <div className="warn">
              <TriangleAlert size={18} />
              <span>{conflict}</span>
            </div>
          )}
          {error && (
            <div role="alert" className="warn" data-tone="error">
              {error}
              {fileOp && !suggestion && (
                <button type="button" className="secondary" onClick={() => setRetry((n) => n + 1)}>
                  Erneut versuchen
                </button>
              )}
            </div>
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
          <button className={conflict ? "primary danger" : "primary"} disabled={busy || loading || incomplete}>
            {task.kind === "import" && <Upload size={16} />}
            {busy
              ? "Wird ausgeführt …"
              : conflict
                ? "Aktuelle Datei ersetzen"
                : labels[task.kind]}
          </button>
        </footer>
      </form>
    </Dialog>
  );
}
