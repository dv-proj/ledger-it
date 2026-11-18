import {computed} from 'vue'

// Режим выбора окна справочника: окно открыто, чтобы выбрать запись (создание, изменение и удаление работают как обычно).
// Enter и двойной щелчок по строке выбирают ее и закрывают окно, иначе открывают редактор; кнопка «Выбрать» делает то же для выбранной строки.
export function usePick(isPick: () => boolean | undefined, selectedId: () => string, emitPick: (id: string) => void, edit: () => void) {
  const picking = computed(() => !!isPick())

  function chooseSelected(): void {
    const id = selectedId()
    if (id) emitPick(id)
  }

  function activate(): void {
    if (picking.value) chooseSelected()
    else edit()
  }

  return {picking, chooseSelected, activate}
}
