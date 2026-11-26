import {computed, reactive, ref} from 'vue'
import type {Contract, ContractBatch, ContractBatchResult, ContractTerms} from '@/api/gen/contract'
import {useEnums} from '@/enums/store'
import {contractService} from '@/api/rpc'
import {useShell} from '@/shell/store'
import {useContractAccounts} from './accounts'
import {
  AMEND_FIELD_MAP, changedInput, changedTerms, contractTerms, termDisplay, termKeys, termLabelKey, type TermKey, type TermsDisplay, type TermsFormat,
  termsInput, type TermsText, termsText,
} from './amend'
import {enumLabel} from './labels'
import {contractMoney, useOperationCore} from './operationForm'
import {REMIND_PERIODS} from './remindRules'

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
 * Правила проверки живут на backend.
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

  const accounts = useContractAccounts()
  const seedTerms = (t: ContractTerms | undefined): void => {
    for (const a of [t?.deposit?.interest_account, t?.deposit?.payout_account, t?.work?.income_account, t?.loan?.interest_account, t?.loan?.payment_account]) accounts.seed(a)
  }
  seedTerms(current)

  const core = useOperationCore<TermKey>({
    batch,
    fieldMap: {...AMEND_FIELD_MAP, date_time: 'date_time'},
    fill: (b) => {
      seedTerms(b.amend?.new_terms)
      seedTerms(b.amend?.old_terms)
      Object.assign(values, termsText(b.amend?.new_terms ?? current, fmt()))
      newTerms.value = b.amend?.new_terms
      oldTerms.value = b.amend?.old_terms
    },
    save: (cur, date_time): Promise<ContractBatchResult> => {
      const amend = {date_time, note: core.note.value, terms: termsInput(kind, values, fmt())}
      return cur ? contractService.updateContractAmend({id: cur.id, amend}) : contractService.createContractAmend({contract_id: contract.id, amend})
    },
  })
  const {tr, clear, viewOnly} = core

  const display = (): TermsDisplay => ({
    ...fmt(), codeSeparator: shell.codeSeparator.value, yes: tr('contract.amend.yes'), no: tr('contract.amend.no'),
    repaymentLabel: (id) => enumLabel('contract_repayment_kind', {id, label: enums.contractRepaymentKindLabel(id)}),
    periodLabel: (id) => tr(`contract_remind_period.${id}`),
  })

  /** Меняет значение условия; правка снимает его ошибку. */
  function setValue<K extends TermKey>(key: K, value: TermsText[K]): void {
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
    const changed = new Set(changedInput(kind, termsInput(kind, values, fmt()), current))
    return keys.map((key) => ({key, label: tr(termLabelKey(kind, key, revolving)), shown: termDisplay(current, key, d), newText: '', changed: changed.has(key)}))
  })

  const repaymentChoices = computed(() => enums.contractRepaymentKinds.value.map((k) => ({id: k.id, label: enumLabel('contract_repayment_kind', k)})))
  const periodChoices = computed(() => REMIND_PERIODS.map((id) => ({id, label: tr(`contract_remind_period.${id}`)})))

  if (batch) core.load(batch)
  void accounts.load()
  if (!enums.loaded.value) void enums.load()

  return {...core, kind, values, rows, setValue, digits, currencyMark, accounts, repaymentChoices, periodChoices}
}
