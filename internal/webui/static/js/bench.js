// What several screens need to know about benchmark sessions.
import { t } from './i18n.js';
import { dateTime } from './format.js';

export const newestFirst = list => [...(Array.isArray(list) ? list : [])].filter(b => b?.metrics).sort((a, b) => new Date(b.started) - new Date(a.started));

export const sessionName = b => `${b.label || t('bench.nolabel')}, ${dateTime(b.started)}`;

const bound = { 'CPU-bound': 'bench.bound.cpu', 'GPU-bound': 'bench.bound.gpu', 'frame-capped': 'bench.bound.cap', mixed: 'bench.bound.mixed' };
export const bottleneck = word => (bound[word] ? t(bound[word]) : word);
