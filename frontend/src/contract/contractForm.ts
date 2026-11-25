import {computed, ref} from 'vue'
import type {Contract, ContractInput, ContractKind} from '@/api/gen/contract'
import type {Counterparty} from '@/api/gen/counterparty'
import type {Currency} from '@/api/gen/common'
import {contractService, counterpartyService, databaseService} from '@/api/rpc'
import type {PickerOption} from '@/components/PickerSelect.vue'
import {counterpartyCode, counterpartyOptions} from '@/counterparties/options'
import {useDialogs} from '@/dialogs/store'
import {useViolations} from '@/dialogs/violations'
import {type MessageParams, translate, useI18n} from '@/i18n'
import {useShell} from '@/shell/store'
import {apiDateText, dateTextToApi} from './dates'
import {enumLabel} from './labels'

export type ContractFieldName = 'counterparty' | 'kind' | 'currency' | 'date_start' | 'date_end'

// Соответствие поля нарушения (backend) полю формы
const FIELD_MAP: Record<string, ContractFieldName> = {
  counterparty_id: 'counterparty', kind_id: 'kind', currency_id: 'currency', date_start: 'date_start', date_end: 'date_end',
}

const refId = (r: {id: string} | undefined): string => (r && r.id !== '0' ? r.id : '')

// Состояние и отправка формы договора (создание, если edited не задан); без привязки к компоненту.
// Правила проверки живут на backend: форма отправляет значения и показывает нарушения.
export function useContractForm(edited: Contract | undefined) {
  const {language} = useI18n()
  const shell = useShell()
  const dialogs = useDialogs()
  const tr = (key: string, params?: MessageParams): string => translate(language.value, key, params)

  const current = ref<Contract | undefined>(edited)
  const counterpartyValue = ref(refId(edited?.counterparty))
  const kindValue = ref(edited?.kind?.id ?? '')
  const currencyValue = ref(edited?.currency?.id ?? '')
  const dateStartValue = ref(apiDateText(edited?.date_start ?? '0', shell.dateFormat.value))
  const dateEndValue = ref(apiDateText(edited?.date_end ?? '0', shell.dateFormat.value))
  const noteValue = ref(edited?.note ?? '')
  const busy = ref(false)

  const counterparties = ref<Counterparty[]>([])
  const currencies = ref<Currency[]>([])
  const kinds = ref<ContractKind[]>([])

  const {clear, editable, errors, generalError, violations} = useViolations(FIELD_MAP, () => language.value)
  const counterparty = editable(counterpartyValue, 'counterparty')
  const kind = editable(kindValue, 'kind')
  const currency = editable(currencyValue, 'currency')
  const dateStart = editable(dateStartValue, 'date_start')
  const dateEnd = editable(dateEndValue, 'date_end')
  const note = noteValue

  // Вид и валюта договора с операциями менять нельзя (правило backend; здесь только удобство)
  const locked = computed(() => !!current.value?.has_operations)
  // Состояние показывается только для чтения: новый договор - черновик
  const stateLabel = computed(() => (current.value?.state ? enumLabel('contract_state', current.value.state) : tr('contract_state.draft')))

  // Затравка записями договора: подписи видны до окончания загрузки справочников
  const seededCounterparty: PickerOption[] = edited?.counterparty && edited.counterparty.id !== '0'
    ? [{value: edited.counterparty.id, label: counterpartyCode(edited.counterparty.full_code, shell.codeSeparator.value), detail: edited.counterparty.name}]
    : []
  const seededCurrency: PickerOption[] = edited?.currency ? [{value: edited.currency.id, label: edited.currency.id, detail: edited.currency.name}] : []
  const merge = (list: PickerOption[], seeded: PickerOption[]): PickerOption[] => [...list, ...seeded.filter((s) => !list.some((o) => o.value === s.value))]

  const counterpartyChoices = computed(() => merge(counterpartyOptions(counterparties.value, shell.codeSeparator.value).map((o) => ({value: o.id, label: o.code, detail: o.name})), seededCounterparty))
  const currencyChoices = computed(() => merge(currencies.value.map((c) => ({value: c.id, label: c.id, detail: c.name})), seededCurrency))
  const kindChoices = computed(() => kinds.value.map((k) => ({id: k.id, label: enumLabel('contract_kind', k)})))

  async function guarded(task: () => Promise<void>): Promise<void> {
    try {
      await task()
    } catch (err) {
      dialogs.showError(err)
    }
  }
  const loadCounterparties = (): Promise<void> => guarded(async () => void (counterparties.value = (await counterpartyService.listCounterparties({})).counterparties))
  const loadCurrencies = (): Promise<void> => guarded(async () => void (currencies.value = (await databaseService.listDatabaseCurrencies({})).currencies))
  // У нового договора вид по умолчанию - первый из списка
  const loadKinds = (): Promise<void> => guarded(async () => {
    kinds.value = (await contractService.listContractKinds({})).kinds
    if (kindValue.value === '' && kinds.value[0]) kindValue.value = kinds.value[0].id
  })
  const loadAll = (): void => void Promise.all([loadCounterparties(), loadCurrencies(), loadKinds()])

  function buildInput(): ContractInput {
    return {
      counterparty_id: counterpartyValue.value || '0', kind_id: kindValue.value, currency_id: currencyValue.value,
      date_start: dateTextToApi(dateStartValue.value, shell.dateFormat.value), date_end: dateTextToApi(dateEndValue.value, shell.dateFormat.value), note: noteValue.value,
    }
  }

  // Сохраненный договор или undefined (нарушения показаны у полей либо показана ошибка); при нарушениях диалог остается открытым
  async function submit(): Promise<Contract | undefined> {
    if (busy.value) return undefined
    busy.value = true
    try {
      const input = buildInput()
      const result = current.value ? await contractService.updateContract({id: current.value.id, contract: input}) : await contractService.createContract(input)
      violations.value = result.violations
      if (result.violations.length > 0) return undefined
      return result.contract ?? current.value
    } catch (err) {
      dialogs.showError(err)
      return undefined
    } finally {
      busy.value = false
    }
  }

  return {
    current, counterparty, kind, currency, dateStart, dateEnd, note, locked, stateLabel, busy, errors, generalError, tr, clear,
    counterpartyChoices, currencyChoices, kindChoices, loadCounterparties, loadCurrencies, loadAll, buildInput, submit,
  }
}
