// Amiga Boing Ball, rendered per-pixel in a 640x480 virtual playfield.

struct Params {
    resolution: vec2<f32>,
    ball:       vec2<f32>,
    radius:     f32,
    spin:       f32,
    tilt:       f32,
    linearize:  f32,
}

@group(0) @binding(0) var<uniform> u: Params;

const PI: f32 = 3.14159265;
const VW: f32 = 640.0;
const VH: f32 = 480.0;

const WALL_L: f32 = 96.0;
const WALL_R: f32 = 544.0;
const WALL_T: f32 = 24.0;
const WALL_B: f32 = 376.0;
const CELL: f32 = 32.0;
const FLOOR_B: f32 = 456.0;
const FLOOR_SPREAD: f32 = 1.4;
const FLOOR_ROWS: f32 = 4.0;
const FLOOR_K: f32 = 1.8;

const SHADOW_OFF: vec2<f32> = vec2<f32>(28.0, 14.0);

const BG: vec3<f32> = vec3<f32>(0.667, 0.667, 0.667);
const GRID: vec3<f32> = vec3<f32>(0.667, 0.0, 0.667);
const RED: vec3<f32> = vec3<f32>(0.9, 0.0, 0.0);
const WHITE: vec3<f32> = vec3<f32>(1.0, 1.0, 1.0);

@vertex
fn vs_main(@builtin(vertex_index) vid: u32) -> @builtin(position) vec4<f32> {
    let x = f32((vid << 1u) & 2u) * 2.0 - 1.0;
    let y = f32(vid & 2u) * 2.0 - 1.0;
    return vec4<f32>(x, y, 0.0, 1.0);
}

// Coverage (0..1) of a line at distance d (world units) with half-width hw, antialiased over px.
fn line(d: f32, hw: f32, px: f32) -> f32 {
    return clamp((hw + px * 0.5 - d) / px, 0.0, 1.0);
}

fn grid_dist(v: f32) -> f32 {
    let f = v / CELL;
    return abs(f - round(f)) * CELL;
}

fn room(p: vec2<f32>, px: f32) -> f32 {
    let hw = max(0.75, px * 0.5);
    var g = 0.0;

    let in_wall_x = p.x >= WALL_L - hw && p.x <= WALL_R + hw;
    if (in_wall_x && p.y >= WALL_T - hw && p.y <= WALL_B) {
        g = max(line(grid_dist(p.x - WALL_L), hw, px), line(grid_dist(p.y - WALL_T), hw, px));
    }

    if (p.y >= WALL_B && p.y <= FLOOR_B + hw) {
        let fh = FLOOR_B - WALL_B;
        let t = clamp((p.y - WALL_B) / fh, 0.0, 1.0);
        let s = mix(1.0, FLOOR_SPREAD, t);
        let cx = (WALL_L + WALL_R) * 0.5;
        let xw = cx + (p.x - cx) / s;
        if (xw >= WALL_L - hw && xw <= WALL_R + hw) {
            g = max(g, line(grid_dist(xw - WALL_L) * s, hw, px));

            // Perspective rows: depth d in [0,1], spacing grows toward the viewer.
            let denom = 1.0 + (FLOOR_K - 1.0) * t;
            let d = FLOOR_K * t / denom;
            let dd_dt = FLOOR_K / (denom * denom);
            let row = d * FLOOR_ROWS;
            let row_dist = abs(row - round(row)) / FLOOR_ROWS;
            g = max(g, line(row_dist / dd_dt * fh, hw, px));
        }
    }
    return g;
}

fn disk(p: vec2<f32>, c: vec2<f32>, r: f32, px: f32) -> f32 {
    return clamp((r - length(p - c)) / px + 0.5, 0.0, 1.0);
}

fn ball_color(p: vec2<f32>) -> vec3<f32> {
    let q = (p - u.ball) / u.radius;
    let z = sqrt(max(0.0, 1.0 - dot(q, q)));
    var n = vec3<f32>(q.x, -q.y, z);

    let ct = cos(u.tilt);
    let st = sin(u.tilt);
    n = vec3<f32>(ct * n.x - st * n.y, st * n.x + ct * n.y, n.z);

    let lon = atan2(n.x, n.z) + u.spin;
    let lat = asin(clamp(n.y, -1.0, 1.0));
    let iu = i32(floor(lon / (PI / 8.0)));
    let iv = i32(floor((lat + PI * 0.5) / (PI / 8.0)));
    let checker = ((iu + iv) & 1) == 0;
    let base = select(WHITE, RED, checker);

    let light = normalize(vec3<f32>(-0.4, 0.5, 0.8));
    let shade = 0.78 + 0.22 * max(dot(vec3<f32>(q.x, -q.y, z), light), 0.0);
    return base * shade;
}

@fragment
fn fs_main(@builtin(position) frag: vec4<f32>) -> @location(0) vec4<f32> {
    let scale = min(u.resolution.x / VW, u.resolution.y / VH);
    let offset = (u.resolution - vec2<f32>(VW, VH) * scale) * 0.5;
    let p = (frag.xy - offset) / scale;
    let px = 1.0 / scale;

    let g = room(p, px);
    let shadow = disk(p, u.ball + SHADOW_OFF, u.radius, px);
    let bg = mix(BG, BG * 0.4, shadow);
    let gc = mix(GRID, GRID * 0.4, shadow);
    var col = mix(bg, gc, g);

    let b = disk(p, u.ball, u.radius, px);
    if (b > 0.0) {
        col = mix(col, ball_color(p), b);
    }
    if (u.linearize > 0.5) {
        col = pow(col, vec3<f32>(2.2));
    }
    return vec4<f32>(col, 1.0);
}
