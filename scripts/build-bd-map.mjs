// Builds web/src/lib/data/bangladeshMap.json, the division outlines the /collections map draws.
//
//   node scripts/build-bd-map.mjs <geoBoundaries-BGD-ADM1.geojson>
//
// Source: geoBoundaries gbOpen BGD ADM1 (CC0): https://www.geoboundaries.org/api/current/gbOpen/BGD/ADM1/
// Equirectangular projection scaled by cos(latitude) so Bangladesh keeps its shape; rings are
// thinned with Douglas-Peucker to keep the file small.
import { readFileSync, writeFileSync } from 'node:fs';

const SLUGS = {
  Barisal: ['barishal-division', 'Barishal'],
  Chittagong: ['chattogram-division', 'Chattogram'],
  Dhaka: ['dhaka-division', 'Dhaka'],
  Khulna: ['khulna-division', 'Khulna'],
  Mymensingh: ['mymensingh-division', 'Mymensingh'],
  Rajshani: ['rajshahi-division', 'Rajshahi'],
  Rangpur: ['rangpur-division', 'Rangpur'],
  Sylhet: ['sylhet-division', 'Sylhet'],
};
const K = Math.cos((23.7 * Math.PI) / 180);
const SCALE = 100; // projected degrees to svg units
const TOLERANCE = 0.004; // degrees

const project = ([lng, lat]) => [lng * K * SCALE, -lat * SCALE];

function simplify(pts, tol) {
  if (pts.length < 4) return pts;
  const [a, b] = [pts[0], pts[pts.length - 1]];
  let max = 0;
  let at = 0;
  for (let i = 1; i < pts.length - 1; i++) {
    const d = dist(pts[i], a, b);
    if (d > max) [max, at] = [d, i];
  }
  if (max <= tol) return [a, b];
  return [...simplify(pts.slice(0, at + 1), tol).slice(0, -1), ...simplify(pts.slice(at), tol)];
}
function dist(p, a, b) {
  const dx = b[0] - a[0];
  const dy = b[1] - a[1];
  const len = Math.hypot(dx, dy);
  if (!len) return Math.hypot(p[0] - a[0], p[1] - a[1]);
  return Math.abs(dy * p[0] - dx * p[1] + b[0] * a[1] - b[1] * a[0]) / len;
}

const geo = JSON.parse(readFileSync(process.argv[2], 'utf8'));
const rings = (f) => (f.geometry.type === 'Polygon' ? f.geometry.coordinates : f.geometry.coordinates.flat(1));
let minX = Infinity, minY = Infinity, maxX = -Infinity, maxY = -Infinity;
const out = [];
for (const f of geo.features) {
  const meta = SLUGS[f.properties.shapeName];
  if (!meta) throw new Error(`unknown division ${f.properties.shapeName}`);
  const paths = [];
  let best = { area: 0, c: [0, 0] };
  for (const ring of rings(f)) {
    const pts = simplify(ring.map(project), TOLERANCE * SCALE);
    if (pts.length < 4) continue;
    for (const [x, y] of pts) {
      minX = Math.min(minX, x); maxX = Math.max(maxX, x);
      minY = Math.min(minY, y); maxY = Math.max(maxY, y);
    }
    // Shoelace area and centroid of the largest ring: where the label goes.
    let area = 0, cx = 0, cy = 0;
    for (let i = 0; i < pts.length - 1; i++) {
      const [x0, y0] = pts[i];
      const [x1, y1] = pts[i + 1];
      const w = x0 * y1 - x1 * y0;
      area += w; cx += (x0 + x1) * w; cy += (y0 + y1) * w;
    }
    area /= 2;
    if (Math.abs(area) > best.area) best = { area: Math.abs(area), c: [cx / (6 * area), cy / (6 * area)] };
    paths.push(pts);
  }
  out.push({ slug: meta[0], name: meta[1], paths, c: best.c });
}
const r = (n) => Math.round((n - 0) * 10) / 10;
const pad = 4;
const result = {
  viewBox: [r(minX - pad), r(minY - pad), r(maxX - minX + 2 * pad), r(maxY - minY + 2 * pad)],
  divisions: out
    .sort((a, b) => a.name.localeCompare(b.name))
    .map((d) => ({
      slug: d.slug,
      name: d.name,
      d: d.paths.map((p) => 'M' + p.map(([x, y]) => `${r(x)} ${r(y)}`).join('L') + 'Z').join(''),
      cx: r(d.c[0]),
      cy: r(d.c[1]),
    })),
};
writeFileSync('web/src/lib/data/bangladeshMap.json', JSON.stringify(result) + '\n');
console.log(JSON.stringify(result.viewBox), result.divisions.map((d) => d.name + ':' + d.d.length).join(' '));
