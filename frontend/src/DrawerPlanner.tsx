import { useEffect, useMemo, useRef, useState, type KeyboardEvent, type ReactNode } from "react";
import {
  CopyPlus, ExternalLink, Hammer, MousePointer2, PackagePlus, Redo2, RotateCcw, RotateCw, Save,
  Search, SquarePlus, Trash2, TriangleAlert, Undo2,
} from "lucide-react";
import { Dialog } from "./Dialog";
import { BinForm } from "./BinForm";
import {
  api, collator, err, millimetres, type DrawerItem, type DrawerState, type Model, type Project,
} from "./data";
import { area, catalog, category, cells, clampItem, extent, freeSpot, itemTitle, stack, step, type CatalogBin } from "./drawerLayout";
import { DrawerScene, sceneItems, type SceneItem } from "./DrawerScene";
import { ViewCube, type CubeHandle } from "./ViewCube";

type Preview = { id: string; x: number; y: number };
type Source = CatalogBin | "new";
const newId = () => crypto.randomUUID();
const lipText = (lip: boolean) => (lip ? "mit Stapelrand" : "ohne Stapelrand");
const cellsText = (n: number) => millimetres.format(n);
const size = (it: { w: number; d: number; u: number }) => `${cellsText(it.w)} × ${cellsText(it.d)} · ${it.u} U`;
const NO_CATEGORY = "Ohne Kategorie";

/** A number field that applies only valid sizes and keeps the text while typing. */
function SizeInput({ value, unit, max, set }: { value: number; unit: number; max: number; set: (n: number) => void }) {
  const [text, setText] = useState(String(value));
  const [focused, setFocused] = useState(false);
  const valid = (n: number) => n >= unit && n <= max && Number.isInteger(Math.round(n * 1e6) / 1e6 / unit);
  useEffect(() => {
    if (!focused) setText(String(value));
  }, [value, focused]);
  return (
    <input type="number" min={unit} max={max} step={unit} value={text}
      aria-invalid={!valid(Number(text))}
      onFocus={() => setFocused(true)} onBlur={() => setFocused(false)}
      onChange={e => {
        setText(e.target.value);
        const n = e.target.valueAsNumber;
        if (valid(n) && n !== value) set(n);
      }} />
  );
}

