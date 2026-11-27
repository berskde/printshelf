import { useState, type FormEvent } from "react";
import { api, err, type Printer } from "./data";

export function PrinterSettings({
  printer,
  saved,
}: {
  printer: Printer;
  saved: (printer: Printer) => void;
}) {
  const [name, setName] = useState(printer.name);
  const [width, setWidth] = useState(String(printer.bedWidth || ""));
  const [depth, setDepth] = useState(String(printer.bedHeight || ""));
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const needsBed = Boolean(name.trim() || width || depth);
  const changed = name.trim() !== printer.name ||
    Number(width) !== printer.bedWidth || Number(depth) !== printer.bedHeight;

  async function submit(event: FormEvent) {
    event.preventDefault();
    setBusy(true);
    setError("");
    try {
      const profile = await api<Printer>("savePrinter", {
        name: name.trim(), bedWidth: Number(width), bedHeight: Number(depth),
      });
      setName(profile.name);
      setWidth(String(profile.bedWidth || ""));
      setDepth(String(profile.bedHeight || ""));
      saved(profile);
    } catch (cause) {
      setError(err(cause));
    } finally {
      setBusy(false);
    }
  }

  return (
    <form onSubmit={submit} className="printer-settings">
      <h3>Drucker</h3>
      <label>
        Druckername (optional)
        <input value={name} disabled={busy} onChange={(e) => setName(e.target.value)} />
      </label>
      <div className="two-fields">
        <label>
          Nutzbare Breite (mm)
          <input type="number" min="0.1" step="any" required={needsBed}
            value={width} disabled={busy} onChange={(e) => setWidth(e.target.value)} />
        </label>
        <label>
          Nutzbare Tiefe (mm)
          <input type="number" min="0.1" step="any" required={needsBed}
            value={depth} disabled={busy} onChange={(e) => setDepth(e.target.value)} />
        </label>
      </div>
      <p className="muted">Neue Grundplatten übernehmen diese Druckfläche als Vorgabe.</p>
      {error && (
        <p role="alert" className="warn" data-tone="error">{error}</p>
      )}
      <div className="tools-wrap">
        <button type="submit" className="secondary" disabled={!changed || busy}>
          Drucker speichern
        </button>
      </div>
    </form>
  );
}
