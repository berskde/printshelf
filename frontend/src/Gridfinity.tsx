import { Shield } from "lucide-react";
import { collator, type Manual, type Model } from "./data";

export const lipLabel = (raw: string | boolean) =>
  typeof raw === "boolean"
    ? raw
      ? "mit Stapelrand"
      : "ohne Stapelrand"
    : raw.replace(/^(mit|ohne)[- ]stapelrand$/i, "$1 Stapelrand");
export function values(m: Model): {
  grid: string[];
  u: string[];
  lip: string[];
} {
  const grid: string[] = [],
    u: string[] = [],
    lip: string[] = [];
  for (const r of m.reports || []) {
    if (r.x > 0 && r.y > 0) grid.push(r.x + " × " + r.y);
    if (r.u > 0) u.push(String(r.u));
    if (typeof r.lip === "boolean")
      lip.push(r.lip ? "mit Stapelrand" : "ohne Stapelrand");
    else if (r.lip) lip.push(lipLabel(r.lip));
  }
  if (m.manual?.grid) grid.push(m.manual.grid);
  if (m.manual?.u) u.push(m.manual.u);
  if (m.manual?.lip) lip.push(lipLabel(m.manual.lip));
  return { grid, u, lip };
}

export type Filters = { grid: string; u: string; lip: string };
export const initialFilters: Filters = { grid: "", u: "", lip: "" };

export function GridfinityFilters({
  base,
  filters,
  setFilters,
}: {
  base: Model[];
  filters: Filters;
  setFilters: (next: Filters) => void;
}) {
  return (
    <div className="filter-panel">
      {(["grid", "u", "lip"] as const).map((k, i) => (
        <label key={k}>
          {["Rastermaß", "U-Höhe", "Stapelrand"][i]}
          <select
            value={filters[k]}
            onChange={(e) => setFilters({ ...filters, [k]: e.target.value })}
          >
            <option value="">Alle</option>
            {[
              ...new Set([
                ...base.flatMap((m) => values(m)[k]),
                ...(filters[k] ? [filters[k]] : []),
              ]),
            ]
              .sort(collator.compare)
              .map((v) => (
                <option key={v}>{v}</option>
              ))}
          </select>
        </label>
      ))}
      <button className="text-btn" onClick={() => setFilters(initialFilters)}>
        Zurücksetzen
      </button>
    </div>
  );
}

function findingTone(status?: string) {
  if (status === "entspricht der Referenz") return "success";
  if (status === "Abweichung") return "warning";
  return "neutral";
}

export function GridfinityReport({ m }: { m: Model }) {
  const findings = (m.reports || []).flatMap((r) => [r.grid, r.height, r.rim]);
  const overall = findings.some((f) => f?.status === "Abweichung")
    ? "Abweichung"
    : findings.length &&
        findings.every((f) => f?.status === "entspricht der Referenz")
      ? "entspricht der Referenz"
      : "nicht eindeutig prüfbar";
  if (!m.reports?.length) return null;
  return (
    <section className="detail-section">
      <h3>
        <Shield size={19} aria-hidden="true" /> Gridfinity-Prüfung{" "}
        <small>Rebuilt 2.0.0</small>
      </h3>
      <p className="muted">Gesamtbefund · <span className="result" data-tone={findingTone(overall)}>{overall}</span></p>
      {m.reports.map((r, i) => (
        <div className="report" key={i}>
          <h4>{r.name || "Instanz " + (i + 1)}</h4>
          {(
            [
              [
                "Rastermaß",
                r.grid,
                r.x > 0 && r.y > 0 ? r.x + " × " + r.y : "",
              ],
              ["Höhe", r.height, r.u > 0 ? r.u + " U" : ""],
              ["Stapelrand", r.rim, lipLabel(r.lip)],
            ] as const
          ).map(([label, f, value]) => (
            <div className="report-line" key={label}>
              <div>
                <b>{label}</b> {value}
              </div>
              <div>
                <span className="result" data-tone={findingTone(f?.status)}>
                  {f?.status || "nicht eindeutig prüfbar"}
                </span>
                {f?.detail && <small>{f.detail}</small>}
              </div>
            </div>
          ))}
          {r.heightMM > 0 && (
            <p className="mono">
              Gesamthöhe{" "}
              {r.heightMM.toLocaleString("de-DE", {
                maximumFractionDigits: 3,
              })}{" "}
              mm
            </p>
          )}
        </div>
      ))}
    </section>
  );
}

export function GridfinityFields({
  manual,
  setManual,
}: {
  manual: Manual;
  setManual: (next: Manual) => void;
}) {
  return (
    <fieldset className="grid-fields">
      <legend>Gridfinity</legend>
      <div className="two-fields">
        <label>
          Rastermaß (X × Y)
          <input
            value={manual.grid}
            onChange={(e) => setManual({ ...manual, grid: e.target.value })}
            placeholder="z. B. 3 × 2"
          />
        </label>
        <label>
          Rasterhöhe (U)
          <input
            type="number"
            min="0"
            step="any"
            value={manual.u}
            onChange={(e) => setManual({ ...manual, u: e.target.value })}
          />
        </label>
      </div>
      <label>
        Stapelrand
        <select
          value={manual.lip}
          onChange={(e) => setManual({ ...manual, lip: e.target.value })}
        >
          <option value="">Keine Angabe</option>
          <option>mit Stapelrand</option>
          <option>ohne Stapelrand</option>
        </select>
      </label>
    </fieldset>
  );
}

export function GridfinityFacts({ m }: { m: Model }) {
  const reports = m.reports || [];
  const facts = new Set<string>();
  for (const r of reports) {
    const grid = r.x > 0 && r.y > 0 ? r.x + " × " + r.y : "";
    const line = [
      grid && "Raster " + grid,
      r.u > 0 && r.u + " U",
      lipLabel(r.lip),
    ]
      .filter(Boolean)
      .join(" · ");
    if (line) facts.add(line);
  }
  const manual = [
    m.manual?.grid && "Raster " + m.manual.grid,
    m.manual?.u && m.manual.u + " U",
    m.manual?.lip && lipLabel(m.manual.lip),
  ]
    .filter(Boolean)
    .join(" · ");
  return (
    <>
      {!!facts.size && <small>{[...facts].join(" / ")}</small>}
      {manual && <small>Manuell · {manual}</small>}
    </>
  );
}
