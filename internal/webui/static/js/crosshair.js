// Draws a crosshair from its console commands: the pixel commands of today
// (cl_crosshair_length ...) and the older unit commands (cl_crosshairsize ...).
// Moving styles and the scaling of the game are not drawn: an approximation.
import { h, s } from './dom.js';
import { t } from './i18n.js';

/** 'cl_crosshair_length "2"; cl_crosshair_gap -3' -> {name: value} */
export function parseCvars(text) {
  const out = {};
  for (const line of String(text).split(/[\n;]/)) {
    const m = /^\s*(?:set\s+)?([a-z_]\w*)\s+"?(-?[\w.]+)"?/i.exec(line.replace(/\/\/.*$/, ''));
    if (m) out[m[1].toLowerCase()] = m[2];
  }
  return out;
}

const presets = [[250, 50, 50], [50, 250, 50], [250, 250, 50], [50, 50, 250], [50, 250, 250]];

function shape(v) {
  const n = (name, d) => {
    const x = parseFloat(v[name]);
    return Number.isFinite(x) ? x : d;
  };
  const on = name => v[name] === '1' || v[name] === 'true';
  const rgb = prefix => ['r', 'g', 'b'].map(c => Math.round(n(prefix + c, 0)));
  if ('cl_crosshair_length' in v) {
    return {
      size: n('cl_crosshair_length', 4), thick: n('cl_crosshair_thickness', 1), gap: n('cl_crosshair_gap', 0),
      color: rgb('cl_crosshaircolor_'), alpha: n('cl_crosshaircolor_a', 255) / 255, edge: n('cl_crosshair_drawoutline', 0) > 0 ? 1 : 0,
      edgeColor: rgb('cl_crosshairoutline_'), top: !on('cl_crosshair_t'), dot: on('cl_crosshairdot'),
    };
  }
  if (!('cl_crosshairsize' in v)) return null;
  const unit = 2.25; // pixels per unit at 1080 lines
  const kind = n('cl_crosshaircolor', 1);
  return {
    size: Math.round(n('cl_crosshairsize', 5) * unit), thick: Math.max(1, Math.round(n('cl_crosshairthickness', 0.5) * unit)), gap: Math.round(4 + n('cl_crosshairgap', 0)),
    color: kind === 5 ? rgb('cl_crosshaircolor_') : presets[kind] || presets[1],
    alpha: v.cl_crosshairusealpha === undefined || on('cl_crosshairusealpha') ? n('cl_crosshairalpha', 200) / 255 : 1,
    edge: on('cl_crosshair_drawoutline') ? n('cl_crosshair_outlinethickness', 1) : 0, edgeColor: [0, 0, 0], top: !on('cl_crosshair_t'), dot: on('cl_crosshairdot'),
  };
}

/** The preview, or null when the commands do not describe a crosshair. */
export function crosshairView(cvars) {
  const c = shape(cvars);
  if (!c) return null;
  const near = Math.floor(c.thick / 2); // an odd line sits one pixel off centre, as in the game
  const far = c.thick - near;
  const parts = [[far + c.gap, -near, c.size, c.thick], [-near - c.gap - c.size, -near, c.size, c.thick], [-near, far + c.gap, c.thick, c.size]];
  if (c.top) parts.push([-near, -near - c.gap - c.size, c.thick, c.size]);
  if (c.dot) parts.push([-near, -near, c.thick, c.thick]);
  const seen = parts.filter(p => p[2] > 0 && p[3] > 0);
  const rect = ([x, y, width, height], grow, rgb) => s('rect', { x: x - grow, y: y - grow, width: width + 2 * grow, height: height + 2 * grow, fill: `rgb(${rgb.join(',')})`, 'fill-opacity': c.alpha });
  const reach = Math.max(16, c.size + Math.abs(c.gap) + c.thick + 5);
  return h('figure', { class: 'crosshair-box' },
    s('svg', { class: 'crosshair', viewBox: `${-reach} ${-reach} ${2 * reach} ${2 * reach}`, role: 'img', 'aria-label': t('cross.label'), 'shape-rendering': 'crispEdges' },
      c.edge > 0 && seen.map(p => rect(p, c.edge, c.edgeColor)), seen.map(p => rect(p, 0, c.color))),
    h('figcaption', { class: 'faint small' }, t('cross.note')));
}
