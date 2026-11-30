import * as THREE from "three";
import { Turntable } from "./turntable";
import { meshURL, type DrawerGrid, type Model } from "./data";
import { CLEARANCE, LIP, PITCH, PROFILE, UNIT, clampItem, itemTitle, type CatalogBin, type Placed } from "./drawerLayout";
import { palette } from "./palette";

export type SceneItem = Placed & {
  /** Mesh of the saved bin, or none for a placeholder or a missing file. */
  mesh?: string;
  title: string;
  selected: boolean;
  /** Pitch of the feet in cells from the geometry check. */
  feet?: number;
};

/** Scene entries for stacked bins, marking bins above the usable drawer height. */
export function sceneItems(
  placed: Placed[], models: Map<string, Model>, bins: Map<string, CatalogBin>,
  selected: string | null, height: number, seat: number,
): SceneItem[] {
  return placed.map(p => {
    const m = p.model ? models.get(p.model) : undefined;
    const tooHigh = height > 0 && seat + p.peak > height;
    return {
      ...p, mesh: m && meshURL(m), title: itemTitle(p, bins), selected: p.id === selected,
      feet: p.model ? bins.get(p.model)?.feet : undefined,
      issue: p.issue ?? (tooHigh ? "Ragt über die nutzbare Höhe." : undefined),
    };
  });
}

type Options = {
  /** Only look around; bins cannot be picked, moved or dropped. */
  readonly?: boolean;
  width: number;
  height: number;
  grid: DrawerGrid;
  plate: string;
  select: (id: string | null) => void;
  /** Called while dragging and once more with done when the bin is set down. */
  move: (id: string, x: number, y: number, done: boolean) => void;
  /** A bin from the catalog was dropped at x, y, in cells from the grid origin. */
  drop: (x: number, y: number) => void;
  status: (message: string, error?: boolean) => void;
  /** Height of the bin seat above the drawer floor, once the plate is loaded. */
  seat: (mm: number) => void;
  /** Called after each frame with the camera's view matrix. */
  orient: (view: THREE.Matrix4) => void;
};

type Entry = {
  group: THREE.Group;
  pick: THREE.Mesh;
  material: THREE.MeshStandardMaterial;
  signature: string;
  label?: THREE.Sprite;
  labelText?: string;
  edges?: THREE.LineSegments;
  item: SceneItem;
};

async function readGeometry(url: string, signal: AbortSignal) {
  const response = await fetch(url, { signal });
  if (!response.ok) throw new Error((await response.text()) || "Geometrie konnte nicht gelesen werden.");
  const buf = await response.arrayBuffer();
  if (!buf.byteLength || buf.byteLength % 36) throw new Error("Die Datei enthält kein vollständiges Dreiecksnetz.");
  const geom = new THREE.BufferGeometry();
  geom.setAttribute("position", new THREE.BufferAttribute(new Float32Array(buf), 3));
  geom.computeVertexNormals();
  geom.computeBoundingBox();
  return geom;
}

export class DrawerScene {
  private renderer = new THREE.WebGLRenderer({ antialias: true, alpha: true });
  private scene = new THREE.Scene();
  private camera: THREE.PerspectiveCamera;
  private orbit: Turntable;
  private root = new THREE.Group();
  private entries = new Map<string, Entry>();
  private meshes = new Map<string, Promise<THREE.BufferGeometry>>();
  private abort = new AbortController();
  private observer: ResizeObserver;
  private scheme = window.matchMedia("(prefers-color-scheme: dark)");
  private color: (name: string) => THREE.Color;
  private plateMaterial: THREE.MeshStandardMaterial;
  private plate?: THREE.Mesh;
  private frame?: THREE.LineSegments;
  private frameHeight = 0;
  private seat = 0;
  private span: number;
  private drag?: { id: string; dx: number; dy: number; plane: THREE.Plane; x: number; y: number; moved: boolean };
  private press?: { x: number; y: number };
  private disposed = false;
  private raycaster = new THREE.Raycaster();

