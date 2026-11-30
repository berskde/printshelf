import { useState, useEffect, useRef, useCallback, lazy, Suspense } from "react";
import { createRoot } from "react-dom/client";
import { Events } from "@wailsio/runtime";
import {
  Archive,
  Layers3,
  PanelsTopLeft,
  Folder,
  FolderOpen,
  FolderTree,
  ChevronRight,
  Plus,
  Upload,
  Search,
  SlidersHorizontal,
  LayoutGrid,
  Grid3X3,
  List,
  Box,
  HardDrive,
  Unplug,
  Settings2,
  X,
  ArrowDownAZ,
  Printer,
  Trash2,
  Info,
  CircleCheck,
  TriangleAlert,
  CircleX,
} from "lucide-react";
import "@fontsource/barlow/latin-400.css";
import "@fontsource/barlow/latin-500.css";
import "@fontsource/barlow/latin-600.css";
import "@fontsource/barlow/latin-700.css";
import "@fontsource/ibm-plex-mono/latin-400.css";
import {
  api,
  empty,
  err,
  basename,
  previewURL,
  photoURL,
  gridfinityPath,
  modelTitle,
  collator,
  platePath,
  type State,
  type Model,
  type Params,
  type Project,
} from "./data";
import { GridfinityFacts, GridfinityFilters, initialFilters, values, type Filters } from "./Gridfinity";
import { ModelDimensions } from "./ModelDimensions";
import { TemplateSettings } from "./TemplateSettings";
import { PrinterSettings } from "./PrinterSettings";
import { LicenseSettings } from "./LicenseSettings";
import { Dialog } from "./Dialog";
import FileDialog, { type Task } from "./FileDialog";
import { Detail } from "./Detail";
import { DeleteDialog, type DeleteTarget } from "./DeleteDialog";
import { Tree } from "./Tree";
import { Illustration } from "./Illustration";
import { ProjectCard, ProjectDetails, ProjectForm, type PlateView } from "./Projects";
import { BinForm } from "./BinForm";

const DrawerPlanner = lazy(() => import("./DrawerPlanner"));
import "./style.css";
import "./nav.css";

function ModelCard({ m, state, select }: { m: Model; state: State; select: () => void }) {
  const generated = previewURL(m, state.previewFormatVersion);
  const cover = m.photos?.[0] && photoURL(state.root, m, m.photos[0], true);
  const [failed, setFailed] = useState<string[]>([]);
  useEffect(() => setFailed([]), [cover, generated, state.online]);
  const thumbnail = [cover, generated].find(url => url && !failed.includes(url));
  return (
    <button
      className="card"
      onClick={select}
      draggable
      onDragStart={(e) => {
        e.dataTransfer.setData("application/x-printshelf", m.path);
        e.dataTransfer.effectAllowed = "move";
      }}
      title={m.path}
    >
      <div className="thumb">
        {!thumbnail ? (
          <Box size={40} strokeWidth={1} />
        ) : (
          <img
            alt=""
            loading="lazy"
            src={thumbnail}
            onError={() => setFailed(previous => [...previous, thumbnail])}
          />
        )}
        <span className="format">{m.ext.toUpperCase()}</span>
      </div>
      <div className="card-info">
        <strong>{modelTitle(m)}</strong>
        <ModelDimensions model={m} />
        {gridfinityPath(m.folder) && <GridfinityFacts m={m} />}
        <small>
          <Folder size={13} />
          {m.folder || "Sammlungsordner"}
        </small>
        {m.error && <small className="issue">Datei prüfen</small>}
      </div>
    </button>
  );
}
const noticeIcons = { neutral: Info, success: CircleCheck, warning: TriangleAlert, error: CircleX };
type NoticeTone = keyof typeof noticeIcons;
type NoticeData = { message: string; tone: NoticeTone };
function Notice({ message, tone, close }: NoticeData & { close: () => void }) {
  const ref = useRef<HTMLDivElement>(null);
  const Icon = noticeIcons[tone];
  useEffect(() => {
    ref.current?.showPopover?.();
  }, [message]);
  return (
    <div ref={ref} className="toast" data-tone={tone} popover="manual" role={tone === "error" ? "alert" : "status"}>
      <Icon size={17} aria-hidden="true" />
      <span>{message}</span>
      <button onClick={close} aria-label="Meldung schließen">
        <X size={16} />
      </button>
    </div>
  );
}
type Area = "models" | "gridfinity" | "plates";
const areaNames: Record<Area, string> = {
  models: "Modellsammlung", gridfinity: "Einsätze", plates: "Grundplatten",
};

