import * as THREE from "three";

const Z = new THREE.Vector3(0, 0, 1);

/**
 * Camera controls like in CAD programs. Dragging sideways turns the view
 * around the vertical axis of the drawer, dragging up and down tilts it
 * around the screen's horizontal axis without a limit, so the view can go
 * over the top and below the drawer. Neither motion tilts the horizon.
 * Right or middle drag pans, the wheel zooms.
 */
export class Turntable {
  target = new THREE.Vector3();
  enabled = true;
  minDistance = 1;
  maxDistance = Infinity;
  private drag?: { id: number; x: number; y: number; pan: boolean };

  constructor(private camera: THREE.PerspectiveCamera, private el: HTMLElement, private changed: () => void) {
    el.addEventListener("pointerdown", this.down);
    el.addEventListener("pointermove", this.move);
    el.addEventListener("pointerup", this.up);
    el.addEventListener("pointercancel", this.up);
    el.addEventListener("wheel", this.wheel, { passive: false });
    el.addEventListener("contextmenu", this.menu);
  }

  private down = (ev: PointerEvent) => {
    if (!this.enabled || this.drag || ![0, 1, 2].includes(ev.button)) return;
    this.drag = { id: ev.pointerId, x: ev.clientX, y: ev.clientY, pan: ev.button !== 0 || ev.shiftKey };
    this.el.setPointerCapture(ev.pointerId);
  };

  private move = (ev: PointerEvent) => {
    const d = this.drag;
    if (!d || ev.pointerId !== d.id) return;
    const dx = ev.clientX - d.x, dy = ev.clientY - d.y;
    d.x = ev.clientX;
    d.y = ev.clientY;
    if (d.pan) this.pan(dx, dy);
    else this.rotate(dx, dy);
    this.changed();
  };

  private up = (ev: PointerEvent) => {
    if (this.drag?.id === ev.pointerId) this.drag = undefined;
  };

  private menu = (ev: Event) => ev.preventDefault();

  private rotate(dx: number, dy: number) {
    const speed = (2 * Math.PI) / Math.max(this.el.clientHeight, 300);
    const q = this.camera.quaternion;
    const up = new THREE.Vector3(0, 1, 0).applyQuaternion(q);
    const right = new THREE.Vector3(1, 0, 0).applyQuaternion(q);
    // Upside down, a sideways drag would otherwise turn the wrong way.
    const sign = up.dot(Z) < 0 ? 1 : -1;
    const turn = new THREE.Quaternion().setFromAxisAngle(Z, sign * dx * speed)
      .multiply(new THREE.Quaternion().setFromAxisAngle(right, -dy * speed));
    const offset = this.camera.position.clone().sub(this.target).applyQuaternion(turn);
    this.camera.position.copy(this.target).add(offset);
    this.camera.quaternion.premultiply(turn).normalize();
    this.camera.up.set(0, 1, 0).applyQuaternion(this.camera.quaternion);
  }

  private pan(dx: number, dy: number) {
    const distance = this.camera.position.distanceTo(this.target);
    const scale = (2 * distance * Math.tan(THREE.MathUtils.degToRad(this.camera.fov / 2))) / Math.max(this.el.clientHeight, 1);
    const shift = new THREE.Vector3(-dx * scale, dy * scale, 0).applyQuaternion(this.camera.quaternion);
    this.camera.position.add(shift);
    this.target.add(shift);
  }

  private wheel = (ev: WheelEvent) => {
    if (!this.enabled) return;
    ev.preventDefault();
    const offset = this.camera.position.clone().sub(this.target);
    const distance = THREE.MathUtils.clamp(offset.length() * Math.exp(ev.deltaY * 0.0012), this.minDistance, this.maxDistance);
    this.camera.position.copy(this.target).addScaledVector(offset.normalize(), distance);
    this.changed();
  };

  dispose() {
    this.el.removeEventListener("pointerdown", this.down);
    this.el.removeEventListener("pointermove", this.move);
    this.el.removeEventListener("pointerup", this.up);
    this.el.removeEventListener("pointercancel", this.up);
    this.el.removeEventListener("wheel", this.wheel);
    this.el.removeEventListener("contextmenu", this.menu);
  }
}
