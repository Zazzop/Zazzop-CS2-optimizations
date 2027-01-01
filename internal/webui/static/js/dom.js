// Builds DOM nodes. Text from commands is untrusted, so there is only one way
// to put text on the page: as a text node.

const SVG = 'http://www.w3.org/2000/svg';

function add(el, children) {
  for (const c of children.flat(Infinity)) {
    if (c === null || c === undefined || c === false || c === '') continue;
    el.append(c instanceof Node ? c : document.createTextNode(String(c)));
  }
  return el;
}

function assign(el, props) {
  for (const [k, v] of Object.entries(props || {})) {
    if (v === null || v === undefined || v === false) continue;
    if (k.startsWith('on')) el.addEventListener(k.slice(2), v);
    else if (k === 'value' || k === 'checked' || k === 'disabled' || k === 'open' || k === 'indeterminate') el[k] = v;
    else el.setAttribute(k, v === true ? '' : String(v));
  }
  return el;
}

/** h('button', {class: 'btn', onclick: f}, 'Text', child) */
export function h(tag, props, ...children) {
  return add(assign(document.createElement(tag), props), children);
}

/** Like h, for SVG elements. */
export function s(tag, props, ...children) {
  return add(assign(document.createElementNS(SVG, tag), props), children);
}

export function icon(name, cls = '') {
  return s('svg', { class: ('icon ' + cls).trim(), 'aria-hidden': 'true', focusable: 'false' }, s('use', { href: 'icons.svg#' + name }));
}

export function replace(el, ...children) {
  el.replaceChildren();
  return add(el, children);
}

let ids = 0;
export const newId = prefix => `${prefix}-${++ids}`;

/** A link to a web page. Only https addresses become links. */
export function link(url, text) {
  if (!/^https:\/\//.test(String(url))) return document.createTextNode(text || String(url));
  let label = text;
  if (!label) {
    try {
      label = new URL(url).hostname.replace(/^www\./, '');
    } catch {
      label = url;
    }
  }
  return h('a', { href: url, target: '_blank', rel: 'noopener noreferrer', class: 'ext', title: url }, label, icon('external'));
}
