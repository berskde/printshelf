import { useRef, useState } from "react";
import { Check, ImageOff, ImagePlus, Image as ImageIcon, Trash2 } from "lucide-react";
import { Dialog } from "./Dialog";
import {
  addModelPhotos, err, photoURL, removeModelPhoto, setModelCover, type Model,
} from "./data";
import "./model-photos.css";

function PhotoImage({ src, alt, thumbnail = false }: {
  src: string;
  alt: string;
  thumbnail?: boolean;
}) {
  const [failed, setFailed] = useState(false);
  if (failed) return (
    <span className="photo-unavailable">
      <ImageOff size={thumbnail ? 20 : 28} aria-hidden="true" />
      {!thumbnail && "Bild nicht verfügbar"}
    </span>
  );
  return (
    <img src={src} alt={alt} loading={thumbnail ? "lazy" : "eager"}
      decoding="async" onError={() => setFailed(true)} />
  );
}

export function ModelPhotos({ model, root, online, refresh }: {
  model: Model;
  root: string;
  online: boolean;
  refresh: () => Promise<void>;
}) {
  const input = useRef<HTMLInputElement>(null);
  const [selected, setSelected] = useState("");
  const [confirmRemoval, setConfirmRemoval] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const photos = model.photos ?? [];
  const active = photos.find(photo => photo.path === selected);
  const cover = photos[0];

  function show(path: string) {
    setSelected(path);
    setConfirmRemoval(false);
    setError("");
  }

  async function change(update: () => Promise<void>) {
    if (busy || !online) return;
    setBusy(true);
    setError("");
    try {
      await update();
    } catch (cause) {
      setError(err(cause));
    } finally {
      await refresh();
      setBusy(false);
    }
  }

  const feedback = error ? (
    <p className="warn" data-tone="error" role="alert">{error}</p>
  ) : !online ? <p className="warn">Die Sammlung ist offline.</p> : null;

  return (
    <section className="detail-section model-photos" aria-label="Eigene Bilder">
      <div className="section-line">
        <h3>Eigene Bilder</h3>
        <button type="button" className="text-btn" disabled={!online || busy}
          onClick={() => input.current?.click()}>
          <ImagePlus size={16} />
          {busy && !active ? "Bilder werden hinzugefügt …" : "Bilder hinzufügen"}
        </button>
        <input ref={input} type="file" multiple hidden aria-label="Modellbilder auswählen"
          accept=".jpg,.jpeg,.png,.webp,image/jpeg,image/png,image/webp"
          onChange={event => {
            const files = Array.from(event.currentTarget.files ?? []);
            event.currentTarget.value = "";
            if (files.length) void change(() => addModelPhotos(root, model, files));
          }} />
      </div>
      {photos.length ? (
        <ul className="photo-list">
          {photos.map(photo => (
            <li key={photo.path}>
              <button className="photo-thumb" type="button"
                aria-label={photo.name + " ansehen"}
                aria-description={photo === cover ? "Vorschaubild der Sammlung" : undefined}
                disabled={busy} onClick={() => show(photo.path)}>
                <span className="photo-frame">
                  <PhotoImage key={String(online)} src={photoURL(root, model, photo, true)}
                    alt="" thumbnail />
                </span>
                <span className="photo-caption">
                  {photo === cover && <Check size={15} aria-label="Vorschaubild der Sammlung" />}
                  <span title={photo.name}>{photo.name}</span>
                </span>
              </button>
            </li>
          ))}
        </ul>
      ) : (
        <p className="muted">JPEG, PNG oder WebP · bis zu 16 MiB pro Bild</p>
      )}
      {!active && feedback}
      {active && !confirmRemoval && (
        <Dialog key="view" title={active.name} close={() => show("")} busy={busy} wide>
          <div className="dialog-body photo-view">
            <div className="photo-stage">
              <PhotoImage key={active.path + String(online)}
                src={photoURL(root, model, active, !online)} alt={active.name} />
            </div>
            {feedback}
          </div>
          <footer className="photo-actions">
            {active === cover ? (
              <span className="photo-cover-label"><Check size={16} /> Vorschaubild der Sammlung</span>
            ) : (
              <button type="button" className="primary" disabled={busy || !online}
                onClick={() => void change(() => setModelCover(root, model, active))}>
                <ImageIcon size={16} /> Als Vorschaubild verwenden
              </button>
            )}
            <button type="button" className="secondary delete-action" disabled={busy || !online}
              onClick={() => { setError(""); setConfirmRemoval(true); }}>
              <Trash2 size={15} /> Bild entfernen
            </button>
          </footer>
        </Dialog>
      )}
      {active && confirmRemoval && (
        <Dialog key="remove" title="Bild entfernen?" busy={busy}
          close={() => { setError(""); setConfirmRemoval(false); }}>
          <div className="dialog-body form-grid">
            <p className="wrap">Die Sammlungskopie von „{active.name}“ wird aus dem Modell entfernt.</p>
            {feedback}
          </div>
          <footer>
            <button type="button" className="secondary" data-initial-focus disabled={busy}
              onClick={() => { setError(""); setConfirmRemoval(false); }}>Abbrechen</button>
            <button type="button" className="primary danger" disabled={busy || !online}
              onClick={() => void change(async () => {
                await removeModelPhoto(root, model, active);
                show("");
              })}>
              <Trash2 size={15} /> {busy ? "Wird entfernt …" : "Entfernen"}
            </button>
          </footer>
        </Dialog>
      )}
    </section>
  );
}
