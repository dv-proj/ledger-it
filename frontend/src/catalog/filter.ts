/** Строка подходит под текст фильтра: подстрока одного из полей без учета регистра; пустой текст - любая. */
export function textMatches(text: string, ...fields: (string | undefined)[]): boolean {
  const q = text.trim().toLowerCase()
  if (!q) return true
  return fields.some((v) => (v ?? '').toLowerCase().includes(q))
}
