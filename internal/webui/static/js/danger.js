// Changes that rollback cannot bring back, and strong ones that need a second
// look. The change dialog asks for an extra confirmation.
import { t } from './i18n.js';

const any = (args, ...flags) => args.some(a => flags.some(f => a === f || a.startsWith(f + '=')));

/** Text about what is lost for good, or null. */
export function lost(path, args) {
  switch (path) {
    case 'windows debloat': return t('danger.debloat');
    case 'windows cleanup': return t('danger.cleanup');
    case 'windows devices': return any(args, '--remove') ? t('danger.devices') : null;
    case 'windows repair': return any(args, '--sfc', '--dism-restore') ? t('danger.repair') : null;
    case 'network reset': return any(args, '--winsock', '--ip') ? t('danger.stack') : null;
    case 'gpu shadercache': return any(args, '--clear') ? t('danger.shaders') : null;
    default: return null;
  }
}

/** Text about a strong change that can be undone, or null. */
export function strong(path, args) {
  const text = args.join(' ');
  if (path === 'windows profile apply' && /--profile[= ]aggressive/.test(text)) return t('strong.aggressive');
  if (path.startsWith('optimize') && any(args, '--allow-experimental')) return t('strong.experimental');
  if (path === 'system processes' && any(args, '--persist')) return t('strong.experimental');
  if (path === 'network blocker block') return t('strong.blocker');
  return null;
}
