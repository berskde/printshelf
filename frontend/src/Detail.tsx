import { lazy, Suspense } from "react";
import {
  ExternalLink,
  FolderInput,
  Pencil,
  FilePenLine,
  Box,
  Trash2,
} from "lucide-react";
import { type Model, gridfinityPath, modelTitle, platePath } from "./data";
import { GridfinityReport, lipLabel } from "./Gridfinity";
import { Dialog } from "./Dialog";
import { ModelPhotos } from "./ModelPhotos";
import type { Task } from "./FileDialog";
const Viewer = lazy(() => import("./Viewer"));
export function Detail({
  m,
  collectionRoot,
  online,
  refresh,
  close,
  open,
  fileTask,
  remove,
}: {
  m: Model;
  collectionRoot: string;
  online: boolean;
  refresh: () => Promise<void>;
  close: () => void;
  open: (path: string) => void;
  fileTask: (task: Task) => void;
  remove: () => void;
}) {
  const gridfinity = gridfinityPath(m.folder);
  return (
    <Dialog title={modelTitle(m)} close={close} wide>
      <div className="detail-body">
        <Suspense fallback={<div className="viewport" />}>
          <Viewer model={m} />
        </Suspense>
        <div className="detail-tools">
          <span className="format">{m.ext.toUpperCase()}</span>
          <span className="mono wrap">{m.path}</span>
        </div>
        {m.error && <p className="warn" data-tone="error">{m.error}</p>}
        <div className="tools-wrap">
          {m.ext === "3mf" && (
            <button className="primary" onClick={() => open(m.path)}>
              <ExternalLink size={16} /> Im Slicer öffnen
            </button>
          )}
          {m.ext === "stl" && (
            <button
              className="secondary"
              onClick={() => fileTask({ kind: "convert", model: m })}
            >
              <Box size={16} /> In 3MF umwandeln
            </button>
          )}
          {m.ext === "3mf" && (
            <button
              className="secondary"
              onClick={() => fileTask({ kind: "rename", model: m })}
            >
              <Pencil size={15} /> Umbenennen
            </button>
          )}
          <button
            className="secondary"
            onClick={() => fileTask({ kind: "move", model: m })}
          >
            <FolderInput size={16} /> Verschieben
          </button>
          <button className="secondary delete-action" onClick={remove}>
            <Trash2 size={15} />{" "}
            {platePath(m.folder) ? "Grundplatte löschen" : "Löschen"}
          </button>
        </div>
        <ModelPhotos
          key={JSON.stringify([collectionRoot, m.path, m.hash])}
          model={m}
          root={collectionRoot}
          online={online}
          refresh={refresh}
        />
        {gridfinity && <GridfinityReport m={m} />}
        <section className="detail-section">
          <h3>
            {gridfinity ? "Manuelle Angaben" : "Notizen"}
            <button
              className="text-btn"
              onClick={() => fileTask({ kind: "metadata", model: m })}
            >
              <FilePenLine size={15} /> Bearbeiten
            </button>
          </h3>
          {m.manual &&
          (gridfinity
            ? Object.values(m.manual).some(Boolean)
            : m.manual.notes) ? (
            <div className="manual">
              {gridfinity && m.manual.grid && (
                <p>Rastermaß · {m.manual.grid}</p>
              )}
              {gridfinity && m.manual.u && <p>Rasterhöhe · {m.manual.u} U</p>}
              {gridfinity && m.manual.lip && (
                <p>Stapelrand · {lipLabel(m.manual.lip)}</p>
              )}
              {m.manual.notes && <p>{m.manual.notes}</p>}
            </div>
          ) : (
            <p className="muted">
              {gridfinity ? "Keine manuellen Angaben." : "Keine Notizen."}
            </p>
          )}
        </section>
      </div>
    </Dialog>
  );
}
