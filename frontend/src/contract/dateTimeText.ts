import {computed, ref} from 'vue'
import {formatDate, formatTime, parseStamp} from '@/format/datetime'
import {translate, useI18n} from '@/i18n'
import {bound, isBoundValid} from '@/rates/filter'
import {useShell} from '@/shell/store'

// Поле даты и времени операции договора одним текстом (DateTimeField): разбор - общий с фильтрами списков (rates/filter.ts).
// Пустой текст - текущий момент на стороне backend ("0"); нечитаемый - invalid, сохранение блокируется
export function useDateTimeText(initialStamp?: string) {
  const shell = useShell()
  const {language} = useI18n()
  const text = ref('')

  const format = computed(() => `${shell.dateFormat.value} ${shell.timeFormat.value}`)
  const invalid = computed(() => !isBoundValid(text.value, shell.dateFormat.value, shell.timeFormat.value))
  const hint = computed(() => translate(language.value, 'rates.filter.datetime_invalid', {format: format.value}))

  // Заполняет текст заданным моментом (локальное время)
  function loadMoment(moment: Date): void {
    text.value = `${formatDate(moment, shell.dateFormat.value)} ${formatTime(moment, shell.timeFormat.value)}`.trim()
  }
  // Заполняет текст моментом операции (stamp UTC YYYYMMDDhhmmss) или текущим моментом
  function load(stamp?: string): void {
    loadMoment(parseStamp(stamp ?? '') ?? new Date())
  }

  /** Значение для API: YYYYMMDDhhmmss UTC, "0" для пустого текста; undefined - текст нечитаем. */
  const stamp = (): string | undefined => bound(text.value, shell.dateFormat.value, false, shell.timeFormat.value)

  load(initialStamp)
  return {text, invalid, hint, load, loadMoment, stamp}
}
