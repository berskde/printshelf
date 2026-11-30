import * as THREE from "three";

// Canvas resolves CSS palette colors, including OKLCH, to the sRGB used by Three.js.
export function palette(el: Element) {
  const swatch = document.createElement("canvas");
  swatch.width = swatch.height = 1;
  const context = swatch.getContext("2d", { colorSpace: "srgb", willReadFrequently: true });
  if (!context) throw new Error("Die Farben der 3D-Ansicht konnten nicht geladen werden.");
  const styles = getComputedStyle(el);
  return (name: string) => {
    context.clearRect(0, 0, 1, 1);
    context.fillStyle = styles.getPropertyValue(name).trim();
    context.fillRect(0, 0, 1, 1);
    const [r, g, b] = context.getImageData(0, 0, 1, 1).data;
    return new THREE.Color().setRGB(r / 255, g / 255, b / 255, THREE.SRGBColorSpace);
  };
}
