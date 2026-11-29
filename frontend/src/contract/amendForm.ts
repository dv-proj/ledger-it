import {computed, reactive, ref} from 'vue'
import type {Contract, ContractBatch, ContractBatchResult, ContractTerms} from '@/api/gen/contract'
import {useEnums} from '@/enums/store'
import {contractService} from '@/api/rpc'
import {useDocReferences} from '@/docform/refs'
import {useShell} from '@/shell/store'
import {useContractAccounts} from './accounts'
import {
  AMEND_FIELD_MAP, changedInput, changedTerms, contractTerms, termDisplay, termKeys, termLabelKey, type TermKey, type TermsDisplay, type TermsFormat,
  termsInput, type TermsText, termsText, templateText, VENDOR_KIND,
} from './amend'
import {enumLabel} from './labels'
import {contractMoney, useOperationCore} from './operationForm'
import {REMIND_PERIODS} from './remindRules'
import {useVendorLines} from './vendorLines'

// Строка таблицы условий: подпись, значение для сравнения (текущее или прежнее), признак изменения
export interface AmendRow {
  key: TermKey
  label: string
  shown: string
  newText: string
  changed: boolean
}

/**
 * Форма «Изменения условий» договора: дата-время, примечание и новые значения условий своего вида (дата окончания и условия вида),
 * рядом с каждым - текущее значение договора, измененные подсвечиваются. Проведенная операция - только просмотр «прежнее -> новое».
 * У договора с поставщиком шаблон поставки правится таблицей строк (в таблице условий - его сводка). Правила проверки живут на backend.
 */
export function useAmendForm(contract: Contract, batch?: ContractBatch) {
  const shell = useShell()
  const enums = useEnums()
  const kind = contract.kind?.id ?? ''
  const {digits, mark: currencyMark} = contractMoney(contract)
  const fmt = (): TermsFormat => ({dateFormat: shell.dateFormat.value, decimalSeparator: shell.decimalSeparator.value, currency: contract.currency})

  const current = contractTerms(contract)
  const keys = termKeys(kind)
  // Новые значения: у новой операции - копия текущих условий договора
  const values = reactive<TermsText>(termsText(batch?.amend?.new_terms ?? current, fmt()))
  // Условия операции из API (для просмотра проведенной)
  const newTerms = ref<ContractTerms | undefined>(batch?.amend?.new_terms)
  const oldTerms = ref<ContractTerms | undefined>(batch?.amend?.old_terms)

  const isVendor = kind === VENDOR_KIND
  const accounts = useContractAccounts()
  // Склады и ТМЦ договора с поставщиком
  const refs = useDocReferences()
  const seedTerms = (t: ContractTerms | undefined): void => {
    for (const a of [t?.deposit?.interest_account, t?.deposit?.payout_account, t?.work?.income_account, t?.loan?.interest_account, t?.loan?.payment_account, t?.vendor?.expense_account]) {
      accounts.seed(a)
    }
    refs.seedLocation(t?.vendor?.location)
  }
  seedTerms(current)

  const core = useOperationCore<TermKey>({
    batch,
    fieldMap: {...AMEND_FIELD_MAP, date_time: 'date_time'},
    fill: (b) => {
      seedTerms(b.amend?.new_terms)
      seedTerms(b.amend?.old_terms)
      Object.assign(values, termsText(b.amend?.new_terms ?? current, fmt()))
      template.load((b.amend?.new_terms ?? current).vendor?.template ?? [])
      newTerms.value = b.amend?.new_terms
      oldTerms.value = b.amend?.old_terms
    },
    save: (cur, date_time): Promise<ContractBatchResult> => {
      const amend = {date_time, note: core.note.value, terms: termsInput(kind, values, fmt(), isVendor ? template.input() : [])}
      return cur ? contractService.updateContractAmend({id: cur.id, amend}) : contractService.createContractAmend({contract_id: contract.id, amend})
    },
  })
  const {tr, clear, viewOnly} = core

  // Шаблон поставки договора с поставщиком (у других видов пуст)
  const template = useVendorLines({
    items: refs, currency: () => contract.currency, prefix: 'vendor.template', violations: core.violations, tr, editable: () => isVendor && !viewOnly.value,
  })
  if (isVendor) template.load(current.vendor?.template ?? [])
  // Общие сообщения: нарушения без поля формы и не по строкам шаблона
  const generalError = computed(() => core.violations.value.filter((v) => !(v.field in AMEND_FIELD_MAP) && v.field !== 'date_time' && !template.owns(v)).map(template.text).join(' '))

  const display = (): TermsDisplay => ({
    ...fmt(), codeSeparator: shell.codeSeparator.value, yes: tr('contract.amend.yes'), no: tr('contract.amend.no'),
    repaymentLabel: (id) => enumLabel('contract_repayment_kind', {id, label: enums.contractRepaymentKindLabel(id)}),
    periodLabel: (id) => tr(`contract_remind_period.${id}`),
    templateLabel: (count, amount) => tr('contract.vendor.template_summary', {count: String(count), amount}),
  })
  // Сводка вводимого шаблона поставки (столбец нового значения)
  const templateNewText = computed(() => templateText(template.build(), display()))

  /** Меняет значение условия; правка снимает его ошибку. */
  function setValue<K extends keyof TermsText>(key: K, value: TermsText[K]): void {
    values[key] = value
    clear(key)
  }

  // Строки таблицы: у непроведенной - текущее значение договора и измененные относительно него; у проведенной - прежнее и новое из операции
  const revolving = !!contract.loan?.revolving
  const rows = computed<AmendRow[]>(() => {
    const d = display()
    if (viewOnly.value) {
      const changed = new Set(changedTerms(kind, newTerms.value, oldTerms.value))
      return keys.map((key) => ({
        key, label: tr(termLabelKey(kind, key, revolving)), shown: termDisplay(oldTerms.value, key, d), newText: termDisplay(newTerms.value, key, d), changed: changed.has(key),
      }))
    }
    const changed = new Set(changedInput(kind, termsInput(kind, values, fmt(), template.build()), current))
    return keys.map((key) => ({key, label: tr(termLabelKey(kind, key, revolving)), shown: termDisplay(current, key, d), newText: '', changed: changed.has(key)}))
  })

  const repaymentChoices = computed(() => enums.contractRepaymentKinds.value.map((k) => ({id: k.id, label: enumLabel('contract_repayment_kind', k)})))
  const periodChoices = computed(() => REMIND_PERIODS.map((id) => ({id, label: tr(`contract_remind_period.${id}`)})))

  // Счета условий: у договора с поставщиком - в валюте договора
  const accountChoices = computed(() => (isVendor ? accounts.choicesIn(contract.currency?.id ?? '') : accounts.choices.value))

  if (batch) core.load(batch)
  void accounts.load()
  if (isVendor) void Promise.all([refs.loadLocations(), refs.loadItems()])
  if (!enums.loaded.value) void enums.load()

  return {
    ...core, generalError, kind, isVendor, values, rows, setValue, digits, currencyMark, accounts, accountChoices, repaymentChoices, periodChoices, refs, template, templateNewText,
  }
}
