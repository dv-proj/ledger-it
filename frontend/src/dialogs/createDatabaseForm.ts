import {computed, ref, type WritableComputedRef} from 'vue'
import type {Currency, Violation} from '@/api/gen/ledger'
import {databaseService, referenceService} from '@/api/rpc'
import {pickNewDatabasePath} from '@/api/shell'
import {translate, useI18n} from '@/i18n'
import {useShell} from '@/shell/store'
import {useDialogs} from './store'

export const DENOMS = [1, 10, 100, 1000, 10000, 100000, 1000000] as const
const DEFAULT_DENOM = 100

export type FieldName = 'title' | 'language' | 'code' | 'symbol' | 'name' | 'denom' | 'separator'
export type FieldErrors = Partial<Record<FieldName, string>>

// Соответствие поля нарушения (backend) полю формы
const FIELD_MAP: Record<string, FieldName> = {
  'title': 'title',
  'language': 'language',
  'currency.id': 'code',
  'currency.symbol': 'symbol',
  'currency.name': 'name',
  'currency.denom': 'denom',
  'separator': 'separator',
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
  const separatorValue = ref(':')
  const testData = ref(false)
  const codeValue = ref(translate(dbLanguage.value, 'dialog.create_db.default_currency').toUpperCase())
  const currencies = ref<Currency[]>([])
  const busy = ref(false)
  // Нарушения, полученные от backend; локализуются при выводе
  const violations = ref<Violation[]>([])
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

  const fieldOf = (v: Violation): FieldName | undefined => FIELD_MAP[v.field]

  // Правка поля снимает его ошибки
  function clear(field: FieldName): void {
    violations.value = violations.value.filter((v) => fieldOf(v) !== field)
  }

  // Поле ввода, сбрасывающее свои ошибки при правке
  function editable<T>(source: { value: T }, field: FieldName, prepare: (v: T) => T = (v) => v): WritableComputedRef<T> {
    return computed({
      get: () => source.value,
      set(value: T) {
        source.value = prepare(value)
        clear(field)
      },
    })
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
  const separator = editable(separatorValue, 'separator')

  const text = (v: Violation): string => {
    const res = translate(dbLanguage.value, v.key, v.params)
    return res === v.key ? v.message : res
  }

  // Ошибки полей на языке БД
  const errors = computed<FieldErrors>(() => {
    const e: FieldErrors = {}
    for (const v of violations.value) {
      const f = fieldOf(v)
      if (f && !e[f]) e[f] = text(v)
    }
    return e
  })

  // Нарушения неизвестных полей
  const generalError = computed(() =>
    violations.value.filter((v) => !fieldOf(v)).map(text).join(' '))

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
        separator: separatorValue.value,
        test_data: testData.value,
      }
      const result = await databaseService.validateCreateDatabase(request)
      violations.value = result.violations
      if (result.violations.length > 0) return false
      const path = await pickNewDatabasePath()
      if (!path) return false
      const info = await databaseService.createDatabase({...request, path})
      await shell.applyCreated(info)
      return true
    } catch (err) {
      dialogs.showError(err)
      return false
    } finally {
      busy.value = false
    }
  }

  // Подпись на языке БД
  const tr = (key: string): string => translate(dbLanguage.value, key)

  return {
    language, title, code, symbol, name, denom, separator, testData,
    currencies, busy, errors, generalError, tr,
    loadCurrencies: () => loadCurrencies(true),
    submit,
  }
}
