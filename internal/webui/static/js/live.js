// Live values for the dashboard. The connection exists only while a visible
// screen shows them: a hidden window samples nothing.

const KEEP = 90;
export const samples = [];
const views = new Set();
let source = null;

function sync() {
  const wanted = views.size > 0 && document.visibilityState === 'visible';
  if (wanted && !source) {
    source = new EventSource('api/events?stream=live');
    source.addEventListener('live', e => {
      const sn = JSON.parse(e.data);
      const last = samples[samples.length - 1];
      if (last && last.time === sn.time) return;
      samples.push(sn);
      if (samples.length > KEEP) samples.shift();
      views.forEach(f => f(sn));
    });
  } else if (!wanted && source) {
    source.close();
    source = null;
  }
}

document.addEventListener('visibilitychange', sync);

/** Calls f with every new sample until signal ends. */
export function watch(f, signal) {
  views.add(f);
  if (samples.length) f(samples[samples.length - 1]);
  sync();
  signal.addEventListener('abort', () => {
    views.delete(f);
    sync();
  });
}

/** Why a value is missing: the note for the field, its part, or its source. */
export function reason(sn, field) {
  const notes = sn?.notes || {};
  return notes[field] || notes[field.split('.')[0]] || '';
}
