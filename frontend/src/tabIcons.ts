// Символы Unicode перед названиями вкладок и заголовками диалогов (id вкладки → символ).
const tabIcons: Record<string, string> = {
  accounts: '🗂',
  operations: '📒',
  commodities: '💱',
  counterparties: '👥',
  reports: '📊',
}

// Символ вкладки с пробелом для подстановки перед названием; пусто для неизвестного id.
export function iconPrefix(id: string | undefined): string {
  return id && tabIcons[id] ? tabIcons[id] + ' ' : ''
}
