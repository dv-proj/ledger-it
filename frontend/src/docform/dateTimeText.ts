import {computed, ref} from 'vue'
import {parseStamp} from '@/format/datetime'
import {useI18n} from '@/i18n'
import {bound} from '@/rates/filter'
import {useShell} from '@/shell/store'

// Дата и время в форме документа одним текстом «дата[ время]» (поле DateTimeField); в запрос уходит 14-значная метка UTC.
// Пустой текст - «сейчас» ("0", момент подставляет backend); нечитаемый текст не отправляется (stamp = undefined).
export function useDateTimeText() {
  const shell = useShell()
  const {t} = useI18n()
  const text = ref('')

  const stamp = computed(() => bound(text.value, shell.dateFormat.value, false, shell.timeFormat.value))
  const valid = computed(() => stamp.value !== undefined)
  const hint = computed(() => t('rates.filter.datetime_invalid', {format: `${shell.dateFormat.value} ${shell.timeFormat.value}`}))

  // Заполняет текст моментом из метки; пустая или нулевая метка - текущий момент
  function set(value: string | undefined): void {
    const moment = parseStamp(value ?? '') ?? new Date()
    text.value = `${shell.formatDate(moment)} ${shell.formatTime(moment)}`.trim()
  }

  return {text, stamp, valid, hint, set}
}
