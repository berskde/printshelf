import { useEffect, useRef, useState } from "react";
import * as THREE from "three";
import { OrbitControls } from "three/examples/jsm/controls/OrbitControls.js";
import { RotateCcw, MousePointer2, Move } from "lucide-react";
import { type BinParams, type Model, type Params, type Project, meshURL, err } from "./data";
import { ModelDimensions } from "./ModelDimensions";

export default function Viewer({ model }: { model: Model }) {
  return <MeshViewer source={meshURL(model)} dimensions={model.dimensions} />;
}

export function BaseplateViewer({
  project, collectionRoot, revision = "",
}: {
  project: Project;
  collectionRoot: string;
  revision?: string;
}) {
  const query = new URLSearchParams({ folder: project.folder, root: collectionRoot });
  return (
    <MeshViewer
      key={revision + JSON.stringify(project.segments)}
      source={`/baseplate-mesh?${query}`}
      footprint={project.params}
    />
  );
}

export function BaseplateDraftViewer({ params }: { params: Params }) {
  return (
    <MeshViewer
      source="/baseplate-preview"
      draft={params}
      footprint={params}
      loadingText="OpenSCAD berechnet die Segmente …"
    />
  );
}

export function BinDraftViewer({ params }: { params: BinParams }) {
  return <MeshViewer source="/bin-preview" draft={params} loadingText="OpenSCAD berechnet den Behälter …" />;
}

