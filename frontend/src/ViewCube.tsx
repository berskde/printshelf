import { useRef, type RefObject } from "react";
import * as THREE from "three";
import { Home, RotateCcw, RotateCw } from "lucide-react";

const SIZE = 52; // px

type Face = { label: string; n: THREE.Vector3; u: THREE.Vector3; v: THREE.Vector3 };
// u points right and v down on each face when it is viewed head-on with Z up.
// The drawer front faces -Y, towards the default camera.
const v3 = (x: number, y: number, z: number) => new THREE.Vector3(x, y, z);
const FACES: Face[] = [
  { label: "Oben", n: v3(0, 0, 1), u: v3(1, 0, 0), v: v3(0, -1, 0) },
  { label: "Unten", n: v3(0, 0, -1), u: v3(1, 0, 0), v: v3(0, 1, 0) },
  { label: "Vorne", n: v3(0, -1, 0), u: v3(1, 0, 0), v: v3(0, 0, -1) },
  { label: "Hinten", n: v3(0, 1, 0), u: v3(-1, 0, 0), v: v3(0, 0, -1) },
  { label: "Rechts", n: v3(1, 0, 0), u: v3(0, 1, 0), v: v3(0, 0, -1) },
  { label: "Links", n: v3(-1, 0, 0), u: v3(0, -1, 0), v: v3(0, 0, -1) },
];
const STEPS = [-1, 0, 1] as const;
const FLIP = new THREE.Matrix4().makeScale(1, -1, 1); // camera Y up to CSS Y down

export type CubeHandle = { orient: (view: THREE.Matrix4) => void };

/**
 * A navigation cube like in CAD programs. Each face is split into a 3 × 3
 * grid: the centre looks at the face, the edges and corners look along the
 * diagonal between the adjoining faces.
 */
export function ViewCube({ handle, look, roll, home }: {
  handle: RefObject<CubeHandle | null>;
  look: (direction: THREE.Vector3) => void;
  roll: (direction: 1 | -1) => void;
  home: () => void;
}) {
  const faces = useRef<(HTMLDivElement | null)[]>([]);
  handle.current = {
    orient(view) {
      const rotation = new THREE.Matrix4().extractRotation(view);
      FACES.forEach((f, i) => {
        const el = faces.current[i];
        if (!el) return;
        const place = new THREE.Matrix4().makeBasis(f.u, f.v, f.n).setPosition(f.n.clone().multiplyScalar(SIZE / 2));
        const m = FLIP.clone().multiply(rotation).multiply(place);
        el.style.transform = `matrix3d(${m.elements.map(e => +e.toFixed(6)).join(",")})`;
      });
    },
  };
  return (
    <div className="view-cube" role="group" aria-label="Ansicht ausrichten">
      <div className="view-cube-stage" style={{ width: SIZE, height: SIZE }}>
        {FACES.map((f, i) => (
          <div key={f.label} className="view-cube-face" ref={el => { faces.current[i] = el; }}
            style={{ width: SIZE, height: SIZE, marginLeft: -SIZE / 2, marginTop: -SIZE / 2 }}>
            <span>{f.label}</span>
            {STEPS.flatMap(j => STEPS.map(k => {
              const dir = f.n.clone().addScaledVector(f.u, k).addScaledVector(f.v, j);
              const name = k === 0 && j === 0 ? f.label : "Diagonal";
              return (
                <button key={`${j},${k}`} type="button" tabIndex={k === 0 && j === 0 ? 0 : -1}
                  data-part={k === 0 && j === 0 ? "face" : k === 0 || j === 0 ? "edge" : "corner"}
                  title={k === 0 && j === 0 ? `Ansicht von ${f.label.toLowerCase()}` : undefined}
                  aria-label={name} onClick={() => look(dir)} />
              );
            }))}
          </div>
        ))}
      </div>
      <div className="view-cube-tools">
        <button type="button" className="icon" title="Ansicht nach links drehen" aria-label="Ansicht nach links drehen" onClick={() => roll(-1)}>
          <RotateCcw size={13} />
        </button>
        <button type="button" className="icon" title="Startansicht" aria-label="Startansicht" onClick={home}>
          <Home size={13} />
        </button>
        <button type="button" className="icon" title="Ansicht nach rechts drehen" aria-label="Ansicht nach rechts drehen" onClick={() => roll(1)}>
          <RotateCw size={13} />
        </button>
      </div>
    </div>
  );
}