function App({ collectionChanged }: { collectionChanged: () => void }) {
  const [choosingFolder, setChoosingFolder] = useState(false);
  const [projectsLoaded, setProjectsLoaded] = useState(false);
  const [state, setState] = useState<State>(empty),
    [projects, setProjects] = useState<Project[]>([]),
    [readError, setReadError] = useState(""),
    [projectError, setProjectError] = useState("");
  const [area, setArea] = useState<Area>("models"),
    [folder, setFolder] = useState(""),
    [search, setSearch] = useState(""),
    [sort, setSort] = useState(1),
    [list, setList] = useState(false);
  const [filters, setFilters] = useState<Filters>(initialFilters),
    [showFilters, setShowFilters] = useState(false),
    [selected, setSelected] = useState(""),
    [projectFolder, setProjectFolder] = useState("");
  const [task, setTask] = useState<Task>(),
    [deleting, setDeleting] = useState<DeleteTarget>(),
    [draft, setDraft] = useState<{ initial?: Params }>(),
    [binDraft, setBinDraft] = useState(false),
    [planning, setPlanning] = useState(false),
    [plateView, setPlateView] = useState<PlateView>("plan"),
    [drawerRevision, setDrawerRevision] = useState(0),
    [settings, setSettings] = useState(false),
    [notice, setNotice] = useState<NoticeData>();
  const searchRef = useRef<HTMLInputElement>(null),
    pending = useRef(0),
    projectRevision = useRef(0),
    timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  useEffect(() => {
    if (!projectFolder) setPlanning(false);
  }, [projectFolder]);
  const refresh = useCallback(async () => {
    const id = ++pending.current;
    try {
      const s = await api<State>("state");
      if (id === pending.current) {
        setState({ ...s, models: s.models || [], folders: s.folders || [] });
        setReadError("");
      }
    } catch (e) {
      if (id === pending.current) setReadError(err(e));
    }
  }, []);
  useEffect(() => {
    let live = true;
    let t: ReturnType<typeof setTimeout>;
    async function poll() {
      await refresh();
      if (live) t = setTimeout(poll, 2000);
    }
    void poll();
    return () => {
      live = false;
      clearTimeout(t);
    };
  }, [refresh]);
  useEffect(() => {
    let live = true;
    let t: ReturnType<typeof setTimeout>;
    async function poll() {
      try {
        const revision = projectRevision.current;
        const p = await api<Project[]>("projects");
        if (live && revision === projectRevision.current) {
          setProjects(p || []);
          setProjectsLoaded(true);
          setProjectError("");
        }
      } catch (e) {
        if (live) setProjectError(err(e));
      }
      if (live) t = setTimeout(poll, 4000);
    }
    void poll();
    return () => {
      live = false;
      clearTimeout(t);
    };
  }, []);
  useEffect(() => {
    function onKey(e: KeyboardEvent) {
      if (
        (e.ctrlKey || e.metaKey) &&
        e.key.toLowerCase() === "k" &&
        !document.querySelector("dialog[open]")
      ) {
        e.preventDefault();
        searchRef.current?.focus();
      }
    }
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);
  const notify = useCallback((message: string, tone: NoticeTone = "success") => {
    clearTimeout(timer.current);
    setNotice({ message, tone });
    timer.current = setTimeout(() => setNotice(undefined), 7000);
  }, []);
  const gridRoot = state.folders.find(f => f.toLowerCase() === "gridfinity") || "Gridfinity";
  const plateRoot = state.folders.includes("Grundplatten") ? "Grundplatten"
    : state.folders.find(f => f.toLowerCase() === "grundplatten") || "Grundplatten";
  const areaRoot = area === "plates" ? plateRoot : area === "gridfinity" ? gridRoot : "";
  const dest = folder || areaRoot;
  useEffect(
    () =>
      Events.On("printshelf:drop", (ev) => {
        if (document.querySelector("dialog[open]")) return;
        const data = ev.data,
          paths: string[] = Array.isArray(data)
            ? data.flat()
            : data?.paths || [];
        if (paths.length)
          setTask({
            kind: "import",
            paths,
            folder: typeof data?.folder === "string" ? data.folder : dest,
          });
      }),
    [dest],
  );
  async function pick() {
    try {
      const { paths } = await api<{ paths: string[] }>("pickFiles", { folder: dest });
      if (paths?.length) setTask({ kind: "import", paths, folder: dest });
    } catch (e) {
      notify(err(e), "error");
    }
  }
  async function chooseCollection(action: "pickCollection" | "resetCollection") {
    setChoosingFolder(true);
    try {
      const { root } = await api<{ root: string }>(action);
      if (root !== state.root) collectionChanged();
    } catch (e) {
      notify(err(e), "error");
    } finally {
      setChoosingFolder(false);
    }
  }
  async function chooseSlicer() {
    const { slicer } = await api<{ slicer: string }>("pickSlicer");
    if (slicer) {
      await refresh();
      return true;
    }
    return false;
  }
  async function openInSlicer(target: { path: string } | { folder: string }) {
    try {
      if (!state.slicer && !(await chooseSlicer())) return;
      const baseplate = "folder" in target;
      await api(baseplate ? "openBaseplate" : "open", target, state.root);
      notify(baseplate ? "Grundplatte an den Slicer übergeben" : "Datei an den Slicer übergeben");
    } catch (e) {
      notify(err(e), "error");
    }
  }
  async function move(path: string, f: string) {
    try {
      await api("move", { path, folder: f }, state.root);
      await refresh();
      notify(platePath(f) ? "Grundplatte verschoben" : "Modell verschoben");
    } catch (e) {
      notify(err(e), "error");
    }
  }
  function navigate(a: Area, f = "") {
    setArea(a);
    setFolder(f);
    setSearch("");
    setFilters(initialFilters);
    setShowFilters(false);
  }
  function deleted(target: DeleteTarget, warning?: string) {
    setDeleting(undefined);
    if (target.kind === "folder") {
      const parent = target.path.split("/").slice(0, -1).join("/");
      navigate(area, parent === gridRoot || parent === plateRoot ? "" : parent);
      notify("Ordner gelöscht");
    } else if (target.kind === "project") {
      ++projectRevision.current;
      setProjectFolder("");
      setProjects(old => old.filter(p => p.folder !== target.project.folder));
      notify(warning || "Grundplatte gelöscht", warning ? "warning" : "success");
    } else {
      setSelected("");
      notify(platePath(target.model.path) ? "Grundplatte gelöscht" : "Modell gelöscht");
    }
    void refresh();
  }
  const query = search.trim().toLocaleLowerCase("de");
  const allModels = state.models.filter((m) => !platePath(m.path) && !gridfinityPath(m.folder)),
    inserts = state.models.filter((m) => gridfinityPath(m.folder)),
    plates = state.models.filter((m) => platePath(m.path));
  // The manifest owns its entire project folder, including its numbered segments.
  const projectFolders = new Set(projects.map((p) => p.folder));
  function writableFolder(folder: string) {
    if (!platePath(folder)) return true;
    const [areaName, child] = folder.split("/");
    return (
      !child || (projectsLoaded && !projectFolders.has(areaName + "/" + child))
    );
  }
  const loosePlates = plates.filter(m => writableFolder(m.folder));
  const areaModels = area === "models" ? allModels : area === "gridfinity" ? inserts : loosePlates;
  const moduleFolders = state.folders.filter(f =>
    areaRoot ? f.startsWith(areaRoot + "/") && writableFolder(f) : !gridfinityPath(f) && !platePath(f),
  );
  const base = areaModels.filter(
    (m) => !folder || m.folder === folder || m.folder.startsWith(folder + "/"),
  );
  const activeFilters = Object.values(filters).filter(Boolean).length;
  const filtered = base.filter((m) => {
    if (![modelTitle(m), m.name].some(name => name.toLocaleLowerCase("de").includes(query))) return false;
    if (area !== "gridfinity" || !activeFilters) return true;
    const v = values(m);
    return (Object.keys(filters) as (keyof Filters)[]).every(
      (k) => !filters[k] || v[k].includes(filters[k]),
    );
  });
  const visibleProjects = area === "plates" && !folder
    ? projects.filter(p => p.params.name.toLocaleLowerCase("de").includes(query))
    : [];
  const gallery = [
    ...filtered.map(model => ({ title: modelTitle(model), path: model.path, model })),
    ...visibleProjects.map(project => ({ title: project.params.name, path: project.folder, project })),
  ].sort((a, b) => sort * collator.compare(a.title, b.title) || collator.compare(a.path, b.path));
  const project = projects.find(p => p.folder === projectFolder);
  const active = state.models.find((m) => m.path === selected);
  const title = folder ? basename(folder) : areaNames[area];
  const status = readError
    ? { label: "Verbindung unterbrochen", tone: "warning" }
    : !state.root
      ? { label: "Sammlung wird geöffnet", tone: "neutral" }
      : !state.online
        ? { label: "Sammlung offline", tone: "warning" }
        : state.scanning
          ? { label: "Abgleich läuft", tone: "neutral" }
          : { label: "Synchronisiert", tone: "success" };
  const countText = (n: number, singular: string, plural: string) =>
    n + " " + (n === 1 ? singular : plural);
  const itemCount = area === "plates"
    ? countText(base.length + (folder ? 0 : projects.length), "Grundplatte", "Grundplatten")
    : area === "gridfinity" ? countText(base.length, "Einsatz", "Einsätze")
    : countText(base.length, "Modell", "Modelle");
  const folderCount = moduleFolders.filter(f => !folder || f.startsWith(folder + "/")).length;
  const summary = itemCount + " · " + folderCount + " Ordner";
  const dropRoot = { "data-file-drop-target": "", "data-folder": dest };
  function moveTarget(folder: string) {
    return {
      onDragOver: (e: React.DragEvent) => {
        if (e.dataTransfer.types.includes("application/x-printshelf")) e.preventDefault();
      },
      onDrop: (e: React.DragEvent) => {
        const path = e.dataTransfer.getData("application/x-printshelf");
        if (path) {
          e.preventDefault();
          void move(path, folder);
        }
      },
    };
  }
  return (
    <div className="shell">
      <aside className="sidebar">
        <div className="brand">
          <div className="brand-symbol">
            <Layers3 size={29} strokeWidth={2.25} />
          </div>
          PrintShelf
        </div>
        <div className="nav-label">Arbeitsbereich</div>
        <nav aria-label="Arbeitsbereiche">
          <button
            className={area === "models" ? "selected" : ""}
            aria-current={area === "models" ? "page" : undefined}
            onClick={() => navigate("models")}
            data-file-drop-target=""
            data-folder=""
            {...moveTarget("")}
          >
            <Archive /> Modellsammlung <em>{allModels.length}</em>
          </button>
          <div className="workspace-group" role="group" aria-labelledby="gridfinity-group">
            <div className="workspace-group-label" id="gridfinity-group">
              <Grid3X3 size={18} /> Gridfinity
            </div>
            <div className="workspace-children">
              <button
                className={area === "gridfinity" ? "selected" : ""}
                aria-current={area === "gridfinity" ? "page" : undefined}
                onClick={() => navigate("gridfinity")}
                data-file-drop-target="" data-folder={gridRoot} {...moveTarget(gridRoot)}
              >
                <Box /> Einsätze <em>{inserts.length}</em>
              </button>
              <button
                className={area === "plates" ? "selected" : ""}
                aria-current={area === "plates" ? "page" : undefined}
                onClick={() => navigate("plates")}
                data-file-drop-target="" data-folder={plateRoot} {...moveTarget(plateRoot)}
              >
                <PanelsTopLeft /> Grundplatten <em>{loosePlates.length + projects.length}</em>
              </button>
            </div>
          </div>
        </nav>
        <Tree
          folders={moduleFolders}
          root={areaRoot}
          models={areaModels}
          current={folder}
          choose={(f) => navigate(area, f)}
          create={writableFolder(dest) ? () => setTask({ kind: "category", folder: dest }) : undefined}
          move={move}
        />
        <div className="sidebar-bottom">
          <button onClick={() => setSettings(true)}>
            <Settings2 size={17} /> Einstellungen
          </button>
          <button className="drive" title={`Sammlungsordner ändern · ${state.root}`} onClick={() => setSettings(true)}>
            <HardDrive size={19} />
            <span>
              Sammlungsordner<small>{state.root || "Wird ermittelt …"}</small>
            </span>
          </button>
        </div>
      </aside>
      <main>
        <header className="topbar">
          <div className="crumb">
            <FolderTree size={16} /> Bibliothek <ChevronRight size={13} />{" "}
            {area !== "models" && <>Gridfinity <ChevronRight size={13} /></>}
            <strong>{areaNames[area]}</strong>
            {folder && (
              <>
                <ChevronRight size={13} />
                {folder.slice(areaRoot ? areaRoot.length + 1 : 0).split("/").join(" / ")}
              </>
            )}
          </div>
          <div className="sync" data-tone={status.tone}>
            <i aria-hidden="true" />
            {status.label}
          </div>
        </header>
        <div className="content" {...dropRoot}>
          <div className="heading">
            <div>
              <h1>{title}</h1>
              <p className="summary">{summary}</p>
            </div>
            <div className="actions">
              {folder && writableFolder(folder) && (
                <button className="secondary delete-action" onClick={() => setDeleting({kind: "folder", path: folder})}>
                  <Trash2 size={15} /> Ordner löschen
                </button>
              )}
              {area === "plates" ? (
                <>
                  <button className={folder ? "primary" : "secondary"} onClick={pick}>
                    <Upload size={16} /> Grundplatte importieren
                  </button>
                  {!folder && <button className="primary" onClick={() => setDraft({})}>
                    <Plus size={17} /> Grundplatte erstellen
                  </button>}
                </>
              ) : area === "gridfinity" ? (
                <>
                  <button className="secondary" onClick={pick}>
                    <Upload size={16} /> Einsätze importieren
                  </button>
                  <button className="primary" disabled={!state.root} onClick={() => setBinDraft(true)}>
                    <Plus size={17} /> Behälter erstellen
                  </button>
                </>
              ) : (
                <button className="primary" onClick={pick}>
                  <Plus size={18} /> Modelle importieren
                </button>
              )}
            </div>
          </div>
          <div className="toolbar">
            <div className="search">
              <Search size={17} />
              <input
                type="search"
                ref={searchRef}
                value={search}
                onChange={(e) => setSearch(e.target.value)}
                placeholder={
                  area === "plates" ? "Grundplatten durchsuchen …" : area === "gridfinity" ? "Einsätze durchsuchen …" : "Modelle durchsuchen …"
                }
                aria-label="Namenssuche"
              />
              <kbd>Strg K</kbd>
            </div>
            {area === "gridfinity" && (
              <button
                className={
                  "secondary " + (activeFilters || showFilters ? "on" : "")
                }
                onClick={() => setShowFilters(!showFilters)}
                aria-expanded={showFilters}
              >
                <SlidersHorizontal size={16} /> Filter {activeFilters || ""}
              </button>
            )}
            <div className="view-toggle" role="group" aria-label="Sammlungsansicht">
              <button
                type="button"
                title="Kachelansicht"
                aria-label="Kachelansicht"
                aria-pressed={!list}
                onClick={() => setList(false)}
              >
                <LayoutGrid size={17} />
              </button>
              <button
                type="button"
                title="Listenansicht"
                aria-label="Listenansicht"
                aria-pressed={list}
                onClick={() => setList(true)}
              >
                <List size={18} />
              </button>
            </div>
          </div>
          {area === "gridfinity" && showFilters && (
            <GridfinityFilters base={base} filters={filters} setFilters={setFilters} />
          )}
          {(readError || (state.root && !state.online)) && (
            <div className="warn">
              <Unplug size={18} />
              {readError ||
                "Sammlung offline. Der letzte bekannte Stand bleibt sichtbar."}
            </div>
          )}
          {area === "plates" && projectError && (
            <p className="warn" data-tone={state.online && !readError ? "error" : "warning"}>{projectError}</p>
          )}
          <div className="section-line">
            <h2>
              {area === "plates"
                ? (folder ? "Grundplatten im Ordner" : "Alle Grundplatten")
                : area === "gridfinity" ? (folder ? "Einsätze im Ordner" : "Alle Einsätze")
                : (folder ? "Modelle im Ordner" : "Alle Modelle")}{" "}
              <span>{gallery.length}</span>
            </h2>
            <button className="sort" onClick={() => setSort(-sort)}>
              <ArrowDownAZ size={15} /> Name {sort > 0 ? "A–Z" : "Z–A"}
            </button>
          </div>
          {gallery.length > 0 ? (
            <div className={"gallery " + (list ? "rows" : "")}>
              {gallery.map(item => "project" in item ? (
                <ProjectCard key={item.path} p={item.project} select={() => setProjectFolder(item.path)} />
              ) : (
                <ModelCard
                  key={item.path}
                  m={item.model}
                  state={state}
                  select={() => setSelected(item.path)}
                />
              ))}
            </div>
          ) : (
            <div className="empty-state">
              {query || activeFilters ? (
                <Search size={41} strokeWidth={1} />
              ) : (
                <Illustration kind={area} />
              )}
              <h2>
                {query || activeFilters
                  ? "Keine Treffer"
                  : area === "plates" && !folder
                    ? "Deine erste Grundplatte"
                    : !state.root
                      ? "Sammlung wird geöffnet"
                      : folder
                        ? "Dieser Ordner ist leer"
                        : area === "gridfinity"
                          ? "Dein erster Gridfinity-Einsatz"
                          : "Deine Sammlung ist bereit"}
              </h2>
              <p>
                {query || activeFilters
                  ? "Ändere die Suche oder die Filter."
                  : area === "plates" && !folder
                    ? "Importiere eine Grundplatte oder erstelle mit GridFlock eine für deine Schublade."
                    : area === "gridfinity"
                      ? "Erstelle einen Behälter mit Gridfinity Rebuilt oder ziehe deine 3MF- oder STL-Dateien hierher."
                    : "Ziehe deine 3MF- oder STL-Dateien hierher, um sie in die Sammlung aufzunehmen."}
              </p>
              {query || activeFilters ? (
                <button
                  className="secondary"
                  onClick={() => {
                    setSearch("");
                    setFilters(initialFilters);
                  }}
                >
                  Suche zurücksetzen
                </button>
              ) : area === "plates" && !folder ? (
                <button className="secondary" onClick={() => setDraft({})}>
                  <Plus size={16} /> Grundplatte erstellen
                </button>
              ) : area === "gridfinity" ? (
                <button className="secondary" disabled={!state.root} onClick={() => setBinDraft(true)}>
                  <Plus size={16} /> Behälter erstellen
                </button>
              ) : (
                <button className="secondary" onClick={pick}>
                  <Upload size={16} /> Dateien auswählen
                </button>
              )}
            </div>
          )}
        </div>
      </main>
      {active && (
        <Detail
          m={active}
          collectionRoot={state.root}
          online={state.online}
          refresh={refresh}
          close={() => setSelected("")}
          open={path => openInSlicer({ path })}
          fileTask={setTask}
          remove={() => setDeleting({kind: "model", model: active})}
        />
      )}
      {project && (
        <ProjectDetails
          p={project}
          collectionRoot={state.root}
          revision={state.models.filter(m => m.folder === project.folder).map(m => m.hash).join(",")}
          openAll={() => openInSlicer({ folder: project.folder })}
          close={() => setProjectFolder("")}
          remove={() => setDeleting({kind: "project", project})}
          open={path => openInSlicer({ path })}
          plan={() => setPlanning(true)}
          view={plateView}
          setView={setPlateView}
          models={state.models}
          drawerRevision={drawerRevision}
          clone={() => {
            setDraft({ initial: project.params });
            setProjectFolder("");
          }}
        />
      )}
      {project && planning && state.root && (
        <Suspense fallback={null}>
          <DrawerPlanner
            project={project}
            root={state.root}
            models={state.models}
            online={state.online && !readError}
            binFolders={[gridRoot, ...state.folders.filter(f => f.startsWith(gridRoot + "/"))]}
            openModel={path => openInSlicer({ path })}
            refresh={() => void refresh()}
            close={() => {
              setPlanning(false);
              setDrawerRevision(r => r + 1);
            }}
          />
        </Suspense>
      )}
      {draft && state.root && (
        <ProjectForm
          collectionRoot={state.root}
          printer={state.printer}
          initial={draft.initial}
          close={() => setDraft(undefined)}
          done={(p) => {
            ++projectRevision.current;
            setDraft(undefined);
            setProjectFolder(p.folder);
            setProjects((old) => [
              ...old.filter((x) => x.folder !== p.folder),
              p,
            ]);
            void refresh();
          }}
        />
      )}
      {binDraft && state.root && (
        <BinForm
          root={state.root}
          initialFolder={dest}
          folders={[gridRoot, ...moduleFolders]}
          online={state.online && !readError}
          close={() => setBinDraft(false)}
          done={(path, duplicate) => {
            const targetFolder = path.split("/").slice(0, -1).join("/");
            setBinDraft(false);
            navigate("gridfinity", targetFolder === gridRoot ? "" : targetFolder);
            setSelected(path);
            void refresh();
            notify(duplicate ? "Bereits vorhanden" : "Behälter erstellt", duplicate ? "neutral" : "success");
          }}
        />
      )}
      {task && (
        <FileDialog
          collectionRoot={state.root}
          key={
            task.kind +
            ("paths" in task
              ? task.paths[0]
              : "model" in task
                ? task.model.path
                : "")
          }
          task={task}
          folders={[...state.folders.filter(writableFolder), gridRoot, plateRoot]}
          close={() => setTask(undefined)}
          done={(msg, path, tone) => {
            if (task.kind === "import" && task.paths.length > 1)
              setTask({ ...task, paths: task.paths.slice(1) });
            else setTask(undefined);
            if (
              task.kind !== "metadata" &&
              task.kind !== "import" &&
              task.kind !== "category"
            )
              setSelected(path || "");
            notify(msg, tone);
            void refresh();
          }}
        />
      )}
      {settings && (
        <Dialog title="Einstellungen" close={() => setSettings(false)} busy={choosingFolder}>
          <div className="dialog-body form-grid">
            <label>Sammlungsordner</label>
            <div className="file-label">
              <HardDrive size={25} />
              <div className="mono wrap">{state.root || "Wird ermittelt …"}</div>
            </div>
            <button
              className="secondary"
              disabled={choosingFolder || !state.root}
              onClick={() => void chooseCollection("pickCollection")}
            >
              <FolderOpen size={16} /> Ordner wechseln
            </button>
            {state.root && state.root !== state.defaultRoot && (
              <button className="secondary" disabled={choosingFolder}
                onClick={() => void chooseCollection("resetCollection")}>
                Programmordner verwenden
              </button>
            )}
            <label>Lokaler Slicer</label>
            <div className="file-label">
              <Printer size={25} />
              <div>
                <strong>
                  {state.slicer
                    ? basename(state.slicer)
                    : "Kein Slicer gewählt"}
                </strong>
                {state.slicer && <small>{state.slicer}</small>}
              </div>
            </div>
            <button
              className="secondary"
              onClick={() => chooseSlicer().catch((e) => notify(err(e), "error"))}
            >
              <FolderOpen size={16} /> Slicer auswählen
            </button>
            {state.root && <PrinterSettings printer={state.printer} saved={printer => {
              setState(current => ({ ...current, printer }));
              void refresh();
              notify("Druckereinstellungen gespeichert");
            }} />}
            {state.root && <TemplateSettings templates={state.templates} saved={() => {
              void refresh();
              notify("Dateinamenvorlagen gespeichert");
            }} />}
            <LicenseSettings />
          </div>
        </Dialog>
      )}
      {deleting && (
        <DeleteDialog target={deleting} root={state.root} online={state.online && !readError}
          close={() => setDeleting(undefined)} done={warning => deleted(deleting, warning)} />
      )}
      {notice && <Notice {...notice} close={() => setNotice(undefined)} />}
    </div>
  );
}
function PrintShelf() {
  const [collection, setCollection] = useState(0);
  return <App key={collection} collectionChanged={() => setCollection(n => n + 1)} />;
}
createRoot(document.getElementById("root")!).render(<PrintShelf />);
