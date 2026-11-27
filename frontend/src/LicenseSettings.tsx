import { useState } from "react";

async function thirdPartyNotices() {
  const response = await fetch("/LICENSES.txt");
  if (!response.ok) throw new Error("Lizenzhinweise konnten nicht geladen werden.");
  return response.text();
}

function LicenseText({ title, load }: { title: string; load: () => Promise<string> }) {
  const [text, setText] = useState("");
  const [failed, setFailed] = useState(false);

  return (
    <details onToggle={async event => {
      if (!event.currentTarget.open || text) return;
      setFailed(false);
      try {
        setText(await load());
      } catch {
        setFailed(true);
      }
    }}>
      <summary>{title}</summary>
      {failed
        ? <p role="alert">Der Lizenztext konnte nicht geladen werden.</p>
        : <pre className="license-text" tabIndex={0} aria-label={title}>{text || "Wird geladen …"}</pre>}
    </details>
  );
}

export function LicenseSettings() {
  return (
    <section className="license-settings">
      <h3>Lizenzen</h3>
      <p>Der eigene PrintShelf-Code steht unter der MIT-Lizenz. Importierte Modelle behalten ihre eigene Lizenz.</p>
      <LicenseText title="MIT-Lizenz für PrintShelf"
        load={async () => (await import("../../LICENSE?raw")).default} />
      <LicenseText title="Lizenzhinweise für Drittanbieter" load={thirdPartyNotices} />
    </section>
  );
}
