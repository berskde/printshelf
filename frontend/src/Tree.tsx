import { useState } from "react";
import {
  ChevronDown,
  ChevronRight,
  Folder,
  FolderOpen,
  FolderPlus,
} from "lucide-react";
import { basename, collator, type Model } from "./data";
export function Tree({
  folders,
  root,
  models,
  current,
  choose,
  create,
  move,
}: {
  folders: string[];
  root: string;
  models: Model[];
  current: string;
  choose: (f: string) => void;
  create?: () => void;
  move: (p: string, f: string) => void;
}) {
  const [folded, setFolded] = useState<Set<string>>(new Set());
  const children = new Map<string, string[]>();
  for (const f of [...folders].sort(collator.compare)) {
    const parent = f.slice(0, Math.max(f.lastIndexOf("/"), 0));
    children.set(parent, [...(children.get(parent) || []), f]);
  }
  const counts = new Map<string, number>();
  for (const m of models) {
    let f = m.folder;
    while (f) {
      counts.set(f, (counts.get(f) || 0) + 1);
      f = f.slice(0, Math.max(0, f.lastIndexOf("/")));
    }
  }
  function nodes(f: string, depth: number): React.ReactNode {
    return children.get(f)?.map((path) => {
      const has = children.has(path),
        expanded = !folded.has(path);
      function toggle() {
        const next = new Set(folded);
        if (next.has(path)) next.delete(path);
        else next.add(path);
        setFolded(next);
      }
      return (
        <div key={path}>
          <div
            className={"tree-line " + (current === path ? "active" : "")}
            style={{ paddingLeft: Math.min(depth, 6) * 13 }}
            data-file-drop-target=""
            data-folder={path}
          >
            {has ? (
              <button
                className="chevron"
                onClick={toggle}
                aria-label={
                  (expanded ? "Schließen · " : "Aufklappen · ") + path
                }
              >
                {expanded ? (
                  <ChevronDown size={13} />
                ) : (
                  <ChevronRight size={13} />
                )}
              </button>
            ) : (
              <span className="chevron-space" />
            )}
            <button
              className="folder-link"
              title={path}
              aria-current={current === path ? "location" : undefined}
              onClick={() => choose(path)}
              onDragOver={(e) => {
                if (e.dataTransfer.types.includes("application/x-printshelf"))
                  e.preventDefault();
              }}
              onDrop={(e) => {
                const p = e.dataTransfer.getData("application/x-printshelf");
                if (p) {
                  e.preventDefault();
                  move(p, path);
                }
              }}
            >
              {current === path ? (
                <FolderOpen size={16} />
              ) : (
                <Folder size={16} />
              )}
              <span>{basename(path)}</span>
              <small>{counts.get(path) || 0}</small>
            </button>
          </div>
          {has && expanded && nodes(path, depth + 1)}
        </div>
      );
    });
  }
  return (
    <div className="tree">
      <div className="nav-label">
        Ordner
        <button
          type="button"
          className="tree-add"
          aria-label="Ordner erstellen"
          title="Ordner erstellen"
          onClick={create}
          disabled={!create}
        >
          <FolderPlus size={16} aria-hidden="true" />
        </button>
      </div>
      {nodes(root, 0)}
    </div>
  );
}
