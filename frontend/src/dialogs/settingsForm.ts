import {computed, ref} from 'vue'
import type {Currency} from '@/api/gen/common'
import {databaseService, referenceService} from '@/api/rpc'
import {type MessageParams, translate, useI18n} from '@/i18n'
import {useShell} from '@/shell/store'
import {useDialogs} from './store'
import {useViolations} from './violations'

export type SettingsFieldName = 'title' | 'language' | 'defaultCurrency'
  | 'codeSeparator' | 'dateFormat' | 'timeFormat' | 'decimalSeparator'

// Соответствие поля нарушения (backend) полю формы
const FIELD_MAP: Record<string, SettingsFieldName> = {
  'title': 'title',
  'language': 'language',
  'default_currency_id': 'defaultCurrency',
  'code_separator': 'codeSeparator',
  'date_format': 'dateFormat',
  'time_format': 'timeFormat',
  'decimal_separator': 'decimalSeparator',
}

// Состояние, загрузка и сохранение формы «Параметры базы данных» (без привязки к компоненту)
export function useSettingsForm() {
  const {language: uiLanguage} = useI18n()
  const shell = useShell()
  const dialogs = useDialogs()

  const titleValue = ref('')
  const languageValue = ref('')
  const defaultCurrencyValue = ref('')
  const codeSeparatorValue = ref('')
  const dateFormatValue = ref('')
  const timeFormatValue = ref('')
  const decimalSeparatorValue = ref('')
  const createdAtStamp = ref('')
  const currencies = ref<Currency[]>([])
  const loaded = ref(false)
  const busy = ref(false)
  let loadSeq = 0

  // Подписи и сообщения - на языке интерфейса
  const {clear, editable, errors, generalError, violations} = useViolations(FIELD_MAP, () => uiLanguage.value)
  const tr = (key: string, params?: MessageParams): string => translate(uiLanguage.value, key, params)

  // Список валют на языке БД; ошибка загрузки не мешает вводу кода вручную
  async function loadCurrencies(): Promise<void> {
    const seq = ++loadSeq
    try {
      const res = await referenceService.listCurrencies({language: languageValue.value})
      if (seq === loadSeq) currencies.value = res.currencies
    } catch (err) {
      if (seq === loadSeq) dialogs.showError(err)
    }
  }

  // true - настройки загружены; иначе показана ошибка и форму нужно закрыть
  async function load(): Promise<boolean> {
    try {
      const s = await databaseService.getSettings({})
      titleValue.value = s.title
      languageValue.value = s.language
      defaultCurrencyValue.value = s.default_currency_id
      codeSeparatorValue.value = s.code_separator
      dateFormatValue.value = s.date_format
      timeFormatValue.value = s.time_format
      decimalSeparatorValue.value = s.decimal_separator
      createdAtStamp.value = s.created_at
    } catch (err) {
      dialogs.showError(err)
      return false
    }
    loaded.value = true
    await loadCurrencies()
    return true
  }

  // Смена языка БД перезагружает список валют
  const language = computed({
    get: () => languageValue.value,
    set(lang: string) {
      if (lang === languageValue.value) return
      languageValue.value = lang
      clear('language')
      void loadCurrencies()
    },
  })

  const title = editable(titleValue, 'title')
  const defaultCurrency = editable(defaultCurrencyValue, 'defaultCurrency', (v) => v.toUpperCase())
  const codeSeparator = editable(codeSeparatorValue, 'codeSeparator')
  const dateFormat = editable(dateFormatValue, 'dateFormat')
  const timeFormat = editable(timeFormatValue, 'timeFormat')
  const decimalSeparator = editable(decimalSeparatorValue, 'decimalSeparator')

  // Дата создания только для чтения, в сохранённых форматах БД
  const createdAt = computed(() => shell.formatDateTime(createdAtStamp.value))

  // true - настройки сохранены и форму можно закрыть
  async function submit(): Promise<boolean> {
    if (busy.value || !loaded.value) return false
    busy.value = true
    try {
      const result = await databaseService.updateSettings({
        title: titleValue.value.trim(),
        default_currency_id: defaultCurrencyValue.value,
        language: languageValue.value,
        code_separator: codeSeparatorValue.value,
        date_format: dateFormatValue.value,
        time_format: timeFormatValue.value,
        decimal_separator: decimalSeparatorValue.value,
      })
      violations.value = result.violations
      if (result.violations.length > 0) return false
      await shell.refreshSettings()
      return true
    } catch (err) {
      dialogs.showError(err)
      return false
    } finally {
      busy.value = false
    }
  }

  return {
    title, language, defaultCurrency, codeSeparator, dateFormat, timeFormat, decimalSeparator,
    createdAt, currencies, loaded, busy, errors, generalError, tr, load, loadCurrencies, submit,
  }
}
