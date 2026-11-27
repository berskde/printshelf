import { useState, type FormEvent } from "react";
import { api, empty, err, type NamingTemplates } from "./data";

export function TemplateSettings({
  templates,
  saved,
}: {
  templates: NamingTemplates;
  saved: () => void;
}) {
  const [draft, setDraft] = useState(templates);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const changed =
    draft.model !== templates.model ||
    draft.gridfinity !== templates.gridfinity;
  async function submit(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError("");
    try {
      await api("saveTemplates", draft);
      saved();
    } catch (cause) {
      setError(err(cause));
    } finally {
      setBusy(false);
    }
  }
  return (
    <form onSubmit={submit} className="template-settings">
      <h3>Dateinamenvorlagen</h3>
      <label>
        Modelle
        <input
          required
          spellCheck={false}
          value={draft.model}
          onChange={(e) => setDraft({ ...draft, model: e.target.value })}
        />
      </label>
      <label>
        Gridfinity
        <input
          required
          spellCheck={false}
          value={draft.gridfinity}
          onChange={(e) => setDraft({ ...draft, gridfinity: e.target.value })}
        />
      </label>
      <p className="muted">
        <code>{"{name}"}</code> steht für den Modellnamen. Bei Gridfinity kannst
        du <code>{"{grid}"}</code> (3x2), <code>{"{u}"}</code> (2u) und{" "}
        <code>{"{lip}"}</code> (Stapelrand) ergänzen. PrintShelf fügt die
        Dateiendung hinzu.
      </p>
      {error && (
        <p role="alert" className="warn" data-tone="error">
          {error}
        </p>
      )}
      <div className="tools-wrap">
        <button type="submit" className="secondary" disabled={!changed || busy}>
          Vorlagen speichern
        </button>
        <button
          type="button"
          className="text-btn"
          disabled={busy}
          onClick={() => {
            setDraft(empty.templates);
            setError("");
          }}
        >
          Standard einsetzen
        </button>
      </div>
    </form>
  );
}
