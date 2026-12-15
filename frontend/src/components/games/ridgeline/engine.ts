// Ridgeline: a hill-driving game. A small rover on sprung wheels crosses endless procedural
// hills; fuel runs down, cans refill it, coins and tricks add up, and touching the ground with
// the driver's head ends the run. World units are metres with y pointing up.

export type Input = { gas: boolean; brake: boolean };
export type Toast = { text: string; tone: "coin" | "fuel" | "trick" };
export type EndReason = "crash" | "fuel";
export type Hud = { distance: number; fuel: number; coins: number; speed: number; airborne: boolean };
export type Callbacks = { toast: (t: Toast) => void; end: (reason: EndReason, distance: number, coins: number) => void };

type Vec = { x: number; y: number };
type Wheel = { p: Vec; v: Vec; spin: number; ground: boolean; n: Vec };
type Item = { x: number; y: number; kind: "coin" | "gem" | "fuel"; taken: boolean };
type Particle = { x: number; y: number; vx: number; vy: number; life: number; max: number; size: number; color: string; gravity: number };

// --- Physics constants (tuned by feel) ---
const G = 14;
const BODY_M = 2;
const BODY_I = 1.1;
const WHEEL_M = 0.3;
const WHEEL_R = 0.42;
const ANCHORS: Vec[] = [
  { x: -0.95, y: -0.42 },
  { x: 0.95, y: -0.42 },
];
const K_AX = 260; // suspension spring along the strut
const C_AX = 14;
const K_PERP = 3000; // keeps the wheel on its strut
const C_PERP = 40;
const DRIVE = 17; // N per wheel on the ground
const BRAKE = 24;
const V_MAX = 22;
const V_REV = 6;
const HULL: Vec[] = [
  { x: -1.28, y: -0.2 },
  { x: 1.28, y: -0.22 },
  { x: 1.22, y: 0.2 },
  { x: -1.24, y: 0.32 },
];
const HEAD: Vec = { x: -0.1, y: 0.82 };
const HEAD_R = 0.27;
const SUBSTEPS = 8;
const STEP = 1 / 60 / SUBSTEPS;
const FUEL_GAS = 2.4; // per second with the throttle open
const FUEL_IDLE = 0.5;

// --- Terrain ---
const smoother = (t: number) => t * t * t * (t * (t * 6 - 15) + 10);
const smoothstep = (a: number, b: number, x: number) => {
  const t = Math.min(1, Math.max(0, (x - a) / (b - a)));
  return t * t * (3 - 2 * t);
};

class Noise {
  constructor(private seed: number) {}
  private at(i: number) {
    let h = Math.imul(i ^ this.seed, 2654435761);
    h ^= h >>> 15;
    h = Math.imul(h, 2246822519);
    h ^= h >>> 13;
    return ((h >>> 0) / 4294967296) * 2 - 1;
  }
  sample(x: number, spacing: number) {
    const f = x / spacing;
    const i = Math.floor(f);
    const a = this.at(i);
    return a + (this.at(i + 1) - a) * smoother(f - i);
  }
}

export class Terrain {
  private big: Noise;
  private small: Noise;
  constructor(seed: number) {
    this.big = new Noise(seed);
    this.small = new Noise(seed * 7 + 13);
  }
  /** Ground height at x: flat at the start, hills growing taller with distance, a wall behind. */
  h(x: number) {
    if (x < -6) return (-6 - x) * 2.5;
    const d = Math.max(0, x);
    const amp = 1.4 + (Math.min(d, 2500) / 2500) * 4.6;
    const rough = Math.min(0.25 + d / 4000, 0.7);
    return smoothstep(4, 40, x) * (this.big.sample(x, 15) * amp + this.small.sample(x, 4.2) * rough);
  }
  slope(x: number) {
    const e = 0.04;
    return (this.h(x + e) - this.h(x - e)) / (2 * e);
  }
  /** Unit normal and signed distance of point (x, y) above the ground's tangent line. */
  contact(x: number, y: number) {
    const s = this.slope(x);
    const inv = 1 / Math.hypot(1, s);
    return { n: { x: -s * inv, y: inv }, dist: (y - this.h(x)) * inv };
  }
}

