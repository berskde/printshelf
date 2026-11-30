export type Manual = { grid: string; u: string; lip: string; notes: string };
export type ModelPhoto = { path: string; name: string };
export type Feature = { status: string; detail: string };
export type Report = {
  name: string;
  x: number;
  y: number;
  u: number;
  lip: boolean | string;
  heightMM: number;
  /** Distance between matching feet in mm: 42, 21 or 10.5. */
  pitch?: number;
  grid: Feature;
  height: Feature;
  rim: Feature;
};
export type Model = {
  path: string;
  name: string;
  title?: string;
  dimensions?: { x: number; y: number; z: number };
  folder: string;
  ext: string;
  hash: string;
  previewVersion?: number;
  error?: string;
  manual?: Partial<Manual>;
  photos?: ModelPhoto[];
  reports?: Report[];
};
export type State = {
  models: Model[];
  folders: string[];
  root: string;
  defaultRoot: string;
  previewFormatVersion: number;
  online: boolean;
  slicer: string;
  printer: Printer;
  scanning: boolean;
  templates: NamingTemplates;
};
export type NamingTemplates = { model: string; gridfinity: string };
export type Printer = { name: string; bedWidth: number; bedHeight: number };
export type BinParams = {
  gridX: number;
  gridY: number;
  heightU: number;
  compartmentsX: number;
  compartmentsY: number;
  stackingLip: boolean;
  magnetHoles: boolean;
};
export type Pair = { path: string; name: string; pattern?: string };
export type Params = {
  name: string;
  printerName?: string;
  width: number;
  height: number;
  bedWidth: number;
  bedHeight: number;
  alignX: number;
  alignY: number;
  connector: string;
  magnets: boolean;
};
export type Segment = {
  number: number;
  x: number;
  y: number;
  width: number;
  height: number;
  file: string;
  printWidth: number;
  printHeight: number;
};
export type Project = {
  params: Params;
  generator: string;
  folder: string;
  segments: Segment[];
};
export type DrawerItem = {
  id: string;
  model?: string;
  label?: string;
  x: number;
  y: number;
  w: number;
  d: number;
  u: number;
  lip: boolean;
  /** Clockwise seen from above, in degrees: 0, 90, 180 or 270. */
  rotation?: number;
};
export type Drawer = { version: 1; height?: number; items: DrawerItem[] };
export type DrawerGrid = {
  columns: number;
  rows: number;
  originX: number;
  originY: number;
  halfColumn: boolean;
  halfRow: boolean;
};
export type DrawerState = { drawer: Drawer; hash: string; grid: DrawerGrid };
export const empty: State = {
  models: [],
  folders: [],
  root: "",
  defaultRoot: "",
  previewFormatVersion: 0,
  online: false,
  slicer: "",
  printer: { name: "", bedWidth: 0, bedHeight: 0 },
  scanning: true,
  templates: { model: "{name}", gridfinity: "{name}_{grid}_{u}" },
};
// Sent as bytes, so WebView2 forwards the body to Go unchanged.
type RawBody = { bytes: Uint8Array<ArrayBuffer>; type: string };
const isRaw = (body: unknown): body is RawBody => body instanceof Object && "bytes" in body && body.bytes instanceof Uint8Array;
export async function api<T = Record<string, never>>(
  action: string,
  body: unknown = {},
  collectionRoot?: string,
): Promise<T> {
  let response: Response;
  try {
    response = await fetch("/api/" + action, {
      method: "POST",
      headers: {
        "Content-Type": isRaw(body) ? body.type : "application/json",
        ...(collectionRoot && { "X-PrintShelf-Collection": encodeURIComponent(collectionRoot) }),
      },
      body: isRaw(body) ? body.bytes : JSON.stringify(body),
    });
  } catch (cause) {
    throw new Error("PrintShelf konnte nicht erreicht werden. Bitte versuche es erneut.", { cause });
  }
  const data = await response.json().catch((cause) => {
    throw new Error("Die Antwort von PrintShelf konnte nicht gelesen werden.", { cause });
  });
  if (!response.ok || data?.error)
    throw Error(data?.error || "Der Vorgang ist fehlgeschlagen.");
  return data as T;
}
export const basename = (path: string) => path.split(/[\\/]/).at(-1) || path;
export const modelTitle = (m: Model) => m.title || m.name.replace(/\.(3mf|stl)$/i, "");
export const millimetres = new Intl.NumberFormat("de-DE", { maximumFractionDigits: 2 });
export const gridfinityPath = (path: string) => path.split("/", 1)[0].toLowerCase() === "gridfinity";
export const platePath = (path: string) =>
  path.toLowerCase() === "grundplatten" ||
  path.toLowerCase().startsWith("grundplatten/");
export const err = (e: unknown) => (e instanceof Error ? e.message : String(e));
const modelQuery = (model: Model) =>
  `path=${encodeURIComponent(model.path)}&v=${encodeURIComponent(model.hash)}`;
export const meshURL = (model: Model) => `/mesh?${modelQuery(model)}`;
export function photoURL(root: string, model: Model, photo: ModelPhoto, thumbnail = false) {
  const query = new URLSearchParams({ root, path: model.path, v: model.hash, photo: photo.path });
  if (thumbnail) query.set("thumbnail", "1");
  return `/model-photo?${query}`;
}
export async function addModelPhotos(root: string, model: Model, files: File[]): Promise<void> {
  await api(`addModelPhotos?${modelQuery(model)}`, await multipart("photos", files), root);
}
// On Windows, WebView2 does not pass the file contents of a FormData body on
// to PrintShelf. Encode the multipart body in the page instead.
export async function multipart(field: string, files: File[]): Promise<RawBody> {
  const random = crypto.getRandomValues(new Uint8Array(16));
  const boundary = "PrintShelf" + Array.from(random, (b) => b.toString(16).padStart(2, "0")).join("");
  const text = new TextEncoder();
  const parts: Uint8Array[] = [];
  for (const file of files) {
    const name = file.name.replace(/[\\"]/g, "\\$&").replace(/[\r\n]/g, " ");
    parts.push(text.encode(
      `--${boundary}\r\nContent-Disposition: form-data; name="${field}"; filename="${name}"\r\n` +
      `Content-Type: ${file.type || "application/octet-stream"}\r\n\r\n`,
    ));
    parts.push(new Uint8Array(await file.arrayBuffer()));
    parts.push(text.encode("\r\n"));
  }
  parts.push(text.encode(`--${boundary}--\r\n`));
  const bytes = new Uint8Array(parts.reduce((size, part) => size + part.length, 0));
  let offset = 0;
  for (const part of parts) {
    bytes.set(part, offset);
    offset += part.length;
  }
  return { bytes, type: `multipart/form-data; boundary=${boundary}` };
}
export async function setModelCover(root: string, model: Model, photo: ModelPhoto): Promise<void> {
  await api("setModelCover", { path: model.path, expectedHash: model.hash, photo: photo.path }, root);
}
export async function removeModelPhoto(root: string, model: Model, photo: ModelPhoto): Promise<void> {
  await api("removeModelPhoto", { path: model.path, expectedHash: model.hash, photo: photo.path }, root);
}
export function previewURL(model: Model, formatVersion: number) {
  // An offline index can still refer to a previous renderer's cached image.
  const revision = model.previewVersion === formatVersion ? formatVersion : `${formatVersion}-offline`;
  return `/preview?${modelQuery(model)}&preview=${revision}`;
}
export const collator = new Intl.Collator("de", {
  numeric: true,
  sensitivity: "base",
});
