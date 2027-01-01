// Interface texts. Output of commands stays English.

const tables = {};
let lang = 'en';

export const languages = [['en', 'English'], ['tr', 'Türkçe']];

export async function loadStrings(preferred) {
  const wanted = preferred || (navigator.language || 'en').slice(0, 2).toLowerCase();
  lang = languages.some(l => l[0] === wanted) ? wanted : 'en';
  for (const l of new Set(['en', lang])) {
    if (!tables[l]) tables[l] = await (await fetch(`strings/${l}.json`)).json();
  }
  document.documentElement.lang = lang;
}

export const language = () => lang;

/** The text for a key; {name} is replaced by vars.name. */
export function t(key, vars) {
  let text = tables[lang]?.[key] ?? tables.en?.[key];
  if (text === undefined) {
    console.error('missing text: ' + key);
    return key;
  }
  if (vars) text = text.replace(/\{(\w+)\}/g, (m, k) => (k in vars ? String(vars[k]) : m));
  return text;
}
