import {ref} from 'vue'

// Состояние сворачивания групп дерева счетов: живёт на уровне модуля, поэтому переживает
// размонтирование вкладки (до перезапуска приложения, на диск не сохраняется).
export const collapsedIds = ref(new Set<string>())
const seen = new Set<string>()

interface TreeItem {
  id: string
  depth: number
  isGroup: boolean
}

// Новые (ещё не виденные) группы получают правило по умолчанию: свёрнута, если среди потомков нет групп.
// Уже известные узлы не трогаем — выбор пользователя главнее. items — в порядке обхода дерева.
export function applyTreeDefaults(items: TreeItem[]) {
  const next = new Set(collapsedIds.value)
  items.forEach((it, i) => {
    if (seen.has(it.id)) return
    seen.add(it.id)
    if (!it.isGroup) return
    let hasSubgroup = false
    for (let k = i + 1; k < items.length && items[k].depth > it.depth; k++) {
      if (items[k].isGroup) {
        hasSubgroup = true
        break
      }
    }
    if (!hasSubgroup) next.add(it.id)
  })
  collapsedIds.value = next
}
