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
        ...(body instanceof FormData ? {} : { "Content-Type": "application/json" }),
        ...(collectionRoot && { "X-PrintShelf-Collection": encodeURIComponent(collectionRoot) }),
      },
      body: body instanceof FormData ? body : JSON.stringify(body),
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
  const body = new FormData();
  for (const file of files) body.append("photos", file);
  await api(`addModelPhotos?${modelQuery(model)}`, body, root);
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
