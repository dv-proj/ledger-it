import {computed, ref} from 'vue'
import type {Currency} from '@/api/gen/common'
import {databaseService, referenceService} from '@/api/rpc'
import {pickNewDatabasePath} from '@/api/shell'
import {DEFAULT_DATE_FORMAT, DEFAULT_DECIMAL_SEPARATOR, DEFAULT_TIME_FORMAT} from '@/format/presets'
import {type MessageParams, translate, useI18n} from '@/i18n'
import {useShell} from '@/shell/store'
import {useDialogs} from './store'
import {useViolations} from './violations'

export const DENOMS = [1, 10, 100, 1000, 10000, 100000, 1000000] as const
const DEFAULT_DENOM = 100

export type FieldName = 'title' | 'language' | 'code' | 'symbol' | 'name' | 'denom'
  | 'codeSeparator' | 'dateFormat' | 'timeFormat' | 'decimalSeparator'

// Соответствие поля нарушения (backend) полю формы
const FIELD_MAP: Record<string, FieldName> = {
  'title': 'title',
  'language': 'language',
  'currency.id': 'code',
  'currency.symbol': 'symbol',
  'currency.name': 'name',
  'currency.denom': 'denom',
  'code_separator': 'codeSeparator',
  'date_format': 'dateFormat',
  'time_format': 'timeFormat',
  'decimal_separator': 'decimalSeparator',
}

// Состояние, отправка и автозаполнение формы «Создать базу данных» (без привязки к компоненту)
export function useCreateDatabaseForm() {
  const {language: uiLanguage} = useI18n()
  const shell = useShell()
  const dialogs = useDialogs()

  const dbLanguage = ref(uiLanguage.value)
  const titleValue = ref('')
  const symbolValue = ref('')
  const nameValue = ref('')
  const denomValue = ref<number>(DEFAULT_DENOM)
  const codeSeparatorValue = ref(':')
  const dateFormatValue = ref(DEFAULT_DATE_FORMAT)
  const timeFormatValue = ref(DEFAULT_TIME_FORMAT)
  const decimalSeparatorValue = ref(DEFAULT_DECIMAL_SEPARATOR)
  const testData = ref(false)
  const codeValue = ref(translate(dbLanguage.value, 'dialog.create_db.default_currency').toUpperCase())
  const currencies = ref<Currency[]>([])
  const busy = ref(false)
  const {clear, editable, errors, generalError, violations} = useViolations(FIELD_MAP, () => dbLanguage.value)
  // Название правили вручную после последнего автозаполнения
  let nameEdited = false
  let loadSeq = 0

  const findCurrency = (code: string): Currency | undefined => currencies.value.find((c) => c.id === code)

  function fill(entry: Currency): void {
    symbolValue.value = entry.symbol
    nameValue.value = entry.name
    denomValue.value = entry.denom
    nameEdited = false
  }

  async function loadCurrencies(initial: boolean): Promise<void> {
    const seq = ++loadSeq
    try {
      const res = await referenceService.listCurrencies({language: dbLanguage.value})
      if (seq !== loadSeq) return
      currencies.value = res.currencies
      const entry = findCurrency(codeValue.value)
      if (!entry || nameEdited) return
      if (initial) fill(entry)
      else nameValue.value = entry.name
    } catch (err) {
      if (seq === loadSeq) dialogs.showError(err)
    }
  }

  // Смена языка перерисовывает тексты формы и перезагружает список валют
  const language = computed({
    get: () => dbLanguage.value,
    set(lang: string) {
      if (lang === dbLanguage.value) return
      dbLanguage.value = lang
      clear('language')
      void loadCurrencies(false)
    },
  })

  const code = computed({
    get: () => codeValue.value,
    set(value: string) {
      codeValue.value = value.toUpperCase()
      clear('code')
      const entry = findCurrency(codeValue.value)
      if (entry) fill(entry)
    },
  })

  const name = computed({
    get: () => nameValue.value,
    set(value: string) {
      nameValue.value = value
      nameEdited = true
      clear('name')
    },
  })

  const title = editable(titleValue, 'title')
  const symbol = editable(symbolValue, 'symbol')
  const denom = editable(denomValue, 'denom')
  const codeSeparator = editable(codeSeparatorValue, 'codeSeparator')
  const dateFormat = editable(dateFormatValue, 'dateFormat')
  const timeFormat = editable(timeFormatValue, 'timeFormat')
  const decimalSeparator = editable(decimalSeparatorValue, 'decimalSeparator')

  // true - БД создана и форму можно закрыть
  async function submit(): Promise<boolean> {
    if (busy.value) return false
    busy.value = true
    try {
      const request = {
        path: '',
        title: titleValue.value.trim(),
        language: dbLanguage.value,
        currency: {id: codeValue.value, symbol: symbolValue.value.trim(), name: nameValue.value.trim(), denom: denomValue.value},
        code_separator: codeSeparatorValue.value,
        test_data: testData.value,
        date_format: dateFormatValue.value,
        time_format: timeFormatValue.value,
        decimal_separator: decimalSeparatorValue.value,
      }
      const result = await databaseService.validateCreateDatabase(request)
      violations.value = result.violations
      if (result.violations.length > 0) return false
      const path = await pickNewDatabasePath()
      if (!path) return false
      // Нарушения могут появиться и при создании (например, параметры изменились на бэкенде)
      const created = await databaseService.createDatabase({...request, path})
      violations.value = created.violations
      if (created.violations.length > 0) return false
      if (!created.info) throw new Error('create database: empty result')
      await shell.applyCreated(created.info)
      return true
    } catch (err) {
      dialogs.showError(err)
      return false
    } finally {
      busy.value = false
    }
  }

  // Подпись на языке БД
  const tr = (key: string, params?: MessageParams): string => translate(dbLanguage.value, key, params)

  return {
    language, title, code, symbol, name, denom, testData,
    codeSeparator, dateFormat, timeFormat, decimalSeparator,
    currencies, busy, errors, generalError, tr,
    loadCurrencies: () => loadCurrencies(true),
    submit,
  }
}
