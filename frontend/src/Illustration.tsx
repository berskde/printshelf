import { memo } from "react";

type Point = [number, number];
const project = (x: number, y: number, z: number): Point => [
  220 + (x - y) * 1.24,
  110 + (x + y) * 0.57 - z * 1.38,
];
const path = (pts: number[][], close = true) =>
  pts.map((p, i) => (i ? "L" : "M") + p.join(" ")).join(" ") +
  (close ? "Z" : "");
const roundedRect = (x: number, y: number, w: number, d: number, r: number) => {
  const p: Point[] = [];
  for (const [cx, cy, a] of [
    [x + w - r, y + r, -90],
    [x + w - r, y + d - r, 0],
    [x + r, y + d - r, 90],
    [x + r, y + r, 180],
  ]) {
    for (let i = 0; i <= 8; i++) {
      const t = ((a + (90 * i) / 8) * Math.PI) / 180;
      p.push([cx + r * Math.cos(t), cy + r * Math.sin(t)]);
    }
  }
  return p;
};
const ring = (
  x: number,
  y: number,
  w: number,
  d: number,
  r: number,
  z: number,
) => roundedRect(x, y, w, d, r).map(([px, py]) => project(px, py, z));

// Isometric illustration of a three-socket holder on a marked print surface.
function Holder() {
  const holes = (z: number) =>
    [-29, 0, 29].map((x) => ring(x - 10, -11, 20, 22, 4, z));
  const outline = (z: number) => ring(-45, -17, 90, 34, 6, z);
  // The visible side runs along the near perimeter between the two
  // horizontal extrema. Its top and bottom edges share the same vertices.
  const base = outline(0);
  const xs = base.map(([x]) => x);
  const right = xs.indexOf(Math.max(...xs));
  const left = xs.indexOf(Math.min(...xs));
  const front = base.slice(right, left + 1);
  const frontAt = (z: number) => outline(z).slice(right, left + 1);
  const openings = holes(28);
  const floors = holes(16);
  return (
    <g className="filament">
      <defs>
        <linearGradient id="filament">
          <stop stopColor="var(--filament-wall)" />
          <stop offset=".72" stopColor="var(--filament-wall-lit)" />
          <stop offset=".78" stopColor="var(--filament-wall)" />
          <stop offset="1" stopColor="var(--filament-wall-shade)" />
        </linearGradient>
        <linearGradient id="socket-wall">
          <stop stopColor="var(--filament-wall-shade)" />
          <stop offset=".52" stopColor="var(--filament-recess)" />
          <stop offset="1" stopColor="var(--filament-deep)" />
        </linearGradient>
        {openings.map((points, i) => (
          <clipPath key={i} id={`socket-mouth-${i}`}>
            <path d={path(points)} />
          </clipPath>
        ))}
      </defs>
      <path
        d={path(outline(0))}
        fill="var(--filament-shadow)"
        opacity=".7"
        transform="translate(6 3)"
      />
      <path
        d={path([...front, ...frontAt(28).reverse()])}
        fill="url(#filament)"
      />
      {Array.from({ length: 15 }, (_, i) => (
        <path
          key={i}
          d={path(frontAt((i + 1) * 1.75), false)}
          fill="none"
          stroke="var(--filament-recess)"
          opacity=".25"
          strokeWidth=".55"
        />
      ))}
      <path
        d={path(outline(28))}
        fill="var(--filament-top)"
        stroke="var(--filament-rim)"
        strokeWidth=".8"
      />
      {openings.map((points, i) => (
        <g key={i}>
          <g clipPath={`url(#socket-mouth-${i})`}>
            <path d={path(points)} fill="url(#socket-wall)" />
            <path d={path(floors[i])} fill="var(--filament-deep)" />
          </g>
          <path
            d={path(points)}
            fill="none"
            stroke="var(--filament-rim)"
            strokeWidth=".9"
          />
        </g>
      ))}
    </g>
  );
}

