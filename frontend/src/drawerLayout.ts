import { gridfinityPath, modelTitle, type DrawerGrid, type DrawerItem, type Model } from "./data";

export const PITCH = 42; // mm per grid cell
export const UNIT = 7; // mm per height unit; stacked bins step by 7 mm per U
export const LIP = 3.548; // Rebuilt 2.0.0 stacking lip above the nominal height
export const CLEARANCE = 0.5; // between neighbouring bins
export const PROFILE = 4.65; // baseplate profile height above the bin seat

/** A bin with its resolved stacking height in mm above the bin seat of the baseplate. */
export type Placed = DrawerItem & {
  z: number;
  /** Top of the bin body, where the next bin would sit. */
  top: number;
  /** Highest point, including the stacking lip. */
  peak: number;
  /** Bins directly below, or none on the baseplate. */
  below: string[];
  issue?: string;
};

/** Bins snap to quarter cells at most; occupancy is tracked per quarter cell. */
const Q = 4;
const q = (v: number) => Math.round(v * Q);
const key = (x: number, y: number) => x + "," + y;

/** The usable area in cells, including GridFlock's half-cell strip at the east or north edge. */
export const extent = (grid: DrawerGrid) => ({
  w: grid.columns + (grid.halfColumn ? 0.5 : 0),
  d: grid.rows + (grid.halfRow ? 0.5 : 0),
});

/**
 * The positions a bin can take, in cells. Its feet decide: bins with
 * whole-cell feet sit on whole cells, half- and quarter-grid feet in between.
 * `feet` is the pitch of the feet in cells from the geometry check; without
 * it, a footprint of partial cells still needs feet at least that fine.
 */
export function step(it: Pick<DrawerItem, "w" | "d">, feet = 1) {
  const fits = (f: number) => [it.w, it.d].every(v => Number.isInteger(Math.round(v * Q) / (Q * f)));
  return Math.min(feet, fits(1) ? 1 : fits(0.5) ? 0.5 : 0.25);
}
export const snap = (v: number, by: number) => Math.round(v / by) * by;

/** The quarter cells below a bin. */
export function cells(it: Pick<DrawerItem, "x" | "y" | "w" | "d">) {
  const out: [number, number][] = [];
  for (let x = q(it.x); x < q(it.x + it.w); x++)
    for (let y = q(it.y); y < q(it.y + it.d); y++) out.push([x, y]);
  return out;
}
/** Area in cells. */
export const area = (quarters: number) => quarters / (Q * Q);

/**
 * Stack the bins in list order. Each bin rests on the highest bin below its
 * footprint, like a bin set down from above.
 */
export function stack(items: DrawerItem[], grid: DrawerGrid): Placed[] {
  const surface = new Map<string, { top: number; lip: boolean; id: string }>();
  const { w, d } = extent(grid);
  return items.map(it => {
    const footprint = cells(it);
    let z = 0;
    for (const [x, y] of footprint) z = Math.max(z, surface.get(key(x, y))?.top ?? 0);
    const below = new Set<string>();
    let issue: string | undefined;
    if (q(it.x) < 0 || q(it.y) < 0 || q(it.x + it.w) > q(w) || q(it.y + it.d) > q(d))
      issue = "Ragt über die Grundplatte hinaus.";
    else if (z > 0) {
      let gaps = 0, lipless = 0;
      for (const [x, y] of footprint) {
        const under = surface.get(key(x, y));
        if (!under || under.top !== z) gaps++;
        else {
          below.add(under.id);
          if (!under.lip) lipless++;
        }
      }
      if (gaps) issue = `Liegt nicht eben auf: ${Math.round((100 * gaps) / footprint.length)} % der Grundfläche haben keine Auflage auf gleicher Höhe.`;
      else if (lipless) issue = "Der Behälter darunter hat keinen Stapelrand.";
    }
    const top = z + UNIT * it.u;
    for (const [x, y] of footprint) surface.set(key(x, y), { top, lip: it.lip, id: it.id });
    return { ...it, z, top, peak: top + (it.lip ? LIP : 0), below: [...below], issue };
  });
}

/** The first position on the baseplate with no bin in the footprint, from the back left. */
export function freeSpot(items: DrawerItem[], grid: DrawerGrid, w: number, d: number, feet?: number) {
  const taken = new Set(items.flatMap(it => cells(it).map(([x, y]) => key(x, y))));
  const by = step({ w, d }, feet), size = extent(grid);
  for (let y = snap(size.d - d, by); y >= 0; y -= by)
    for (let x = 0; x + w <= size.w; x += by)
      if (cells({ x, y, w, d }).every(([cx, cy]) => !taken.has(key(cx, cy)))) return { x, y };
  return { x: 0, y: Math.max(0, snap(size.d - d, by)) };
}

