import {type Ref, watch} from 'vue'

/**
 * Таблица документа всегда заканчивается пустой строкой: когда пользователь вводит данные в последнюю строку, добавляется новая пустая.
 * Пустая последняя строка не отправляется и не проверяется (это делает форма). В режиме просмотра ничего не добавляется.
 */
export function useTrailingEmptyLine<T>(lines: Ref<T[]>, opts: {isEmpty: (l: T) => boolean; create: () => T; enabled: () => boolean}): void {
  const ensure = (): void => {
    if (!opts.enabled()) return
    const last = lines.value[lines.value.length - 1]
    if (last === undefined || !opts.isEmpty(last)) lines.value.push(opts.create())
  }
  watch(lines, ensure, {deep: true, flush: 'sync'})
  ensure()
}