function MeshViewer({
  source, draft, footprint, dimensions, loadingText = "Geometrie wird geladen …",
}: {
  source: string;
  draft?: Params | BinParams;
  footprint?: Pick<Params, "width" | "height">;
  dimensions?: Model["dimensions"];
  loadingText?: string;
}) {
  const host = useRef<HTMLDivElement>(null),
    reset = useRef<() => void>(() => {});
  const [status, setStatus] = useState<{ message: string; error?: boolean }>({ message: loadingText });
  const [measured, setMeasured] = useState<{
    source: string;
    draft?: Params | BinParams;
    dimensions: Model["dimensions"];
  }>();
  const plateWidth = footprint?.width, plateDepth = footprint?.height;
  useEffect(() => {
    const el = host.current!,
      abort = new AbortController();
    let cleanup = () => {};
    setStatus({ message: loadingText });
    async function show() {
      const response = await fetch(source, {
        signal: abort.signal,
        ...(draft && {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify(draft),
        }),
      });
      if (!response.ok) {
        const info = await response.text();
        throw new Error(info || "Geometrie konnte nicht gelesen werden.");
      }
      const buf = await response.arrayBuffer();
      if (abort.signal.aborted) return;
      if (!buf.byteLength || buf.byteLength % 36)
        throw new Error("Die Datei enthält kein vollständiges Dreiecksnetz.");
      // Canvas resolves CSS palette colors, including OKLCH, to the sRGB used by Three.js.
      const swatch = document.createElement("canvas");
      swatch.width = swatch.height = 1;
      const context = swatch.getContext("2d", { colorSpace: "srgb", willReadFrequently: true });
      if (!context) throw new Error("Die Farben der 3D-Ansicht konnten nicht geladen werden.");
      const styles = getComputedStyle(el);
      const paletteColor = (name: string) => {
        context.fillStyle = styles.getPropertyValue(name).trim();
        context.fillRect(0, 0, 1, 1);
        const [r, g, b] = context.getImageData(0, 0, 1, 1).data;
        return new THREE.Color().setRGB(r / 255, g / 255, b / 255, THREE.SRGBColorSpace);
      };
      const renderer = new THREE.WebGLRenderer({
        antialias: true,
        alpha: true,
      });
      const geom = new THREE.BufferGeometry();
      geom.setAttribute(
        "position",
        new THREE.BufferAttribute(new Float32Array(buf), 3),
      );
      geom.computeVertexNormals();
      geom.computeBoundingBox();
      const box = geom.boundingBox!,
        size = box.getSize(new THREE.Vector3()),
        center = box.getCenter(new THREE.Vector3());
      setMeasured({
        source, draft,
        // Display the assembled footprint even when the viewer separates the segments.
        dimensions: { x: plateWidth ?? size.x, y: plateDepth ?? size.y, z: size.z },
      });
      const span = Math.max(size.length(), 1);
      geom.translate(-center.x, -center.y, -center.z);
      const scene = new THREE.Scene(),
        camera = new THREE.PerspectiveCamera(33, 1, span / 1000, span * 1000);
      camera.up.set(0, 0, 1);
      // Fit the separated pieces inside the vertical field of view on first open and reset.
      const isBaseplate = plateWidth !== undefined;
      const resetDistance = isBaseplate
        ? (span / 2) / Math.sin(THREE.MathUtils.degToRad(camera.fov / 2))
        : span * 2.15;
      const material = new THREE.MeshStandardMaterial({
        color: paletteColor("--filament"),
        metalness: 0.03,
        roughness: 0.64,
        side: THREE.DoubleSide,
        flatShading: true,
      });
      // Neutral illumination preserves the filament hue as the model rotates.
      const lightColor = paletteColor("--light-source");
      const fill = new THREE.HemisphereLight(lightColor, paletteColor("--light-ground"), 1.65);
      fill.position.set(0, 0, 1);
      scene.add(new THREE.Mesh(geom, material), fill);
      const key = new THREE.DirectionalLight(lightColor, 1.8);
      key.position.set(-0.45, -1, 1.6);
      scene.add(key);
      function createGrid() {
        const grid = new THREE.GridHelper(
          span * 1.7, 24,
          paletteColor("--viewer-grid-major"),
          paletteColor("--viewer-grid-minor"),
        );
        grid.rotation.x = Math.PI / 2;
        grid.position.z = -size.z / 2 - span * 0.002;
        return grid;
      }
      let grid = createGrid();
      scene.add(grid);
      renderer.setPixelRatio(Math.min(devicePixelRatio, 2));
      el.append(renderer.domElement);
      const orbit = new OrbitControls(camera, renderer.domElement);
      orbit.minDistance = span * 0.03;
      orbit.maxDistance = span * 15;
      const draw = () => renderer.render(scene, camera);
      const scheme = window.matchMedia("(prefers-color-scheme: dark)");
      const updateGrid = () => {
        scene.remove(grid);
        grid.dispose();
        grid = createGrid();
        scene.add(grid);
        draw();
      };
      scheme.addEventListener("change", updateGrid);
      orbit.addEventListener("change", draw);
      reset.current = () => {
        orbit.target.set(0, 0, 0);
        camera.position
          .set(1, -1.45, isBaseplate ? 1.75 : 1.08)
          .normalize()
          .multiplyScalar(resetDistance / Math.min(1, camera.aspect));
        orbit.update();
        draw();
      };
      const resize = () => {
        const { clientWidth: w, clientHeight: h } = el;
        if (!w || !h) return;
        renderer.setSize(w, h);
        camera.aspect = w / h;
        camera.updateProjectionMatrix();
        draw();
      };
      const observer = new ResizeObserver(resize);
      observer.observe(el);
      resize();
      reset.current();
      setStatus({ message: "" });
      cleanup = () => {
        scheme.removeEventListener("change", updateGrid);
        observer.disconnect();
        orbit.dispose();
        geom.dispose();
        material.dispose();
        grid.dispose();
        renderer.dispose();
        renderer.forceContextLoss();
        renderer.domElement.remove();
        reset.current = () => {};
      };
    }
    show().catch((e) => {
      if (!abort.signal.aborted) setStatus({ message: err(e), error: true });
    });
    return () => {
      abort.abort();
      cleanup();
    };
  }, [source, draft, plateWidth, plateDepth, loadingText]);
  const measureSource = measured?.source === source && measured.draft === draft ? measured : { dimensions };
  return (
    <div className="viewer">
      <div ref={host} className="viewport" />
      <ModelDimensions model={measureSource} viewer />
      {status.message && (
        <div className="viewer-msg" role={status.error ? "alert" : "status"} data-tone={status.error ? "error" : "neutral"}>
          {status.message}
        </div>
      )}
      <button
        type="button"
        className="icon reset"
        title="Ansicht zurücksetzen"
        onClick={() => reset.current()}
      >
        <RotateCcw size={17} />
      </button>
      <div className="viewer-help">
        <MousePointer2 size={13} /> Ziehen zum Drehen <Move size={13} />{" "}
        Rechtsziehen zum Verschieben · Scrollen zum Zoomen
      </div>
    </div>
  );
}
