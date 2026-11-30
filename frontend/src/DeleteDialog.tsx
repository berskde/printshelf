import { useEffect, useState } from "react";
import { Trash2 } from "lucide-react";
import { Dialog } from "./Dialog";
import {
  api,
  basename,
  err,
  modelTitle,
  platePath,
  type Model,
  type Project,
} from "./data";

export type DeleteTarget =
  | { kind: "model"; model: Model }
  | { kind: "folder"; path: string }
  | { kind: "project"; project: Project };

export function DeleteDialog({
  target,
  root,
  online,
  close,
  done,
}: {
  target: DeleteTarget;
  root: string;
  online: boolean;
  close: () => void;
  done: (warning?: string) => void;
}) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [hashes, setHashes] = useState<Record<string, string>>();
  const project = target.kind === "project" ? target.project : undefined;
  useEffect(() => {
    if (!project || !online || hashes) return;
    let live = true;
    setError("");
    api<{ hashes: Record<string, string> }>(
      "prepareDeleteProject",
      project,
      root,
    )
      .then((result) => {
        if (live) setHashes(result.hashes);
      })
      .catch((cause) => {
        if (live) setError(err(cause));
      });
    return () => {
      live = false;
    };
  }, [project, root, online, hashes]);

  const path =
    target.kind === "model"
      ? target.model.path
      : target.kind === "folder"
        ? target.path
        : target.project.folder;
  const label =
    target.kind === "folder"
      ? "Ordner"
      : platePath(path)
        ? "Grundplatte"
        : "Modell";
  const title =
    target.kind === "model"
      ? modelTitle(target.model)
      : target.kind === "project"
        ? target.project.params.name
        : basename(path);
  const ready = online && (target.kind !== "project" || !!hashes);
  async function confirm() {
    if (busy || !ready) return;
    setBusy(true);
    setError("");
    try {
      let warning: string | undefined;
      switch (target.kind) {
        case "model":
          await api(
            "deleteModel",
            { path, expectedHash: target.model.hash },
            root,
          );
          break;
        case "folder":
          await api("deleteFolder", { path }, root);
          break;
        case "project":
          ({ warning } = await api<{ warning?: string }>(
            "deleteProject",
            { project, hashes },
            root,
          ));
          break;
      }
      done(warning);
    } catch (cause) {
      setError(err(cause));
    } finally {
      setBusy(false);
    }
  }
  return (
    <Dialog title={label + " löschen?"} close={close} busy={busy}>
      <div className="dialog-body form-grid">
        <div className="file-label">
          <Trash2 size={20} />
          <div>
            <strong>{title}</strong>
            <small>{path}</small>
          </div>
        </div>
        {target.kind === "model" && (
          <p>
            Die Datei und ihre gespeicherten Angaben werden endgültig aus
            der Sammlung gelöscht.
          </p>
        )}
        {target.kind === "folder" && (
          <p>
            Der Ordner wird endgültig aus der Sammlung gelöscht. Er muss dafür
            leer sein.
          </p>
        )}
        {project && (
          <>
            <p>
              Der Ordner dieser Grundplatte wird mit den Einstellungen
              {hashes?.["drawer.json"] !== undefined && ", der Schubladenanordnung"} und{" "}
              {project.segments.length === 1
                ? "der Segmentdatei"
                : `allen ${project.segments.length} Segmentdateien`}{" "}
              endgültig gelöscht.
            </p>
            <details className="delete-files">
              <summary>Betroffene Dateien anzeigen</summary>
              <ul>
                <li>gridflock.json</li>
                {hashes?.["drawer.json"] !== undefined && <li>drawer.json</li>}
                {project.segments.map((s) => (
                  <li key={s.file}>{s.file}</li>
                ))}
              </ul>
            </details>
          </>
        )}
        {!online && <p className="warn">Die Sammlung ist offline.</p>}
        {online && project && !hashes && !error && (
          <p className="muted" role="status">
            Die Dateien der Grundplatte werden geprüft …
          </p>
        )}
        {error && (
          <p className="warn" data-tone="error" role="alert">
            {error}
          </p>
        )}
      </div>
      <footer>
        <button
          className="secondary"
          data-initial-focus
          onClick={close}
          disabled={busy}
        >
          Abbrechen
        </button>
        <button
          className="primary danger"
          onClick={confirm}
          disabled={busy || !ready}
        >
          <Trash2 size={15} /> {busy ? "Wird gelöscht …" : "Endgültig löschen"}
        </button>
      </footer>
    </Dialog>
  );
}