export default function DrawerPlanner({
  project, root, models, online, binFolders, openModel, refresh, close,
}: {
  project: Project;
  root: string;
  models: Model[];
  online: boolean;
  binFolders: string[];
  openModel: (path: string) => void;
  refresh: () => void;
  close: () => void;
}) {
  const [state, setState] = useState<DrawerState>();
  const [loadError, setLoadError] = useState("");
  const [items, setItems] = useState<DrawerItem[]>([]);
  const [height, setHeight] = useState(0);
  const [saved, setSaved] = useState("");
  const [past, setPast] = useState<DrawerItem[][]>([]);
  const [future, setFuture] = useState<DrawerItem[][]>([]);
  const [selected, setSelected] = useState<string | null>(null);
  const [preview, setPreview] = useState<Preview>();
  const [tab, setTab] = useState<"bins" | "parts">("bins");
  const [search, setSearch] = useState("");
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");
  const [sceneStatus, setSceneStatus] = useState<{ message: string; error?: boolean }>({ message: "Grundplatte wird geladen …" });
  const [seat, setSeat] = useState(0);
  const [discard, setDiscard] = useState(false);
  const [binDraft, setBinDraft] = useState<DrawerItem>();
  const host = useRef<HTMLDivElement>(null), scene = useRef<DrawerScene>(null), cube = useRef<CubeHandle>(null);
  const dragged = useRef<Source>(undefined);

  useEffect(() => {
    let live = true;
    api<DrawerState>("drawer", { folder: project.folder }, root).then(s => {
      if (!live) return;
      setState(s);
      setItems(s.drawer.items);
      setHeight(s.drawer.height ?? 0);
      setSaved(JSON.stringify({ items: s.drawer.items, height: s.drawer.height ?? 0 }));
    }, e => live && setLoadError(err(e)));
    return () => { live = false; };
  }, [project.folder, root]);

  const { bins, skipped } = useMemo(() => catalog(models), [models]);
  const binsByPath = useMemo(() => new Map(bins.map(b => [b.path, b])), [bins]);
  const modelsByPath = useMemo(() => new Map(models.map(m => [m.path, m])), [models]);
  // The geometry check decides how finely a saved bin can move, also for
  // bins placed before it recognised their feet.
  const feet = (it: DrawerItem) => (it.model ? binsByPath.get(it.model)?.feet : undefined);
  const grid = state?.grid;
  const dirty = Boolean(state) && JSON.stringify({ items, height }) !== saved;

  // While dragging, the moving bin is lifted above the others.
  const shown = useMemo(() => {
    if (!preview) return items;
    const moving = items.find(it => it.id === preview.id);
    return moving ? [...items.filter(it => it.id !== preview.id), { ...moving, x: preview.x, y: preview.y }] : items;
  }, [items, preview]);
  const placed = useMemo(() => (grid ? stack(shown, grid) : []), [shown, grid]);
  const missing = (it: DrawerItem) => Boolean(it.model && !modelsByPath.has(it.model));
  const items3d = useMemo(() => sceneItems(placed, modelsByPath, binsByPath, selected, height, seat),
    [placed, modelsByPath, binsByPath, selected, height, seat]);

  function change(next: DrawerItem[]) {
    setPast(h => [...h.slice(-99), items]);
    setFuture([]);
    setItems(next);
    setError("");
  }
  const update = (id: string, patch: Partial<DrawerItem>) =>
    change(items.map(it => (it.id === id ? clampItem({ ...it, ...patch }, grid!, feet(it)) : it)));
  function travel(from: DrawerItem[][], to: (f: (h: DrawerItem[][]) => DrawerItem[][]) => void, setFrom: typeof setPast) {
    const target = from.at(-1);
    if (!target) return;
    setFrom(h => h.slice(0, -1));
    to(h => [...h, items]);
    setItems(target);
    if (selected && !target.some(it => it.id === selected)) setSelected(null);
  }
  const undo = () => travel(past, setFuture, setPast);
  const redo = () => travel(future, setPast, setFuture);

  // The scene calls back through a ref, so it always sees the current state.
  const handlers = useRef({
    select: (_: string | null) => {},
    move: (_id: string, _x: number, _y: number, _done: boolean) => {},
    drop: (_x: number, _y: number) => {},
  });
  handlers.current = {
    select: id => setSelected(id),
    move: (id, x, y, done) => {
      if (!done) return setPreview({ id, x, y });
      setPreview(undefined);
      const moving = items.find(it => it.id === id);
      if (moving) change([...items.filter(it => it.id !== id), { ...moving, x, y }]);
    },
    drop: (x, y) => {
      const source = dragged.current;
      dragged.current = undefined;
      if (source) add(source, { x, y });
    },
  };

  // The collection view reloads its project list, so depend on values only.
  const { folder } = project, { width: plateWidth, height: plateDepth } = project.params;
  const latest = useRef({ sceneItems: [] as SceneItem[], height: 0 });
  useEffect(() => {
    if (!grid || !host.current) return;
    const query = new URLSearchParams({ folder, root, assembled: "1" });
    const s = new DrawerScene(host.current, {
      width: plateWidth,
      height: plateDepth,
      grid,
      plate: `/baseplate-mesh?${query}`,
      select: id => handlers.current.select(id),
      move: (id, x, y, done) => handlers.current.move(id, x, y, done),
      drop: (x, y) => handlers.current.drop(x, y),
      status: (message, error) => setSceneStatus({ message, error }),
      seat: setSeat,
      orient: view => cube.current?.orient(view),
    });
    s.setItems(latest.current.sceneItems);
    s.setDrawerHeight(latest.current.height);
    scene.current = s;
    return () => {
      scene.current = null;
      s.dispose();
    };
  }, [grid, folder, plateWidth, plateDepth, root]);
  useEffect(() => {
    latest.current.sceneItems = items3d;
    scene.current?.setItems(items3d);
  }, [items3d]);
  useEffect(() => {
    latest.current.height = height;
    scene.current?.setDrawerHeight(height);
  }, [height]);

  function add(source: Source, at?: { x: number; y: number }) {
    if (!grid) return;
    const bin = source === "new"
      ? { w: 1, d: 1, u: 3, lip: true }
      : { model: source.path, w: source.w, d: source.d, u: source.u, lip: source.lip };
    const pitch = source === "new" ? undefined : source.feet;
    const room = extent(grid);
    if (bin.w > room.w || bin.d > room.d) {
      if (bin.d <= room.w && bin.w <= room.d) [bin.w, bin.d] = [bin.d, bin.w];
      else return setError("Dieser Behälter ist größer als die Grundplatte.");
    }
    const turned = source !== "new" && bin.w !== source.w;
    // A dropped bin is centred on the pointer.
    const spot = at ? { x: at.x - bin.w / 2, y: at.y - bin.d / 2 } : freeSpot(items, grid, bin.w, bin.d, pitch);
    const it = clampItem({ id: newId(), ...bin, ...spot, ...(turned && { rotation: 90 }) }, grid, pitch);
    change([...items, it]);
    setSelected(it.id);
  }
  /** Turn a bin by a quarter, clockwise (1) or counter-clockwise (-1). */
  function rotate(it: DrawerItem, direction: 1 | -1 = 1) {
    const room = extent(grid!);
    if (it.d > room.w || it.w > room.d) return setError("Gedreht passt der Behälter nicht auf die Grundplatte.");
    const rotation = ((it.rotation ?? 0) + direction * 90 + 360) % 360;
    update(it.id, { w: it.d, d: it.w, rotation: rotation || undefined });
  }
  function remove(id: string) {
    change(items.filter(it => it.id !== id));
    setSelected(null);
  }
  function duplicate(it: DrawerItem) {
    const copy = { ...it, id: newId(), ...freeSpot(items, grid!, it.w, it.d, feet(it)) };
    change([...items, copy]);
    setSelected(copy.id);
  }
  async function save() {
    setSaving(true);
    setError("");
    try {
      const s = await api<DrawerState>("saveDrawer", {
        folder: project.folder,
        drawer: { version: 1, ...(height > 0 && { height }), items },
        expectedHash: state!.hash,
      }, root);
      setState(old => ({ ...old!, hash: s.hash }));
      setSaved(JSON.stringify({ items, height }));
      return true;
    } catch (e) {
      setError(err(e));
      return false;
    } finally {
      setSaving(false);
    }
  }
  const attemptClose = () => (dirty ? setDiscard(true) : close());

  function key(e: KeyboardEvent) {
    const mod = e.ctrlKey || e.metaKey, k = e.key.toLowerCase();
    if (mod && (k === "y" || (k === "z" && e.shiftKey))) {
      e.preventDefault();
      return redo();
    }
    if (mod && k === "z") {
      e.preventDefault();
      return undo();
    }
    const it = items.find(i => i.id === selected);
    if (!it) return;
    const moves: Record<string, [number, number]> = { ArrowLeft: [-1, 0], ArrowRight: [1, 0], ArrowUp: [0, 1], ArrowDown: [0, -1] };
    if (moves[e.key]) {
      e.preventDefault();
      const by = step(it, feet(it)), [dx, dy] = moves[e.key].map(v => v * by);
      // A moved bin is set down again on top of its new position.
      change([...items.filter(i => i.id !== it.id), clampItem({ ...it, x: it.x + dx, y: it.y + dy }, grid!, feet(it))]);
    } else if (k === "r" && !mod) rotate(it, e.shiftKey ? -1 : 1);
    else if (e.key === "Delete" || e.key === "Backspace") {
      e.preventDefault();
      remove(it.id);
    }
  }

  const current = placed.find(p => p.id === selected);
  const query = search.trim().toLocaleLowerCase("de");
  const groups = new Map<string, CatalogBin[]>();
  for (const b of bins) {
    if (query && ![b.title, b.path].some(t => t.toLocaleLowerCase("de").includes(query))) continue;
    const name = b.category || NO_CATEGORY;
    groups.set(name, [...(groups.get(name) ?? []), b]);
  }
  const categories = [...groups.keys()].sort((a, b) =>
    a === NO_CATEGORY ? 1 : b === NO_CATEGORY ? -1 : collator.compare(a, b));
  const floor = new Set(placed.filter(p => p.z === 0).flatMap(p => cells(p).map(c => c.join(","))));
  const peak = placed.reduce((h, p) => Math.max(h, p.peak), 0);
  const tooHigh = height > 0 ? placed.filter(p => seat + p.peak > height) : [];
  const issues = placed.filter(p => p.issue || tooHigh.includes(p)).length;

  const parts = new Map<string, { title: string; size: string; count: number; model?: string; planned: boolean }>();
  for (const it of items) {
    const ref = it.model ?? `new:${Math.min(it.w, it.d)}x${Math.max(it.w, it.d)}x${it.u}x${it.lip}:${it.label ?? ""}`;
    const entry = parts.get(ref) ?? {
      title: it.model ? itemTitle({ ...it, label: "" }, binsByPath) : it.label?.trim() || "Neuer Behälter",
      size: size(it), count: 0, model: it.model, planned: !it.model,
    };
    entry.count++;
    parts.set(ref, entry);
  }

  const catalogEntry = (source: Source, icon: ReactNode, title: string, detail: string) => (
    <button type="button" draggable title={source === "new" ? undefined : source.path}
      onDragStart={e => {
        dragged.current = source;
        e.dataTransfer.setData("application/x-printshelf-bin", source === "new" ? "new" : source.path);
        e.dataTransfer.effectAllowed = "copy";
      }}
      onClick={() => add(source)}>
      {icon}
      <span><strong>{title}</strong><small>{detail}</small></span>
    </button>
  );

  return (
    <Dialog title={`Schublade planen · ${project.params.name}`} close={attemptClose} wide busy={saving}>
      <div className="dialog-body drawer-planner">
        {loadError ? (
          <p className="warn" data-tone="error" role="alert">{loadError}</p>
        ) : !grid ? (
          <p role="status">Anordnung wird geladen …</p>
        ) : extent(grid).w === 0 || extent(grid).d === 0 ? (
          <p className="warn" role="alert">Auf dieser Grundplatte ist kein ganzes Rasterfeld für Behälter vorhanden.</p>
        ) : (
          <>
            <div className="drawer-stage">
              <div className="viewer drawer-viewer" tabIndex={0} onKeyDown={key}
                aria-label="3D-Ansicht der Schublade. Pfeiltasten verschieben, R dreht, Entf entfernt den gewählten Behälter.">
                <div ref={host} className="viewport" />
                {sceneStatus.message && (
                  <div className="viewer-msg" role={sceneStatus.error ? "alert" : "status"} data-tone={sceneStatus.error ? "error" : "neutral"}>
                    {sceneStatus.message}
                  </div>
                )}
                <div className="drawer-history">
                  <button type="button" className="secondary" disabled={!past.length} onClick={undo} title="Rückgängig (Strg+Z)">
                    <Undo2 size={15} /> Rückgängig
                  </button>
                  <button type="button" className="secondary" disabled={!future.length} onClick={redo} title="Wiederholen (Strg+Y)">
                    <Redo2 size={15} /> Wiederholen
                  </button>
                </div>
                <ViewCube handle={cube} look={dir => scene.current?.lookFrom(dir)} roll={d => scene.current?.roll(d)} home={() => scene.current?.home()} />
                <div className="viewer-help">
                  <MousePointer2 size={13} /> Behälter ziehen zum Verschieben und Stapeln · Hintergrund ziehen zum Drehen · R dreht · Entf entfernt
                </div>
              </div>
              <div className="facts drawer-facts">
                <span>Raster<strong>{grid.columns} × {grid.rows}{(grid.halfColumn || grid.halfRow) && " + halbe Felder"}</strong></span>
                <span>Belegt<strong>{cellsText(area(floor.size))} von {cellsText(extent(grid).w * extent(grid).d)} Feldern</strong></span>
                <span>Behälter<strong>{items.length}</strong></span>
                <span>Höchster Punkt<strong>{items.length ? `${millimetres.format(seat + peak)} mm` : "–"}</strong></span>
                <label className="drawer-height">
                  Nutzbare Höhe
                  <strong>
                    <input type="number" min={0} step="any" value={height || ""} placeholder="–"
                      aria-label="Nutzbare Höhe in mm" onChange={e => setHeight(Math.max(0, e.target.valueAsNumber || 0))} />
                    {" "}mm
                  </strong>
                </label>
              </div>
              {issues > 0 && (
                <p className="warn" role="status">
                  <TriangleAlert size={18} />
                  <span>
                    {issues === 1 ? "Ein Behälter ist" : `${issues} Behälter sind`} rot markiert. Wähle sie aus, um den Grund zu sehen.
                    {tooHigh.length > 0 && ` ${tooHigh.length === 1 ? "Ein Behälter ragt" : `${tooHigh.length} Behälter ragen`} über die nutzbare Höhe.`}
                  </span>
                </p>
              )}
            </div>
            <aside className="drawer-side">
              {current ? (
                <section className="drawer-selected form-grid" aria-label="Ausgewählter Behälter">
                  <header>
                    <h3>{itemTitle(current, binsByPath)}</h3>
                    <button type="button" className="icon" onClick={() => rotate(current, -1)} title="Gegen den Uhrzeigersinn drehen (Umschalt+R)" aria-label="Gegen den Uhrzeigersinn drehen"><RotateCcw size={16} /></button>
                    <button type="button" className="icon" onClick={() => rotate(current)} title="Im Uhrzeigersinn drehen (R)" aria-label="Im Uhrzeigersinn drehen"><RotateCw size={16} /></button>
                    <button type="button" className="icon" onClick={() => duplicate(current)} title="Duplizieren" aria-label="Duplizieren"><CopyPlus size={16} /></button>
                    <button type="button" className="icon delete-action" onClick={() => remove(current.id)} title="Entfernen (Entf)" aria-label="Entfernen"><Trash2 size={16} /></button>
                  </header>
                  <p className="muted">
                    {current.model ? (missing(current) ? "Datei nicht in der Sammlung gefunden" : current.model) : "Noch keine Datei"}
                  </p>
                  <dl>
                    {current.model && <div><dt>Kategorie</dt><dd>{category(current.model) || NO_CATEGORY}</dd></div>}
                    <div><dt>Größe</dt><dd>{size(current)}, {lipText(current.lip)}</dd></div>
                    <div><dt>Drehung</dt><dd>{current.rotation ?? 0}°</dd></div>
                    <div><dt>Position</dt><dd>Spalte {cellsText(current.x + 1)}, Reihe {cellsText(extent(grid).d - current.y - current.d + 1)}</dd></div>
                    <div><dt>Auflage</dt><dd>{current.z === 0 ? "Grundplatte" : `gestapelt in ${millimetres.format(current.z)} mm Höhe`}</dd></div>
                  </dl>
                  {current.issue && <p className="warn" data-tone="error"><TriangleAlert size={16} /> <span>{current.issue}</span></p>}
                  {tooHigh.includes(current) && (
                    <p className="warn" data-tone="error"><TriangleAlert size={16} /> <span>Ragt {millimetres.format(seat + current.peak - height)} mm über die nutzbare Höhe.</span></p>
                  )}
                  <label>
                    Beschriftung
                    <input value={current.label ?? ""} placeholder="z. B. M3-Schrauben" maxLength={200}
                      onChange={e => update(current.id, { label: e.target.value || undefined })} />
                  </label>
                  {!current.model && (
                    <div className="drawer-new-fields">
                      {(["w", "d", "u"] as const).map(k => (
                        <label key={k}>
                          {{ w: "Breite", d: "Tiefe", u: "Höhe (U)" }[k]}
                          <SizeInput value={current[k]} unit={k === "u" ? 1 : 0.25}
                            max={k === "w" ? extent(grid).w : k === "d" ? extent(grid).d : 64}
                            set={n => update(current.id, { [k]: n })} />
                        </label>
                      ))}
                      <label className="check">
                        <input type="checkbox" checked={current.lip} onChange={e => update(current.id, { lip: e.target.checked })} />
                        Stapelrand
                      </label>
                      <small className="muted">Breite und Tiefe in Rasterfeldern, auch 0,5 oder 0,25</small>
                    </div>
                  )}
                  <div className="drawer-actions">
                    {current.model && !missing(current) && (
                      <button type="button" className="secondary" onClick={() => openModel(current.model!)}><ExternalLink size={15} /> Im Slicer öffnen</button>
                    )}
                    {!current.model && (
                      <button type="button" className="primary" disabled={!online || step(current) < 1} onClick={() => setBinDraft(current)}
                        title={!online ? "Die Sammlung ist offline" : step(current) < 1 ? "Der Generator erzeugt bisher nur ganze Rasterfelder" : undefined}>
                        <Hammer size={15} /> Datei erzeugen
                      </button>
                    )}
                  </div>
                </section>
              ) : (
                <p className="muted drawer-hint">
                  Wähle einen Behälter in der Ansicht aus oder füge einen aus der Liste hinzu. Behälter, die du auf andere ziehst, werden gestapelt.
                </p>
              )}
              <div className="view-toggle drawer-tabs" role="tablist" aria-label="Seitenleiste">
                <button type="button" role="tab" aria-selected={tab === "bins"} aria-pressed={tab === "bins"} onClick={() => setTab("bins")}>
                  Behälter
                </button>
                <button type="button" role="tab" aria-selected={tab === "parts"} aria-pressed={tab === "parts"} onClick={() => setTab("parts")}>
                  Stückliste{items.length > 0 && ` (${items.length})`}
                </button>
              </div>
              {tab === "bins" ? (
                <div className="drawer-panel drawer-catalog" role="tabpanel">
                  {catalogEntry("new", <SquarePlus size={16} />, "Neuer Behälter", "Größe frei wählen, Datei später erzeugen")}
                  <div className="drawer-search form-grid">
                    <Search size={15} />
                    <input type="search" value={search} onChange={e => setSearch(e.target.value)} placeholder="Einsätze durchsuchen …" aria-label="Einsätze durchsuchen" />
                  </div>
                  {categories.map(name => (
                    <details key={name} open>
                      <summary>{name}<small>{groups.get(name)!.length}</small></summary>
                      <ul>
                        {groups.get(name)!.map(b => (
                          <li key={b.path}>{catalogEntry(b, <PackagePlus size={16} />, b.title, `${size(b)} · ${lipText(b.lip)}${b.feet ? (b.feet === 0.5 ? " · halbe Füße" : " · Viertelfüße") : ""}`)}</li>
                        ))}
                      </ul>
                    </details>
                  ))}
                  {(() => {
                    const shown = skipped.filter(b => !query || [b.title, b.path].some(t => t.toLocaleLowerCase("de").includes(query)));
                    return shown.length > 0 && (
                      <details className="drawer-skipped">
                        <summary>Nicht erkannt<small>{shown.length}</small></summary>
                        <ul>
                          {shown.map(b => (
                            <li key={b.path} title={b.path}>
                              <TriangleAlert size={15} />
                              <span><strong>{b.title}</strong><small>{b.category && `${b.category} · `}{b.reason}</small></span>
                            </li>
                          ))}
                        </ul>
                      </details>
                    );
                  })()}
                  {!bins.length ? (
                    <p className="muted">Unter Gridfinity gibt es noch keine Einsätze mit bekanntem Rastermaß. Trage es in der Detailansicht ein oder plane einen neuen Behälter.</p>
                  ) : !categories.length && <p className="muted">Keine Einsätze gefunden.</p>}
                </div>
              ) : (
                <div className="drawer-panel drawer-parts" role="tabpanel">
                  {parts.size ? (
                    <ul>
                      {[...parts.values()].map(p => (
                        <li key={(p.model ?? "") + p.title + p.size} data-planned={p.planned || undefined}>
                          <strong>{p.count} ×</strong>
                          <span>{p.title}<small>{p.size}{p.planned && " · noch keine Datei"}</small></span>
                        </li>
                      ))}
                    </ul>
                  ) : <p className="muted">Noch keine Behälter in der Schublade.</p>}
                </div>
              )}
            </aside>
          </>
        )}
      </div>
      <footer>
        {discard ? (
          <>
            <span className="drawer-discard">Ungespeicherte Änderungen verwerfen?</span>
            <button type="button" className="secondary" onClick={() => setDiscard(false)}>Weiter planen</button>
            <button type="button" className="secondary delete-action" onClick={close}>Verwerfen</button>
            <button type="button" className="primary" disabled={saving || !online} onClick={async () => { if (await save()) close(); }}>
              <Save size={16} /> Speichern und schließen
            </button>
          </>
        ) : (
          <>
            {error && <span className="drawer-error" role="alert">{error}</span>}
            {!online && <span className="drawer-error" role="status">Die Sammlung ist offline.</span>}
            <button type="button" className="secondary" onClick={attemptClose} disabled={saving}>Schließen</button>
            <button type="button" className="primary" disabled={!state || !dirty || saving || !online} onClick={() => void save()}>
              <Save size={16} /> {saving ? "Wird gespeichert …" : dirty ? "Anordnung speichern" : "Gespeichert"}
            </button>
          </>
        )}
      </footer>
      {binDraft && (
        <BinForm
          root={root}
          initialFolder={binFolders[0]}
          folders={binFolders}
          online={online}
          initialName={binDraft.label?.trim() ?? ""}
          initialBin={{ gridX: binDraft.w, gridY: binDraft.d, heightU: Math.max(2, binDraft.u), compartmentsX: 1, compartmentsY: 1, stackingLip: binDraft.lip, magnetHoles: false }}
          close={() => setBinDraft(undefined)}
          done={path => {
            const id = binDraft.id;
            setBinDraft(undefined);
            // The bin form is modal, so the layout cannot change meanwhile.
            change(items.map(it => (it.id === id ? { ...it, model: path, rotation: undefined, u: Math.max(2, it.u) } : it)));
            refresh();
          }}
        />
      )}
    </Dialog>
  );
}
