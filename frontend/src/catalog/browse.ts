import {nextTick} from 'vue'
import {type PickKind, useDialogs} from '@/dialogs/store'

// Кнопка "..." у поля выбора: открывает окно справочника в режиме выбора; после закрытия окна варианты перечитываются
// (в окне могли создать или изменить записи) и, если запись выбрана, apply получает ее id; context - параметр окна выбора (см. PickRequest). Фокус на поле возвращает BaseDialog окна.
export function useBrowse() {
  const dialogs = useDialogs()
  return async function browse(kind: PickKind, reload: () => Promise<void> | void, apply: (id: string) => void, context?: string): Promise<void> {
    const id = await dialogs.pick(kind, context)
    await reload()
    // перечитанные данные доходят до дочерних компонентов (props) после перерисовки
    await nextTick()
    if (id !== null) apply(id)
  }
}