  constructor(private host: HTMLElement, private o: Options) {
    this.color = palette(host);
    this.span = Math.hypot(o.width, o.height, 120);
    this.camera = new THREE.PerspectiveCamera(33, 1, 1, this.span * 40);
    this.camera.up.set(0, 0, 1);
    this.root.position.set(-o.width / 2, -o.height / 2, 0);
    this.scene.add(this.root);
    this.plateMaterial = new THREE.MeshStandardMaterial({ metalness: 0.03, roughness: 0.7, side: THREE.DoubleSide, flatShading: true });
    const fill = new THREE.HemisphereLight(0xffffff, 0x999999, 1.65);
    fill.position.set(0, 0, 1);
    const key = new THREE.DirectionalLight(0xffffff, 1.8);
    key.position.set(-0.45, -1, 1.6);
    this.scene.add(fill, key);
    this.scene.userData.lights = [fill, key];
    this.recolor();
    this.renderer.setPixelRatio(Math.min(devicePixelRatio, 2));
    host.append(this.renderer.domElement);
    const el = this.renderer.domElement;
    // Bins take the pointer before the camera controls see it.
    el.addEventListener("pointerdown", this.pointerDown, { capture: true });
    this.orbit = new Turntable(this.camera, el, this.draw);
    this.orbit.minDistance = 40;
    this.orbit.maxDistance = this.span * 8;
    this.observer = new ResizeObserver(this.resize);
    this.observer.observe(host);
    this.scheme.addEventListener("change", this.recolorAndDraw);
    el.addEventListener("pointermove", this.pointerMove);
    el.addEventListener("pointerup", this.pointerUp);
    el.addEventListener("pointercancel", this.pointerUp);
    el.addEventListener("dragover", this.dragOver);
    el.addEventListener("drop", this.dropped);
    this.resize();
    this.home(false);
    void this.loadPlate();
  }

  private async loadPlate() {
    try {
      const geom = await readGeometry(this.o.plate, this.abort.signal);
      if (this.disposed) return geom.dispose();
      this.plate = new THREE.Mesh(geom, this.plateMaterial);
      this.root.add(this.plate);
      // Bins rest at the bottom of the baseplate profile.
      this.seat = Math.max(0, geom.boundingBox!.max.z - PROFILE);
      this.o.seat(this.seat);
      for (const e of this.entries.values()) this.place(e);
      this.updateFrame();
      this.o.status("");
      this.draw();
    } catch (e) {
      if (!this.disposed) this.o.status(e instanceof Error ? e.message : String(e), true);
    }
  }

  private recolor() {
    this.color = palette(this.host);
    this.plateMaterial.color = this.color("--drawer-plate");
    const [fill, key] = this.scene.userData.lights as [THREE.HemisphereLight, THREE.DirectionalLight];
    fill.color = this.color("--light-source");
    fill.groundColor = this.color("--light-ground");
    key.color = this.color("--light-source");
    for (const e of this.entries.values()) this.style(e);
    if (this.frame) (this.frame.material as THREE.LineBasicMaterial).color = this.color("--muted");
  }
  private recolorAndDraw = () => {
    this.recolor();
    this.draw();
  };

  draw = () => {
    if (this.disposed) return;
    this.renderer.render(this.scene, this.camera);
    this.o.orient(this.camera.matrixWorldInverse);
  };

  private resize = () => {
    const { clientWidth: w, clientHeight: h } = this.host;
    if (!w || !h) return;
    this.renderer.setSize(w, h);
    this.camera.aspect = w / h;
    this.camera.updateProjectionMatrix();
    this.draw();
  };

  private distance() {
    const fov = THREE.MathUtils.degToRad(this.camera.fov / 2);
    const fit = (Math.max(this.o.width / Math.max(this.camera.aspect, 0.1), this.o.height) / 2) / Math.tan(fov);
    return fit * 1.35 + 80;
  }

  /** The default view from the front, slightly from above. */
  home(animate = true) {
    this.lookFrom(new THREE.Vector3(0.55, -1.25, 1.05), this.distance(), animate);
  }

  /**
   * Turn the camera to look at the drawer from this direction. Side views
   * keep Z up; views from above or below keep the drawer front at the bottom.
   */
  lookFrom(direction: THREE.Vector3, distance = this.camera.position.distanceTo(this.orbit.target), animate = true) {
    const to = direction.clone().normalize();
    const z = new THREE.Vector3(0, 0, 1);
    const up = Math.abs(to.z) > 0.999
      ? new THREE.Vector3(0, Math.sign(to.z), 0)
      : z.clone().addScaledVector(to, -to.dot(z)).normalize();
    const view = new THREE.Matrix4().lookAt(to, new THREE.Vector3(), up);
    this.turn(new THREE.Quaternion().setFromRotationMatrix(view), distance, animate);
  }