function mulberry32(seed: number) {
  return () => {
    seed = (seed + 0x6d2b79f5) | 0;
    let t = Math.imul(seed ^ (seed >>> 15), 1 | seed);
    t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

const rot = (p: Vec, c: number, s: number): Vec => ({ x: p.x * c - p.y * s, y: p.x * s + p.y * c });

const SEED = 20261216;

export class Ridgeline {
  input: Input = { gas: false, brake: false };
  running = false;
  over = false;
  best = 0;

  private terrain = new Terrain(SEED);
  private body = { p: { x: 0, y: 0 }, v: { x: 0, y: 0 }, a: 0, w: 0 };
  private wheels: Wheel[] = [];
  private fuel = 100;
  private coins = 0;
  private maxX = 0;
  private time = 0;
  private emptyFor = 0;
  private airTime = 0;
  private airRot = 0;
  private hullTouch = false;
  private items: Item[] = [];
  private nextCoinX = 25;
  private nextFuelX = 140;
  private fuelIndex = 0;
  private rand = mulberry32(SEED);
  private particles: Particle[] = [];
  private cam = { x: 0, y: 0, s: 40 };
  private stars: { x: number; y: number; r: number; a: number }[] = [];
  private ridgeA = new Noise(SEED + 101);
  private ridgeB = new Noise(SEED + 202);
  private acc = 0;
  private shake = 0;

  constructor(private cb: Callbacks) {
    const r = mulberry32(7);
    for (let i = 0; i < 140; i++) this.stars.push({ x: r(), y: r() * 0.7, r: r() * 1.3 + 0.3, a: r() * 0.6 + 0.2 });
    this.reset();
  }

  reset() {
    const y0 = this.terrain.h(0) + WHEEL_R + 0.5;
    this.body = { p: { x: 0, y: y0 + 0.42 }, v: { x: 0, y: 0 }, a: 0, w: 0 };
    this.wheels = ANCHORS.map((a) => ({ p: { x: a.x, y: y0 }, v: { x: 0, y: 0 }, spin: 0, ground: false, n: { x: 0, y: 1 } }));
    this.fuel = 100;
    this.coins = 0;
    this.maxX = 0;
    this.time = 0;
    this.emptyFor = 0;
    this.airTime = 0;
    this.airRot = 0;
    this.items = [];
    this.nextCoinX = 25;
    this.nextFuelX = 140;
    this.fuelIndex = 0;
    this.rand = mulberry32(SEED);
    this.particles = [];
    this.running = false;
    this.over = false;
    this.acc = 0;
    this.input = { gas: false, brake: false };
    this.cam = { x: this.body.p.x, y: this.body.p.y, s: this.cam.s };
  }

  start() {
    if (this.over) this.reset();
    this.running = true;
  }

  hud(): Hud {
    const b = this.body;
    return {
      distance: Math.max(0, Math.floor(this.maxX)),
      fuel: this.fuel,
      coins: this.coins,
      speed: Math.hypot(b.v.x, b.v.y),
      airborne: this.airTime > 0.25,
    };
  }

  /** Advances the simulation by a frame's worth of real time (fixed 1/480 s steps). */
  update(dt: number) {
    this.acc += Math.min(dt, 0.05);
    const live = this.running && !this.over;
    while (this.acc >= STEP) {
      this.acc -= STEP;
      if (live || this.over) this.step(STEP);
    }
    this.tickParticles(Math.min(dt, 0.05));
    this.follow(Math.min(dt, 0.05));
  }

  private step(dt: number) {
    const live = this.running && !this.over;
    const gas = live && this.input.gas && this.fuel > 0;
    const brake = live && this.input.brake;
    const b = this.body;
    const c = Math.cos(b.a);
    const s = Math.sin(b.a);
    let fx = 0;
    let fy = -G * BODY_M;
    let tq = 0;

    this.wheels.forEach((w, i) => {
      const r = rot(ANCHORS[i], c, s);
      const ax = b.p.x + r.x;
      const ay = b.p.y + r.y;
      const vax = b.v.x - b.w * r.y;
      const vay = b.v.y + b.w * r.x;
      const dx = w.p.x - ax;
      const dy = w.p.y - ay;
      const rvx = w.v.x - vax;
      const rvy = w.v.y - vay;
      // Into the body's frame: x along the chassis, y along the strut.
      const lx = dx * c + dy * s;
      const ly = -dx * s + dy * c;
      const lvx = rvx * c + rvy * s;
      const lvy = -rvx * s + rvy * c;
      const flx = -K_PERP * lx - C_PERP * lvx;
      let fly = -K_AX * ly - C_AX * lvy;
      if (ly > 0.22) fly -= (ly - 0.22) * K_PERP; // bump stop
      if (ly < -0.3) fly -= (ly + 0.3) * K_PERP; // full droop
      const Fx = flx * c - fly * s;
      const Fy = flx * s + fly * c;
      w.v.x += (Fx / WHEEL_M) * dt;
      w.v.y += (Fy / WHEEL_M - G) * dt;
      fx -= Fx;
      fy -= Fy;
      tq += r.x * -Fy - r.y * -Fx;

      // Engine and brakes push the wheel along the ground it's touching.
      const tx = w.n.y;
      const ty = -w.n.x;
      const vt = w.v.x * tx + w.v.y * ty;
      if (w.ground) {
        let f: number;
        if (gas) f = DRIVE * Math.min(1.3, Math.max(0, 1 - vt / V_MAX));
        else if (brake) f = vt > 0.5 ? -BRAKE : -DRIVE * 0.6 * Math.max(0, 1 + vt / V_REV);
        else f = -vt * 0.6;
        w.v.x += ((tx * f) / WHEEL_M) * dt;
        w.v.y += ((ty * f) / WHEEL_M) * dt;
        w.spin += (vt / WHEEL_R) * dt;
      } else {
        w.spin += (gas ? 30 : brake ? -12 : 0) * dt;
      }
    });

    // Throttle and brake also tip the rover: a little on the ground, a lot in the air.
    const grounded = this.wheels.some((w) => w.ground);
    const lean = gas ? 1 : brake ? -1 : 0;
    tq += lean * (grounded ? 2.2 : 6.5) * BODY_I;

    b.v.x += (fx / BODY_M) * dt;
    b.v.y += (fy / BODY_M) * dt;
    b.w += (tq / BODY_I) * dt;
    b.w *= 1 - 0.4 * dt;
    b.w = Math.max(-8, Math.min(8, b.w));
    b.p.x += b.v.x * dt;
    b.p.y += b.v.y * dt;
    b.a += b.w * dt;
    for (const w of this.wheels) {
      w.p.x += w.v.x * dt;
      w.p.y += w.v.y * dt;
    }

    // Wheels on the ground: push out, drop the inward velocity.
    for (const w of this.wheels) {
      const { n, dist } = this.terrain.contact(w.p.x, w.p.y);
      w.n = n;
      w.ground = dist < WHEEL_R + 0.03;
      if (dist < WHEEL_R) {
        const pen = WHEEL_R - dist;
        w.p.x += n.x * pen;
        w.p.y += n.y * pen;
        const vn = w.v.x * n.x + w.v.y * n.y;
        if (vn < 0) {
          w.v.x -= n.x * vn;
          w.v.y -= n.y * vn;
          if (vn < -7) this.shake = Math.min(1, this.shake + -vn / 30);
        }
      }
    }

    // The chassis itself: rigid-body impulses with friction, so it can scrape and tumble.
    const c2 = Math.cos(b.a);
    const s2 = Math.sin(b.a);
    this.hullTouch = false;
    for (const hp of HULL) {
      const r = rot(hp, c2, s2);
      const { n, dist } = this.terrain.contact(b.p.x + r.x, b.p.y + r.y);
      if (dist >= 0) continue;
      this.hullTouch = true;
      b.p.x -= n.x * dist;
      b.p.y -= n.y * dist;
      const vpx = b.v.x - b.w * r.y;
      const vpy = b.v.y + b.w * r.x;
      const vn = vpx * n.x + vpy * n.y;
      if (vn >= 0) continue;
      const rn = r.x * n.y - r.y * n.x;
      const jn = (-1.15 * vn) / (1 / BODY_M + (rn * rn) / BODY_I);
      b.v.x += (n.x * jn) / BODY_M;
      b.v.y += (n.y * jn) / BODY_M;
      b.w += (rn * jn) / BODY_I;
      const tx = n.y;
      const ty = -n.x;
      const vt = vpx * tx + vpy * ty;
      const rt = r.x * ty - r.y * tx;
      let jt = -vt / (1 / BODY_M + (rt * rt) / BODY_I);
      jt = Math.max(-0.5 * jn, Math.min(0.5 * jn, jt));
      b.v.x += (tx * jt) / BODY_M;
      b.v.y += (ty * jt) / BODY_M;
      b.w += (rt * jt) / BODY_I;
      if (Math.abs(vt) > 3 && this.rand() < 0.15) this.burst(b.p.x + r.x, b.p.y + r.y, 1, "#fbbf24", 4, 0.35);
    }

    if (!live) return;
    this.time += dt;
    this.maxX = Math.max(this.maxX, b.p.x);

    // Head on the ground ends the run.
    const head = rot(HEAD, c2, s2);
    const hx = b.p.x + head.x;
    const hy = b.p.y + head.y;
    if (this.time > 0.5 && this.terrain.contact(hx, hy).dist < HEAD_R) {
      this.finish("crash");
      this.burst(hx, hy, 40, "#f472b6", 9, 0.8);
      this.burst(hx, hy, 20, "#fbbf24", 7, 0.6);
      this.shake = 1;
      return;
    }

    // Fuel.
    this.fuel = Math.max(0, this.fuel - (gas ? FUEL_GAS : FUEL_IDLE) * dt);
    if (this.fuel <= 0) {
      this.emptyFor += dt;
      const slow = Math.hypot(b.v.x, b.v.y) < 0.6;
      if ((slow && this.emptyFor > 1.5) || this.emptyFor > 10) {
        this.finish("fuel");
        return;
      }
    }

    // Tricks: time in the air and full rotations, paid on landing.
    const airborne = !this.wheels.some((w) => w.ground) && !this.hullTouch;
    if (airborne) {
      this.airTime += dt;
      this.airRot += b.w * dt;
    } else if (this.airTime > 0) {
      this.land();
      this.airTime = 0;
      this.airRot = 0;
    }

    // Pickups.
    this.spawnUntil(b.p.x + 60);
    for (const it of this.items) {
      if (it.taken) continue;
      const reach = it.kind === "fuel" ? 1.3 : 1.0;
      const near = [b.p, ...this.wheels.map((w) => w.p)].some((p) => Math.hypot(p.x - it.x, p.y - it.y) < reach);
      if (!near) continue;
      it.taken = true;
      if (it.kind === "fuel") {
        this.fuel = 100;
        this.emptyFor = 0;
        this.burst(it.x, it.y, 24, "#fb923c", 6, 0.6);
        this.cb.toast({ text: "Fuel refilled", tone: "fuel" });
      } else {
        const v = it.kind === "gem" ? 5 : 1;
        this.coins += v;
        this.burst(it.x, it.y, it.kind === "gem" ? 18 : 8, it.kind === "gem" ? "#22d3ee" : "#fcd34d", 4, 0.45);
        if (v > 1) this.cb.toast({ text: `+${v} gem`, tone: "coin" });
      }
    }
    this.items = this.items.filter((it) => it.x > b.p.x - 40);

    // Dust behind driven wheels.
    if ((gas || brake) && this.rand() < 0.08) {
      for (const w of this.wheels) {
        if (!w.ground) continue;
        const sp = Math.hypot(w.v.x, w.v.y);
        if (sp < 2) continue;
        this.particles.push({
          x: w.p.x - w.n.x * WHEEL_R,
          y: w.p.y - w.n.y * WHEEL_R,
          vx: -w.v.x * 0.15 + (this.rand() - 0.5),
          vy: 1 + this.rand() * 1.5,
          life: 0,
          max: 0.6 + this.rand() * 0.4,
          size: 0.08 + this.rand() * 0.12,
          color: "#a78bfa",
          gravity: 2,
        });
      }
    }
  }

  private land() {
    const flips = Math.floor((Math.abs(this.airRot) + 0.6) / (Math.PI * 2));
    let bonus = 0;
    if (this.airTime > 1) {
      const air = Math.round(this.airTime * 2);
      bonus += air;
      this.cb.toast({ text: `Air ${this.airTime.toFixed(1)}s  +${air}`, tone: "trick" });
    }
    if (flips > 0) {
      const name = this.airRot > 0 ? "Backflip" : "Frontflip";
      bonus += 10 * flips;
      this.cb.toast({ text: `${flips > 1 ? `${flips}× ` : ""}${name}!  +${10 * flips}`, tone: "trick" });
    }
    this.coins += bonus;
  }

  private finish(reason: EndReason) {
    this.over = true;
    this.input = { gas: false, brake: false };
    const distance = Math.max(0, Math.floor(this.maxX));
    this.best = Math.max(this.best, distance);
    this.cb.end(reason, distance, this.coins);
  }

  private spawnUntil(x: number) {
    while (this.nextFuelX < x) {
      const fx = this.nextFuelX;
      this.items.push({ x: fx, y: this.terrain.h(fx) + 0.8, kind: "fuel", taken: false });
      this.fuelIndex++;
      this.nextFuelX += 140 + this.fuelIndex * 22;
    }
    while (this.nextCoinX < x) {
      const gx = this.nextCoinX;
      const count = 5 + Math.floor(this.rand() * 4);
      const gem = this.rand() < 0.14;
      const clear = this.items.every((it) => it.kind !== "fuel" || Math.abs(it.x - gx) > 10);
      if (clear) {
        for (let i = 0; i < count; i++) {
          const cx = gx + i * 1.5;
          this.items.push({ x: cx, y: this.terrain.h(cx) + 1.15, kind: gem && i === Math.floor(count / 2) ? "gem" : "coin", taken: false });
        }
      }
      this.nextCoinX += 30 + this.rand() * 25;
    }
  }

  private burst(x: number, y: number, n: number, color: string, speed: number, life: number) {
    for (let i = 0; i < n && this.particles.length < 400; i++) {
      const a = this.rand() * Math.PI * 2;
      const v = speed * (0.3 + this.rand() * 0.7);
      this.particles.push({ x, y, vx: Math.cos(a) * v, vy: Math.sin(a) * v + 1, life: 0, max: life * (0.6 + this.rand() * 0.6), size: 0.05 + this.rand() * 0.08, color, gravity: 9 });
    }
  }

  private tickParticles(dt: number) {
    for (const p of this.particles) {
      p.life += dt;
      p.vy -= p.gravity * dt;
      p.x += p.vx * dt;
      p.y += p.vy * dt;
    }
    this.particles = this.particles.filter((p) => p.life < p.max);
    this.shake = Math.max(0, this.shake - dt * 2.5);
  }

  private follow(dt: number) {
    const b = this.body;
    const look = Math.max(-2, Math.min(6, b.v.x * 0.3));
    const k = 1 - Math.exp(-dt * 4);
    this.cam.x += (b.p.x + look - this.cam.x) * k;
    this.cam.y += (b.p.y + 0.8 - this.cam.y) * (1 - Math.exp(-dt * 3));
  }

  // --- Drawing ---

  render(ctx: CanvasRenderingContext2D, W: number, H: number) {
    const speed = Math.hypot(this.body.v.x, this.body.v.y);
    // About 20 m across on wide screens, 13 m on a phone held upright, zooming out with speed.
    const portrait = H > W;
    const target = Math.max(22, Math.min(64, portrait ? W / 13 : Math.min(W / 20, H / 10))) * (1 - Math.min(speed / V_MAX, 1) * 0.18);
    this.cam.s += (target - this.cam.s) * 0.05;
    const S = this.cam.s;
    const jx = (Math.random() - 0.5) * this.shake * 8;
    const jy = (Math.random() - 0.5) * this.shake * 8;
    const ox = W * (portrait ? 0.3 : 0.36) + jx;
    const oy = H * (portrait ? 0.56 : 0.6) + jy;
    const X = (x: number) => (x - this.cam.x) * S + ox;
    const Y = (y: number) => oy - (y - this.cam.y) * S;

    // Sky.
    const sky = ctx.createLinearGradient(0, 0, 0, H);
    sky.addColorStop(0, "#05040b");
    sky.addColorStop(0.55, "#100a22");
    sky.addColorStop(1, "#0a1424");
    ctx.fillStyle = sky;
    ctx.fillRect(0, 0, W, H);
    for (const st of this.stars) {
      const sx = (((st.x * W - this.cam.x * S * 0.02) % W) + W) % W;
      ctx.globalAlpha = st.a;
      ctx.fillStyle = "#e4e4e7";
      ctx.fillRect(sx, st.y * H, st.r, st.r);
    }
    ctx.globalAlpha = 1;
    const moon = ctx.createRadialGradient(W * 0.78, H * 0.2, 0, W * 0.78, H * 0.2, Math.min(W, H) * 0.35);
    moon.addColorStop(0, "rgba(167,139,250,0.35)");
    moon.addColorStop(0.15, "rgba(139,92,246,0.12)");
    moon.addColorStop(1, "rgba(139,92,246,0)");
    ctx.fillStyle = moon;
    ctx.fillRect(0, 0, W, H);
    ctx.fillStyle = "rgba(237,233,254,0.85)";
    ctx.beginPath();
    ctx.arc(W * 0.78, H * 0.2, Math.min(W, H) * 0.045, 0, Math.PI * 2);
    ctx.fill();

    // Far ridges (parallax).
    const ridge = (noise: Noise, p: number, base: number, height: number, color: string) => {
      ctx.beginPath();
      ctx.moveTo(0, H);
      for (let sx = 0; sx <= W + 8; sx += 8) {
        const wx = (sx - ox) / (S * 0.6) + this.cam.x * p;
        const y = noise.sample(wx, 26) * 0.7 + noise.sample(wx, 8) * 0.2;
        ctx.lineTo(sx, H * base - y * height - this.cam.y * S * p * 0.2);
      }
      ctx.lineTo(W, H);
      ctx.closePath();
      ctx.fillStyle = color;
      ctx.fill();
    };
    ridge(this.ridgeA, 0.2, 0.62, H * 0.12, "rgba(76,29,149,0.22)");
    ridge(this.ridgeB, 0.45, 0.72, H * 0.1, "rgba(30,27,75,0.55)");

    // Ground: a filled shape below the surface line, then the glowing edge on top.
    const x0 = this.cam.x + (0 - ox) / S;
    const x1 = this.cam.x + (W - ox) / S;
    const edge = () => {
      ctx.beginPath();
      for (let sx = -6; sx <= W + 6; sx += 5) {
        const y = Y(this.terrain.h(x0 + (sx / W) * (x1 - x0)));
        if (sx === -6) ctx.moveTo(sx, y);
        else ctx.lineTo(sx, y);
      }
    };
    edge();
    ctx.lineTo(W + 6, H + 10);
    ctx.lineTo(-6, H + 10);
    ctx.closePath();
    const ground = ctx.createLinearGradient(0, H * 0.35, 0, H);
    ground.addColorStop(0, "#1e1338");
    ground.addColorStop(1, "#06050b");
    ctx.fillStyle = ground;
    ctx.fill();
    edge();
    ctx.lineJoin = "round";
    ctx.strokeStyle = "rgba(139,92,246,0.18)";
    ctx.lineWidth = 12;
    ctx.stroke();
    const rim = ctx.createLinearGradient(0, 0, W, 0);
    rim.addColorStop(0, "#a78bfa");
    rim.addColorStop(0.5, "#818cf8");
    rim.addColorStop(1, "#22d3ee");
    ctx.strokeStyle = rim;
    ctx.lineWidth = 3;
    ctx.stroke();

    // Distance posts and the best-run flag.
    ctx.font = "600 11px ui-sans-serif, system-ui, sans-serif";
    ctx.textAlign = "center";
    for (let m = Math.ceil(Math.max(0, x0) / 50) * 50; m <= x1; m += 50) {
      if (m === 0) continue;
      const gy = this.terrain.h(m);
      ctx.strokeStyle = "rgba(161,161,170,0.35)";
      ctx.lineWidth = 1.5;
      ctx.beginPath();
      ctx.moveTo(X(m), Y(gy));
      ctx.lineTo(X(m), Y(gy + 1.3));
      ctx.stroke();
      ctx.fillStyle = "rgba(212,212,216,0.7)";
      ctx.fillText(`${m} m`, X(m), Y(gy + 1.3) - 6);
    }
    if (this.best > 0 && this.best >= x0 && this.best <= x1) {
      const gy = this.terrain.h(this.best);
      ctx.strokeStyle = "#fbbf24";
      ctx.lineWidth = 2;
      ctx.beginPath();
      ctx.moveTo(X(this.best), Y(gy));
      ctx.lineTo(X(this.best), Y(gy + 2.4));
      ctx.stroke();
      ctx.fillStyle = "#fbbf24";
      ctx.beginPath();
      ctx.moveTo(X(this.best), Y(gy + 2.4));
      ctx.lineTo(X(this.best) + 0.9 * S, Y(gy + 2.15));
      ctx.lineTo(X(this.best), Y(gy + 1.9));
      ctx.fill();
      ctx.fillText("BEST", X(this.best), Y(gy + 2.4) - 6);
    }

    // Pickups.
    const t = performance.now() / 1000;
    for (const it of this.items) {
      if (it.taken || it.x < x0 - 2 || it.x > x1 + 2) continue;
      const px = X(it.x);
      const py = Y(it.y + Math.sin(t * 3 + it.x) * 0.08);
      if (it.kind === "fuel") {
        const w = 0.55 * S;
        const h = 0.7 * S;
        const glow = ctx.createRadialGradient(px, py, 0, px, py, S * 1.2);
        glow.addColorStop(0, "rgba(251,146,60,0.35)");
        glow.addColorStop(1, "rgba(251,146,60,0)");
        ctx.fillStyle = glow;
        ctx.fillRect(px - S * 1.2, py - S * 1.2, S * 2.4, S * 2.4);
        const can = ctx.createLinearGradient(px - w / 2, 0, px + w / 2, 0);
        can.addColorStop(0, "#f97316");
        can.addColorStop(1, "#e11d48");
        ctx.fillStyle = can;
        ctx.beginPath();
        ctx.roundRect(px - w / 2, py - h / 2, w, h, 0.1 * S);
        ctx.fill();
        ctx.fillStyle = "#fff7ed";
        ctx.font = `800 ${Math.round(0.42 * S)}px ui-sans-serif, system-ui, sans-serif`;
        ctx.textBaseline = "middle";
        ctx.fillText("F", px, py + 0.03 * S);
        ctx.textBaseline = "alphabetic";
        ctx.font = "600 11px ui-sans-serif, system-ui, sans-serif";
      } else {
        const gem = it.kind === "gem";
        const r = (gem ? 0.34 : 0.26) * S;
        const squash = Math.abs(Math.cos(t * 2.5 + it.x * 0.7));
        const g = ctx.createRadialGradient(px, py, 0, px, py, r * 2.2);
        g.addColorStop(0, gem ? "rgba(34,211,238,0.45)" : "rgba(252,211,77,0.4)");
        g.addColorStop(1, "rgba(0,0,0,0)");
        ctx.fillStyle = g;
        ctx.fillRect(px - r * 2.2, py - r * 2.2, r * 4.4, r * 4.4);
        ctx.fillStyle = gem ? "#67e8f9" : "#fcd34d";
        ctx.beginPath();
        if (gem) {
          ctx.moveTo(px, py - r);
          ctx.lineTo(px + r * 0.8 * squash, py);
          ctx.lineTo(px, py + r);
          ctx.lineTo(px - r * 0.8 * squash, py);
        } else {
          ctx.ellipse(px, py, Math.max(r * squash, r * 0.15), r, 0, 0, Math.PI * 2);
        }
        ctx.fill();
      }
    }

    this.drawRover(ctx, X, Y, S);

    // Particles.
    for (const p of this.particles) {
      ctx.globalAlpha = Math.max(0, 1 - p.life / p.max);
      ctx.fillStyle = p.color;
      ctx.beginPath();
      ctx.arc(X(p.x), Y(p.y), Math.max(1, p.size * S), 0, Math.PI * 2);
      ctx.fill();
    }
    ctx.globalAlpha = 1;
  }

  private drawRover(ctx: CanvasRenderingContext2D, X: (x: number) => number, Y: (y: number) => number, S: number) {
    const b = this.body;
    const c = Math.cos(b.a);
    const s = Math.sin(b.a);

    // Struts.
    ctx.strokeStyle = "#52525b";
    ctx.lineWidth = 0.1 * S;
    ctx.lineCap = "round";
    this.wheels.forEach((w, i) => {
      const r = rot(ANCHORS[i], c, s);
      ctx.beginPath();
      ctx.moveTo(X(b.p.x + r.x), Y(b.p.y + r.y));
      ctx.lineTo(X(w.p.x), Y(w.p.y));
      ctx.stroke();
    });

    // Body, in its own frame (metres, y up).
    ctx.save();
    ctx.translate(X(b.p.x), Y(b.p.y));
    ctx.scale(S, -S);
    ctx.rotate(b.a);

    // Headlight beam.
    const beam = ctx.createLinearGradient(1.3, 0, 6, 0);
    beam.addColorStop(0, "rgba(186,230,253,0.22)");
    beam.addColorStop(1, "rgba(186,230,253,0)");
    ctx.fillStyle = beam;
    ctx.beginPath();
    ctx.moveTo(1.3, 0.12);
    ctx.lineTo(6, 1.1);
    ctx.lineTo(6, -1.2);
    ctx.lineTo(1.3, -0.02);
    ctx.fill();

    // Roll cage.
    ctx.strokeStyle = "#c4b5fd";
    ctx.lineWidth = 0.08;
    ctx.lineJoin = "round";
    ctx.beginPath();
    ctx.moveTo(-0.75, 0.3);
    ctx.lineTo(-0.55, 1.14);
    ctx.lineTo(0.35, 1.14);
    ctx.lineTo(0.62, 0.3);
    ctx.stroke();

    // Driver.
    ctx.fillStyle = "#27272a";
    ctx.beginPath();
    ctx.roundRect(-0.38, 0.26, 0.5, 0.46, 0.12);
    ctx.fill();
    ctx.fillStyle = "#f4f4f5";
    ctx.beginPath();
    ctx.arc(HEAD.x, HEAD.y, HEAD_R, 0, Math.PI * 2);
    ctx.fill();
    ctx.fillStyle = "#22d3ee";
    ctx.beginPath();
    ctx.moveTo(HEAD.x + 0.02, HEAD.y + 0.02);
    ctx.arc(HEAD.x, HEAD.y, HEAD_R, -0.55, 0.65);
    ctx.closePath();
    ctx.fill();
    ctx.strokeStyle = "#8b5cf6";
    ctx.lineWidth = 0.05;
    ctx.beginPath();
    ctx.arc(HEAD.x, HEAD.y, HEAD_R * 0.98, 1.2, 2.6);
    ctx.stroke();

    // Chassis.
    const paint = ctx.createLinearGradient(-1.3, 0, 1.3, 0);
    paint.addColorStop(0, "#7c3aed");
    paint.addColorStop(0.55, "#6366f1");
    paint.addColorStop(1, "#06b6d4");
    ctx.fillStyle = paint;
    ctx.beginPath();
    ctx.moveTo(-1.28, -0.2);
    ctx.lineTo(1.18, -0.24);
    ctx.quadraticCurveTo(1.36, -0.22, 1.32, 0);
    ctx.lineTo(1.2, 0.2);
    ctx.lineTo(0.5, 0.32);
    ctx.lineTo(-1.2, 0.32);
    ctx.quadraticCurveTo(-1.34, 0.3, -1.32, 0.1);
    ctx.closePath();
    ctx.fill();
    ctx.strokeStyle = "rgba(255,255,255,0.28)";
    ctx.lineWidth = 0.03;
    ctx.stroke();
    ctx.strokeStyle = "rgba(255,255,255,0.16)";
    ctx.beginPath();
    ctx.moveTo(-1.1, 0.06);
    ctx.lineTo(1.05, 0.03);
    ctx.stroke();
    ctx.fillStyle = "#f43f5e";
    ctx.fillRect(-1.34, 0.08, 0.08, 0.14);
    ctx.fillStyle = "#e0f2fe";
    ctx.beginPath();
    ctx.arc(1.27, 0.06, 0.06, 0, Math.PI * 2);
    ctx.fill();
    ctx.restore();

    // Wheels.
    for (const w of this.wheels) {
      ctx.save();
      ctx.translate(X(w.p.x), Y(w.p.y));
      ctx.scale(S, -S);
      ctx.rotate(-w.spin);
      ctx.fillStyle = "#0b0b10";
      ctx.beginPath();
      ctx.arc(0, 0, WHEEL_R, 0, Math.PI * 2);
      ctx.fill();
      ctx.strokeStyle = "#3f3f46";
      ctx.lineWidth = 0.09;
      ctx.beginPath();
      ctx.arc(0, 0, WHEEL_R - 0.05, 0, Math.PI * 2);
      ctx.stroke();
      ctx.strokeStyle = "#a78bfa";
      ctx.lineWidth = 0.05;
      for (let k = 0; k < 5; k++) {
        const a = (k / 5) * Math.PI * 2;
        ctx.beginPath();
        ctx.moveTo(0, 0);
        ctx.lineTo(Math.cos(a) * 0.24, Math.sin(a) * 0.24);
        ctx.stroke();
      }
      ctx.fillStyle = "#c4b5fd";
      ctx.beginPath();
      ctx.arc(0, 0, 0.08, 0, Math.PI * 2);
      ctx.fill();
      ctx.restore();
    }
  }
}