// Build a shallow-front bin with two feet and three compartments.
function Insert() {
  const body = roundedRect(-43, -23, 86, 46, 3);
  const rimHeight = (y: number) => 26 - y * 0.21;
  const level = (points: Point[], fraction: number) =>
    points.map(([x, y]) => project(x, y, 5 + fraction * (rimHeight(y) - 5)));
  const bottom = level(body, 0);
  const top = level(body, 1);
  const xs = bottom.map(([x]) => x);
  const front = (points: Point[]) =>
    points.slice(xs.indexOf(Math.max(...xs)), xs.indexOf(Math.min(...xs)) + 1);
  const compartments = [
    roundedRect(-40.5, -20.5, 48, 41, 3),
    roundedRect(10, -20.5, 30.5, 19, 3),
    roundedRect(10, 1, 30.5, 19.5, 3),
  ];

  return (
    <g className="filament">
      <defs>
        <linearGradient id="bin-side">
          <stop stopColor="var(--filament-wall-lit)" />
          <stop offset=".55" stopColor="var(--filament-wall)" />
          <stop offset=".65" stopColor="var(--filament-wall-shade)" />
          <stop offset="1" stopColor="var(--filament-recess)" />
        </linearGradient>
        {compartments.map((points, i) => (
          <clipPath key={i} id={`compartment-${i}`}>
            <path d={path(level(points, 1))} />
          </clipPath>
        ))}
      </defs>
      <path
        d={path(bottom)}
        fill="var(--filament-shadow)"
        opacity=".75"
        transform="translate(5 6)"
      />
      {[-42, 1].map((x) => (
        <g key={x}>
          <path d={path(ring(x + 1, -21, 39, 42, 3, 0))} fill="var(--filament-recess)" />
          <path d={path(ring(x, -22, 41, 44, 3, 2.4))} fill="var(--filament-wall-lit)" />
          <path d={path(ring(x, -22, 41, 44, 3, 3.5))} fill="var(--filament-wall-shade)" />
        </g>
      ))}
      <path
        d={path([...front(bottom), ...front(top).reverse()])}
        fill="url(#bin-side)"
      />
      {Array.from({ length: 9 }, (_, i) => (
        <path
          key={i}
          d={path(front(level(body, (i + 1) / 10)), false)}
          fill="none"
          stroke="var(--filament-recess)"
          strokeWidth=".55"
          opacity=".25"
        />
      ))}
      <path d={path(top)} fill="var(--filament-top)" stroke="var(--filament-rim)" strokeWidth=".8" />
      {compartments.map((points, i) => {
        const lip = level(points, 1);
        const floor = points.map(([x, y]) => project(x, y, 8));
        // The two far walls meet inside each opening. Clip the lowered
        // floor at the near rim so that all three bays have real depth.
        return (
          <g key={i}>
            <g clipPath={`url(#compartment-${i})`}>
              <path d={path(lip)} fill="var(--filament-wall)" />
              <path
                d={path([
                  ...lip.slice(22, 32),
                  ...floor.slice(22, 32).reverse(),
                ])}
                fill="var(--filament-wall-shade)"
              />
              <path d={path(floor)} fill="var(--filament-pigment)" />
              {i === 0 && (
                <path
                  d={path([
                    project(-38, -20.5, 27),
                    project(5, -20.5, 27),
                    project(5, -14, 24),
                    project(-38, -14, 24),
                  ])}
                  fill="var(--filament-top)"
                  stroke="var(--filament-wall-lit)"
                  strokeWidth=".55"
                />
              )}
            </g>
            <path d={path(lip)} fill="none" stroke="var(--filament-rim)" strokeWidth=".8" />
          </g>
        );
      })}
    </g>
  );
}

function Baseplate() {
  const pitch = 25;
  const side = 3 * pitch;
  const outline = path(roundedRect(0, 0, side, side, 2));
  const apertures = (inset: number) =>
    Array.from({ length: 9 }, (_, i) =>
      path(
        roundedRect(
          (i % 3) * pitch + inset,
          Math.floor(i / 3) * pitch + inset,
          pitch - 2 * inset,
          pitch - 2 * inset,
          3.8,
        ),
      ),
    ).join(" ");
  const plane = (z: number) => {
    const [px, py] = project(-side / 2, -side / 2, z);
    return `matrix(1.24 .57 -1.24 .57 ${px} ${py})`;
  };
  return (
    <g className="filament">
      <defs>
        <path id="plate-main" d={outline + apertures(2.9)} fillRule="evenodd" />
        <path
          id="plate-main-rim"
          d={outline + apertures(1.65)}
          fillRule="evenodd"
        />
      </defs>
      <g transform="translate(3 2)">
        <use
          href="#plate-main"
          transform={plane(0)}
          fill="var(--filament-shadow)"
          opacity=".7"
        />
      </g>
      {[0, 0.9, 1.8, 2.7].map((z) => (
        <use
          key={z}
          href="#plate-main"
          transform={plane(z)}
          fill="var(--filament-wall)"
        />
      ))}
      <use
        href="#plate-main"
        transform={plane(3.5)}
        fill="var(--filament-pigment)"
      />
      <use
        href="#plate-main-rim"
        transform={plane(4.8)}
        fill="var(--filament-top)"
        stroke="var(--filament-rim)"
        strokeWidth=".5"
      />
      <g transform={plane(4.8)} fill="var(--filament-wall-shade)">
        {Array.from({ length: 4 }, (_, i) => (
          <circle
            key={i}
            cx={((i % 2) + 1) * pitch}
            cy={(Math.floor(i / 2) + 1) * pitch}
            r="1.1"
          />
        ))}
      </g>
    </g>
  );
}

export const Illustration = memo(function Illustration({
  kind = "models",
}: {
  kind?: "models" | "gridfinity" | "plates";
}) {
  return (
    <svg className="empty-art" viewBox="0 0 440 225" aria-hidden="true">
      <defs>
        <linearGradient id="surface" x2="100%" y2="100%">
          <stop stopColor="var(--mat-top)" />
          <stop offset="1" stopColor="var(--mat-bottom)" />
        </linearGradient>
      </defs>
      <path
        d={path(ring(-72, -55, 144, 110, 6, -5))}
        fill="var(--illustration-shadow)"
        transform="translate(4 5)"
      />
      <path d={path(ring(-72, -55, 144, 110, 6, -3))} fill="var(--mat-edge)" />
      <path d={path(ring(-72, -55, 144, 110, 6, 0))} fill="url(#surface)" />
      <g stroke="var(--mat-grid)" strokeWidth=".65" opacity=".65">
        {Array.from({ length: 15 }, (_, i) => {
          const x = -70 + 10 * i;
          return (
            <path
              key={i}
              d={path([project(x, -50, 0), project(x, 50, 0)], false)}
            />
          );
        })}
        {Array.from({ length: 11 }, (_, i) => {
          const y = -50 + 10 * i;
          return (
            <path
              key={i}
              d={path([project(-70, y, 0), project(70, y, 0)], false)}
            />
          );
        })}
      </g>
      {kind === "models" ? (
        <Holder />
      ) : kind === "gridfinity" ? (
        <Insert />
      ) : (
        <Baseplate />
      )}
    </svg>
  );
});