  /** Roll the view by a quarter turn around the line of sight. */
  roll(direction: 1 | -1) {
    const q = this.camera.quaternion.clone().multiply(new THREE.Quaternion().setFromAxisAngle(new THREE.Vector3(0, 0, 1), (direction * Math.PI) / 2));
    this.turn(q, this.camera.position.distanceTo(this.orbit.target), true);
  }

  private turn(goal: THREE.Quaternion, distance: number, animate: boolean) {
    cancelAnimationFrame(this.animation);
    const target = new THREE.Vector3(0, 0, 0);
    const startTarget = this.orbit.target.clone();
    const startDistance = this.camera.position.distanceTo(startTarget) || distance;
    const startTurn = this.camera.quaternion.clone();
    const start = performance.now(), duration = animate ? 380 : 0;
    const step = (now: number) => {
      const t = duration ? Math.min(1, (now - start) / duration) : 1;
      const ease = t < 0.5 ? 2 * t * t : 1 - (-2 * t + 2) ** 2 / 2;
      const q = startTurn.clone().slerp(goal, ease);
      this.orbit.target.lerpVectors(startTarget, target, ease);
      // The camera looks along its local -Z axis; its local Y is up on screen.
      const back = new THREE.Vector3(0, 0, 1).applyQuaternion(q);
      this.camera.position.copy(this.orbit.target).addScaledVector(back, startDistance + (distance - startDistance) * ease);
      this.camera.quaternion.copy(q);
      this.camera.up.set(0, 1, 0).applyQuaternion(q);
      this.draw();
      if (t < 1) this.animation = requestAnimationFrame(step);
    };
    step(start);
  }
  private animation = 0;

  setDrawerHeight(height: number) {
    this.frameHeight = height;
    this.updateFrame();
    this.draw();
  }

  private updateFrame() {
    if (this.frame) {
      this.root.remove(this.frame);
      this.frame.geometry.dispose();
      (this.frame.material as THREE.Material).dispose();
      this.frame = undefined;
    }
    if (!(this.frameHeight > 0)) return;
    const { width, height } = this.o;
    const box = new THREE.BoxGeometry(width, height, this.frameHeight);
    const edges = new THREE.EdgesGeometry(box);
    box.dispose();
    this.frame = new THREE.LineSegments(edges, new THREE.LineBasicMaterial({ color: this.color("--muted"), transparent: true, opacity: 0.6 }));
    this.frame.position.set(width / 2, height / 2, this.frameHeight / 2);
    this.root.add(this.frame);
  }

  private geometry(url: string) {
    let g = this.meshes.get(url);
    if (!g) {
      g = readGeometry(url, this.abort.signal).then(geom => {
        // Centre the footprint on the origin and set the bin down at z = 0.
        const box = geom.boundingBox!, c = box.getCenter(new THREE.Vector3());
        geom.translate(-c.x, -c.y, -box.min.z);
        geom.computeBoundingBox();
        return geom;
      });
      this.meshes.set(url, g);
    }
    return g;
  }

  private box(it: SceneItem) {
    const h = UNIT * it.u + (it.lip ? LIP : 0);
    const geom = new THREE.BoxGeometry(PITCH * it.w - CLEARANCE, PITCH * it.d - CLEARANCE, h);
    geom.translate(0, 0, h / 2);
    return geom;
  }

  setItems(items: SceneItem[]) {
    const seen = new Set<string>();
    for (const it of items) {
      seen.add(it.id);
      const signature = [it.mesh ?? "", it.w, it.d, it.u, it.lip, it.rotation ?? 0].join("|");
      let e = this.entries.get(it.id);
      if (e && e.signature !== signature) {
        this.remove(e);
        e = undefined;
      }
      if (!e) e = this.create(it, signature);
      e.item = it;
      this.place(e);
      this.style(e);
      this.labelFor(e);
    }
    for (const [id, e] of this.entries) if (!seen.has(id)) this.remove(e);
    this.draw();
  }