/** Keep a bin on the baseplate, on a position its feet fit. See `step` for `feet`. */
export function clampItem<T extends Pick<DrawerItem, "x" | "y" | "w" | "d">>(it: T, grid: DrawerGrid, feet?: number): T {
  const by = step(it, feet), size = extent(grid);
  const fit = (v: number, span: number) => Math.max(0, Math.min(snap(v, by), Math.floor((span + 1e-9) / by) * by));
  return { ...it, x: fit(it.x, size.w - it.w), y: fit(it.y, size.d - it.d) };
}

export type CatalogBin = {
  path: string;
  title: string;
  /** Subfolder below Gridfinity, which the collection uses as category. */
  category: string;
  w: number;
  d: number;
  u: number;
  lip: boolean;
  /** Pitch of the feet in cells from the geometry check, if finer than whole cells. */
  feet?: number;
};

/** A bin size in cells: a positive multiple of a quarter cell. */
const gridSize = (n: number) => n >= 0.25 && Number.isInteger(Math.round(n * 1e6) / 1e6 * Q);
const whole = (n: number) => Number.isInteger(n) && n >= 1;
const decimal = (s: string) => Number(s.replace(",", "."));

/** A Gridfinity model the planner cannot place, with the reason. */
export type SkippedBin = { path: string; title: string; category: string; reason: string };

/**
 * The grid size of a bin from its outer dimension: Gridfinity bins measure
 * 42 mm per cell less 0.5 mm clearance, also for half and quarter cells.
 */
export function cellsFromSize(mm: number) {
  const n = Math.round(((mm + CLEARANCE) / PITCH) * Q) / Q;
  return n >= 0.25 && Math.abs(n * PITCH - CLEARANCE - mm) <= 0.6 ? n : 0;
}

/**
 * Gridfinity bins with a known footprint. The geometry check recognises
 * Rebuilt feet on the 42 mm and 21 mm pitch. Manual details come next, then
 * the outer dimensions, which also cover quarter-grid bins.
 */
export function catalog(models: Model[]): { bins: CatalogBin[]; skipped: SkippedBin[] } {
  const bins: CatalogBin[] = [], skipped: SkippedBin[] = [];
  for (const m of models) {
    if (!gridfinityPath(m.folder) || m.error) continue;
    const entry = { path: m.path, title: modelTitle(m), category: category(m.path) };
    const reports = m.reports || [];
    if (reports.length > 1) {
      skipped.push({ ...entry, reason: `Die Datei enthält ${reports.length} Objekte. Der Planer setzt nur einzelne Behälter.` });
      continue;
    }
    const r = reports[0];
    let w = 0, d = 0, u = 0, lip: boolean | undefined;
    const manual = m.manual?.grid?.match(/^\s*(\d+(?:[.,]\d+)?)\s*[x×*]\s*(\d+(?:[.,]\d+)?)\s*$/i);
    if (r && gridSize(r.x) && gridSize(r.y)) [w, d] = [r.x, r.y];
    else if (manual) [w, d] = [decimal(manual[1]), decimal(manual[2])];
    else if (m.dimensions) [w, d] = [cellsFromSize(m.dimensions.x), cellsFromSize(m.dimensions.y)];
    if (!gridSize(w) || !gridSize(d)) {
      skipped.push({ ...entry, reason: manual
        ? `Das Rastermaß „${m.manual!.grid}“ ist kein Vielfaches von 0,25.`
        : "Rastermaß unbekannt. Trage es in der Detailansicht ein, z. B. 0,25 × 0,5." });
      continue;
    }
    if (r?.u && r.u > 0) u = r.u;
    else if (m.manual?.u && whole(decimal(m.manual.u))) u = decimal(m.manual.u);
    const reported = r?.lip;
    if (typeof reported === "boolean") lip = reported;
    else if (reported) lip = /^mit/i.test(reported);
    else if (m.manual?.lip) lip = /^mit/i.test(m.manual.lip);
    if (!u && m.dimensions) u = Math.max(1, Math.round((m.dimensions.z - (lip ? LIP : 0)) / UNIT));
    if (!u) {
      skipped.push({ ...entry, reason: "Höhe in U unbekannt. Trage sie in der Detailansicht ein." });
      continue;
    }
    const feet = r?.pitch && r.pitch < PITCH ? r.pitch / PITCH : undefined;
    bins.push({ ...entry, w, d, u, lip: lip ?? false, ...(feet && { feet }) });
  }
  return { bins, skipped };
}

/** The category of a bin path, empty for bins directly in Gridfinity. */
export const category = (path: string) => path.split("/").slice(1, -1).join(" / ");

export function itemTitle(it: DrawerItem, models: Map<string, CatalogBin>) {
  return it.label?.trim() || (it.model && models.get(it.model)?.title) ||
    (it.model ? it.model.split("/").at(-1)!.replace(/\.(3mf|stl)$/i, "") : "Neuer Behälter");
}
