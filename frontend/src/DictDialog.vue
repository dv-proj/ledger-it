<script lang="ts" setup>
import {computed, onMounted, ref} from 'vue'
import {Commodity, Counterparty, dictionaryApi, errorText, RegeneratedAccount, Warehouse} from './api'
import {accounts, kinds} from './api/cache'
import {accountOptions} from './accountOptions'
import AccountPicker from './AccountPicker.vue'
import BaseDialog from './BaseDialog.vue'
import CounterpartyKindPicker from './CounterpartyKindPicker.vue'
import FlagField from './FlagField.vue'
import KindSelect from './KindSelect.vue'
import {t} from './i18n'

// Создание и изменение элемента справочника (единица учёта, склад, контрагент): Dictionary.Create* / Update*.
// item — изменяемый элемент (без него создаётся новый). При изменении отправляются только изменённые поля;
// пересчитанные автосчета из ответа передаются во вкладку (saved), она показывает их пользователю.
export type DictKind = 'commodity' | 'warehouse' | 'counterparty'
type Item = Commodity | Warehouse | Counterparty

const props = defineProps<{ kind: DictKind, item?: Item }>()
const emit = defineEmits<{ close: [], saved: [regenerated: RegeneratedAccount[], id: string] }>()

const it = props.item as (Commodity & Counterparty) | undefined
const code = ref(it?.code ?? '')
const name = ref(it?.name ?? '')
const itemKind = ref(it?.kind ?? (props.kind === 'commodity' ? 'currency' : ''))
const unit = ref(it?.unit ?? '')
const scale = ref(String(it?.scale ?? 2))
const expense = ref(it?.default_expense_account_id ?? '0')
const active = ref(it?.is_active ?? true)
const note = ref(it?.note ?? '')
const error = ref('')
const busy = ref(false)

onMounted(() => {
  if (props.kind === 'counterparty' && !itemKind.value) {
    // новому контрагенту предлагается первый вид списка
    kinds('counterparty_kinds').get().then(list => { if (!itemKind.value) itemKind.value = list[0]?.code ?? '' }).catch(e => error.value = errorText(e))
  }
  if (props.kind === 'commodity') accounts.get().catch(e => error.value = errorText(e))
})

const expenseAccounts = computed(() => accountOptions((accounts.data.value ?? []).filter(a => a.type === 'expense' || a.is_group)))
const kindTable = computed(() => props.kind === 'commodity' ? 'commodity_kinds' : 'counterparty_kinds')
const diff = <T,>(now: T, was: T | undefined): T | undefined => (now !== was ? now : undefined)

async function submit() {
  busy.value = true
  error.value = ''
  try {
    let regenerated: RegeneratedAccount[] = []
    let id = it?.id ?? '0'
    if (props.kind === 'commodity') {
      if (!it) {
        id = (await dictionaryApi.createCommodity({
          code: code.value, name: name.value, kind: itemKind.value, unit: unit.value, scale: Number(scale.value),
          default_expense_account_id: expense.value, note: note.value,
        })).id
      } else {
        regenerated = (await dictionaryApi.updateCommodity({
          id, code: diff(code.value, it.code), name: diff(name.value, it.name), kind: diff(itemKind.value, it.kind),
          unit: diff(unit.value, it.unit), scale: diff(Number(scale.value), it.scale),
          default_expense_account_id: diff(expense.value, it.default_expense_account_id),
          is_active: diff(active.value, it.is_active), note: diff(note.value, it.note),
        })).regenerated_accounts
      }
    } else if (props.kind === 'warehouse') {
      if (!it) {
        id = (await dictionaryApi.createWarehouse({code: code.value, name: name.value, note: note.value})).id
      } else {
        regenerated = (await dictionaryApi.updateWarehouse({
          id, code: diff(code.value, it.code), name: diff(name.value, it.name),
          is_active: diff(active.value, it.is_active), note: diff(note.value, it.note),
        })).regenerated_accounts
      }
    } else if (!it) {
      id = (await dictionaryApi.createCounterparty({code: code.value, name: name.value, kind: itemKind.value, note: note.value})).id
    } else {
      regenerated = (await dictionaryApi.updateCounterparty({
        id, code: diff(code.value, it.code), name: diff(name.value, it.name), kind: diff(itemKind.value, it.kind),
        is_active: diff(active.value, it.is_active), note: diff(note.value, it.note),
      })).regenerated_accounts
    }
    emit('saved', regenerated, id)
  } catch (e) {
    error.value = errorText(e)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <BaseDialog :name="'dict-' + kind" :icon="kind === 'commodity' ? 'commodities' : kind === 'warehouse' ? 'warehouses' : 'counterparties'"
              :title="t(`${kind}.${item ? 'edit' : 'create'}`)" :busy="busy" :error="error" @ok="submit" @cancel="emit('close')">
    <label for="d-code">{{ t('dict.code') }}</label>
    <input id="d-code" v-model="code" autocomplete="off"/>
    <label for="d-name">{{ t('dict.name') }}</label>
    <input id="d-name" v-model="name" autocomplete="off"/>
    <template v-if="kind !== 'warehouse'">
      <label for="d-kind">{{ t('dict.kind') }}</label>
      <CounterpartyKindPicker v-if="kind === 'counterparty'" id="d-kind" v-model="itemKind" @error="error = errorText($event)"/>
      <KindSelect v-else id="d-kind" v-model="itemKind" :table="kindTable" @error="error = errorText($event)"/>
    </template>
    <template v-if="kind === 'commodity'">
      <label for="d-unit">{{ t('commodity.unit') }}</label>
      <input id="d-unit" v-model="unit" autocomplete="off"/>
      <label for="d-scale">{{ t('commodity.scale') }}</label>
      <input id="d-scale" v-model="scale" inputmode="numeric" autocomplete="off"/>
      <label for="d-exp">{{ t('commodity.expenseAccount') }}</label>
      <AccountPicker id="d-exp" v-model="expense" :accounts="expenseAccounts" :none-label="t('picker.none')"/>
    </template>
    <template v-if="item">
      <span></span>
      <FlagField v-model="active" :label="t('dict.active')"/>
    </template>
    <label for="d-note">{{ t('dict.note') }}</label>
    <input id="d-note" v-model="note" autocomplete="off"/>
  </BaseDialog>
</template>