  private create(it: SceneItem, signature: string): Entry {
    const group = new THREE.Group();
    const material = new THREE.MeshStandardMaterial({ metalness: 0.03, roughness: 0.64, side: THREE.DoubleSide, flatShading: true });
    // An invisible footprint box makes picking independent of the mesh detail.
    const pickGeom = this.box(it);
    const pick = new THREE.Mesh(pickGeom, new THREE.MeshBasicMaterial());
    pick.visible = false;
    pick.userData.id = it.id;
    group.add(pick);
    const e: Entry = { group, pick, material, signature, item: it };
    const showBox = () => {
      const geom = this.box(it);
      const body = new THREE.Mesh(geom, material);
      body.userData.owned = true;
      const edges = new THREE.LineSegments(new THREE.EdgesGeometry(geom), new THREE.LineBasicMaterial());
      e.edges = edges;
      group.add(body, edges);
    };
    if (it.mesh) {
      this.geometry(it.mesh).then(geom => {
        if (this.disposed || this.entries.get(it.id) !== e) return;
        const body = new THREE.Mesh(geom, material);
        // Clockwise seen from above is a negative turn around Z.
        body.rotation.z = THREE.MathUtils.degToRad(-(it.rotation ?? 0));
        group.add(body);
        this.style(e);
        this.draw();
      }, () => {
        if (this.disposed || this.entries.get(it.id) !== e) return;
        showBox();
        this.style(e);
        this.draw();
      });
    } else showBox();
    this.root.add(group);
    this.entries.set(it.id, e);
    return e;
  }

  private place(e: Entry) {
    const { grid } = this.o, it = e.item;
    e.group.position.set(
      grid.originX + PITCH * (it.x + it.w / 2),
      grid.originY + PITCH * (it.y + it.d / 2),
      this.seat + it.z,
    );
  }

  private style(e: Entry) {
    const it = e.item, placeholder = !it.mesh;
    const base = this.color(it.issue ? "--drawer-issue" : placeholder ? "--drawer-placeholder" : "--filament");
    e.material.color = base;
    e.material.transparent = placeholder;
    e.material.opacity = placeholder ? 0.55 : 1;
    e.material.depthWrite = !placeholder;
    e.material.emissive = it.selected ? this.color("--drawer-selected") : new THREE.Color(0);
    e.material.emissiveIntensity = it.selected ? 0.55 : 0;
    if (e.edges) (e.edges.material as THREE.LineBasicMaterial).color = it.selected ? this.color("--drawer-selected") : base.clone().multiplyScalar(0.6);
  }

  private labelFor(e: Entry) {
    const text = e.item.title;
    if (e.labelText === text && e.label) {
      e.label.position.z = UNIT * e.item.u + (e.item.lip ? LIP : 0) + 7;
      return;
    }
    if (e.label) {
      e.group.remove(e.label);
      e.label.material.map?.dispose();
      e.label.material.dispose();
    }
    const canvas = document.createElement("canvas");
    const ctx = canvas.getContext("2d")!;
    const font = "600 44px Barlow, sans-serif";
    ctx.font = font;
    const shown = text.length > 28 ? text.slice(0, 27) + "…" : text;
    canvas.width = Math.ceil(ctx.measureText(shown).width) + 28;
    canvas.height = 64;
    ctx.font = font;
    ctx.fillStyle = "rgba(24, 24, 27, 0.78)";
    ctx.beginPath();
    ctx.roundRect(0, 0, canvas.width, canvas.height, 14);
    ctx.fill();
    ctx.fillStyle = "#fafafa";
    ctx.textBaseline = "middle";
    ctx.fillText(shown, 14, 34);
    const map = new THREE.CanvasTexture(canvas);
    map.colorSpace = THREE.SRGBColorSpace;
    const sprite = new THREE.Sprite(new THREE.SpriteMaterial({ map, depthTest: false, transparent: true }));
    sprite.renderOrder = 10;
    const h = 9; // mm
    sprite.scale.set((h * canvas.width) / canvas.height, h, 1);
    sprite.position.z = UNIT * e.item.u + (e.item.lip ? LIP : 0) + 7;
    e.group.add(sprite);
    e.label = sprite;
    e.labelText = text;
  }

  private remove(e: Entry) {
    this.root.remove(e.group);
    e.group.traverse(o => {
      if (o instanceof THREE.Mesh || o instanceof THREE.LineSegments || o instanceof THREE.Sprite) {
        // Bin meshes are shared through the cache and disposed with the scene.
        if (o === e.pick || o instanceof THREE.LineSegments || o.userData.owned) o.geometry.dispose();
        if (o.material !== e.material) (o.material as THREE.Material & { map?: THREE.Texture }).map?.dispose();
        if (o.material !== e.material) (o.material as THREE.Material).dispose();
      }
    });
    e.material.dispose();
    this.entries.delete(e.item.id);
  }

