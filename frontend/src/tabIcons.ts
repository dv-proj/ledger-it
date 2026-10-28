import icons from '../../internal/desktop/tab_icons.json'

// Символы Unicode вкладок и пунктов меню (id вкладки → символ); единственный источник — internal/desktop/tab_icons.json,
// его же встраивает Go-код меню.
const tabIcons: Record<string, string> = icons

// Символ вкладки с пробелом для подстановки перед названием; пусто для неизвестного id.
export function iconPrefix(id: string | undefined): string {
  const key = id && !tabIcons[id] ? id.split('-')[0] : id
  return key && tabIcons[key] ? tabIcons[key] + ' ' : ''
}
