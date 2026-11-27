import { millimetres, type Model } from "./data";
import "./dimensions.css";

export function ModelDimensions({
  model,
  viewer = false,
}: {
  model: Pick<Model, "dimensions">;
  viewer?: boolean;
}) {
  const size = model.dimensions;
  if (!size) {
    return viewer ? null : (
      <span className="model-dimensions">Maße nicht verfügbar</span>
    );
  }
  const width = millimetres.format(size.x);
  const depth = millimetres.format(size.y);
  const height = millimetres.format(size.z);
  if (viewer) {
    return (
      <dl className="viewer-dimensions" aria-label="Außenmaße">
        <dt>Breite</dt>
        <dd>{width} mm</dd>
        <dt>Tiefe</dt>
        <dd>{depth} mm</dd>
        <dt>Höhe</dt>
        <dd>{height} mm</dd>
      </dl>
    );
  }
  return (
    <span className="model-dimensions" title="Breite × Tiefe × Höhe">
      <abbr title="Breite × Tiefe × Höhe">B × T × H</abbr>
      <span>
        {width} × {depth} × {height} mm
      </span>
    </span>
  );
}