  private ray(ev: { clientX: number; clientY: number }) {
    const r = this.renderer.domElement.getBoundingClientRect();
    this.raycaster.setFromCamera(new THREE.Vector2(((ev.clientX - r.left) / r.width) * 2 - 1, -((ev.clientY - r.top) / r.height) * 2 + 1), this.camera);
    return this.raycaster;
  }

  /** The pointer position on a horizontal plane, in cells from the grid origin. */
  private cell(ev: { clientX: number; clientY: number }, plane: THREE.Plane) {
    const p = this.ray(ev).ray.intersectPlane(plane, new THREE.Vector3());
    if (!p) return undefined;
    this.root.worldToLocal(p);
    return {
      x: (p.x - this.o.grid.originX) / PITCH,
      y: (p.y - this.o.grid.originY) / PITCH,
    };
  }

  private seatPlane() {
    return new THREE.Plane(new THREE.Vector3(0, 0, 1), -this.seat);
  }

  private pick(ev: PointerEvent) {
    const hits = this.ray(ev).intersectObjects([...this.entries.values()].map(e => e.pick), false);
    return hits[0];
  }

  private pointerDown = (ev: PointerEvent) => {
    if (ev.button !== 0 || this.o.readonly) return;
    this.press = { x: ev.clientX, y: ev.clientY };
    const hit = this.pick(ev);
    if (!hit) return;
    const id = hit.object.userData.id as string, e = this.entries.get(id)!;
    const plane = new THREE.Plane(new THREE.Vector3(0, 0, 1), -hit.point.z);
    const c = this.cell(ev, plane);
    if (!c) return;
    this.drag = { id, dx: c.x - e.item.x, dy: c.y - e.item.y, plane, x: e.item.x, y: e.item.y, moved: false };
    this.orbit.enabled = false;
    this.renderer.domElement.setPointerCapture(ev.pointerId);
    this.o.select(id);
  };

  private pointerMove = (ev: PointerEvent) => {
    const d = this.drag;
    if (!d) {
      if (ev.buttons === 0 && !this.o.readonly) this.renderer.domElement.style.cursor = this.pick(ev) ? "grab" : "";
      return;
    }
    this.renderer.domElement.style.cursor = "grabbing";
    const c = this.cell(ev, d.plane);
    if (!c) return;
    const it = this.entries.get(d.id)?.item;
    if (!it) return;
    const { x, y } = clampItem({ x: c.x - d.dx, y: c.y - d.dy, w: it.w, d: it.d }, this.o.grid, it.feet);
    if (x !== d.x || y !== d.y) {
      d.x = x;
      d.y = y;
      d.moved = true;
      this.o.move(d.id, x, y, false);
    }
  };

  private pointerUp = (ev: PointerEvent) => {
    const d = this.drag, p = this.press;
    this.drag = this.press = undefined;
    this.orbit.enabled = true;
    this.renderer.domElement.style.cursor = "";
    if (d) {
      if (d.moved) this.o.move(d.id, d.x, d.y, true);
      return;
    }
    if (p && ev.type === "pointerup" && Math.hypot(ev.clientX - p.x, ev.clientY - p.y) < 4) this.o.select(null);
  };

  private dragOver = (ev: DragEvent) => {
    if (this.o.readonly || !ev.dataTransfer?.types.includes("application/x-printshelf-bin")) return;
    ev.preventDefault();
    ev.dataTransfer.dropEffect = "copy";
  };

  private dropped = (ev: DragEvent) => {
    if (!ev.dataTransfer?.types.includes("application/x-printshelf-bin")) return;
    ev.preventDefault();
    const c = this.cell(ev, this.seatPlane());
    if (c) this.o.drop(c.x, c.y);
  };

  dispose() {
    this.disposed = true;
    cancelAnimationFrame(this.animation);
    this.abort.abort();
    for (const e of [...this.entries.values()]) this.remove(e);
    for (const g of this.meshes.values()) g.then(geom => geom.dispose(), () => {});
    this.plate?.geometry.dispose();
    this.plateMaterial.dispose();
    this.frameHeight = 0;
    this.updateFrame();
    this.scheme.removeEventListener("change", this.recolorAndDraw);
    this.observer.disconnect();
    this.orbit.dispose();
    this.renderer.dispose();
    this.renderer.forceContextLoss();
    this.renderer.domElement.remove();
  }
}
