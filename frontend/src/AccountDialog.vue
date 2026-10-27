<script lang="ts" setup>
import {computed, onMounted, ref, watch} from 'vue'
import {Account, accountApi, errorText, KindItem} from './api'
import {accounts, commodities, counterparties, kinds, warehouses} from './api/cache'
import {accountOptions} from './accountOptions'
import AccountPicker from './AccountPicker.vue'
import BaseDialog from './BaseDialog.vue'
import DateField from './DateField.vue'
import FlagField from './FlagField.vue'
import KindSelect from './KindSelect.vue'
import ListPicker, {ListOption} from './ListPicker.vue'
import {t} from './i18n'

// Создание и изменение счёта (Account.Create / Account.Update). account — изменяемый счёт (без него создаётся
// новый в группе parentId). Показываются только поля, применимые к виду счёта; значения проверяет API.
// При изменении отправляются только изменённые поля (API запрещает менять тип, роль и единицу при наличии проводок).
const props = defineProps<{ account?: Account, parentId?: string }>()
const emit = defineEmits<{ close: [], saved: [] }>()

const a = props.account
const parent = ref(a?.parent_id ?? props.parentId ?? '0')
const code = ref(a?.code ?? '')
const name = ref(a?.name ?? '')
const type = ref(a?.type ?? 'asset')
const role = ref(a?.role ?? 'cash')
const isGroup = ref(a?.is_group ?? false)
const commodity = ref(a?.commodity_id ?? '0')
const counterparty = ref(a?.counterparty_id ?? '0')
const warehouse = ref(a?.warehouse_id ?? '0')
const purposeKind = ref(a?.purpose_kind ?? '')
const purposeId = ref(a?.purpose_id ?? '0')
const openedOn = ref(a?.opened_on ?? 0)
const note = ref(a?.note ?? '')
const error = ref('')
const busy = ref(false)

onMounted(async () => {
  try {
    await Promise.all([accounts.get(), commodities.get(), counterparties.get(), warehouses.get(), kinds('account_purpose_kinds').get()])
  } catch (e) {
    error.value = errorText(e)
  }
})

// Группы для выбора родителя; при изменении — без самого счёта и его поддерева.
const groups = computed(() => {
  const all = accounts.data.value ?? []
  if (!a) return accountOptions(all.filter(x => x.is_group), true)
  const res: typeof all = []
  let skipBelow = Infinity
  for (const x of all) {
    if (x.depth > skipBelow) continue
    skipBelow = Infinity
    if (x.id === a.id) {
      skipBelow = x.depth
      continue
    }
    res.push(x)
  }
  return accountOptions(res.filter(x => x.is_group), true)
})

const roleFilter = (k: KindItem) => (k.code === 'group') === isGroup.value && (!k.extra?.type || k.extra.type === type.value)

// Смена типа или признака группы подбирает роль по умолчанию.
watch([type, isGroup], () => {
  const first = (kinds('account_roles').data.value ?? []).find(roleFilter)
  if (first && !roleFilter({code: role.value, name: '', sort_order: 0, extra: kinds('account_roles').data.value?.find(k => k.code === role.value)?.extra ?? {}})) {
    role.value = first.code
  }
})

const commodityOptions = computed((): ListOption[] => (commodities.data.value ?? []).map(c => ({value: c.id, code: c.code, title: c.name})))
const counterpartyOptions = computed((): ListOption[] => (counterparties.data.value ?? []).map(c => ({value: c.id, code: c.code, title: c.name})))
const warehouseOptions = computed((): ListOption[] => (warehouses.data.value ?? []).map(c => ({value: c.id, code: c.code, title: c.name})))

// Объекты назначения группы — по таблице вида назначения (extra.ref_table).
const purposeOptions = computed((): ListOption[] => {
  const table = kinds('account_purpose_kinds').data.value?.find(k => k.code === purposeKind.value)?.extra?.ref_table
  return table === 'warehouses' ? warehouseOptions.value : table === 'counterparties' ? counterpartyOptions.value : []
})

const needsCounterparty = computed(() => role.value === 'receivable' || role.value === 'payable')
const needsWarehouse = computed(() => role.value === 'inventory')

async function submit() {
  busy.value = true
  error.value = ''
  try {
    if (!a) {
      await accountApi.create({
        parent_id: parent.value, code: code.value, name: name.value, type: type.value, role: role.value,
        is_group: isGroup.value, commodity_id: isGroup.value ? '0' : commodity.value,
        counterparty_id: counterparty.value, warehouse_id: warehouse.value,
        purpose_kind: isGroup.value ? purposeKind.value : '', purpose_id: isGroup.value ? purposeId.value : '0',
        opened_on: openedOn.value, note: note.value,
      })
    } else {
      const purposeChanged = purposeKind.value !== a.purpose_kind || purposeId.value !== a.purpose_id
      await accountApi.update({
        id: a.id,
        code: code.value !== a.code ? code.value : undefined,
        name: name.value !== a.name ? name.value : undefined,
        note: note.value !== a.note ? note.value : undefined,
        purpose_kind: purposeChanged ? purposeKind.value : undefined,
        purpose_id: purposeChanged ? purposeId.value : undefined,
        type: type.value !== a.type ? type.value : undefined,
        role: role.value !== a.role ? role.value : undefined,
        commodity_id: !a.is_group && commodity.value !== a.commodity_id ? commodity.value : undefined,
      })
      if (parent.value !== a.parent_id) await accountApi.move({id: a.id, new_parent_id: parent.value})
    }
    emit('saved')
  } catch (e) {
    error.value = errorText(e)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <BaseDialog name="account" icon="accounts" :title="t(account ? 'account.edit' : 'account.create')" :busy="busy"
              :error="error" @ok="submit" @cancel="emit('close')">
    <label for="acc-parent">{{ t('account.parent') }}</label>
    <AccountPicker id="acc-parent" v-model="parent" :accounts="groups" top-level-id="0"/>
    <label for="acc-code">{{ t('account.code') }}</label>
    <input id="acc-code" v-model="code" autocomplete="off"/>
    <label for="acc-name">{{ t('account.name') }}</label>
    <input id="acc-name" v-model="name" autocomplete="off"/>
    <label for="acc-type">{{ t('account.type') }}</label>
    <KindSelect id="acc-type" v-model="type" table="account_types" @error="error = errorText($event)"/>
    <template v-if="!account">
      <span></span>
      <FlagField v-model="isGroup" :label="t('account.isGroup')"/>
    </template>
    <label for="acc-role">{{ t('account.role') }}</label>
    <KindSelect id="acc-role" v-model="role" table="account_roles" :filter="roleFilter" @error="error = errorText($event)"/>
    <template v-if="!isGroup">
      <label for="acc-commodity">{{ t('account.commodity') }}</label>
      <ListPicker id="acc-commodity" v-model="commodity" :options="commodityOptions" empty-value="0"
                  :placeholder="t('account.chooseCommodity')"/>
    </template>
    <template v-if="needsCounterparty">
      <label for="acc-cp">{{ t('account.counterparty') }}</label>
      <ListPicker id="acc-cp" v-model="counterparty" :options="counterpartyOptions" empty-value="0"
                  :placeholder="t('picker.none')"/>
    </template>
    <template v-if="needsWarehouse">
      <label for="acc-wh">{{ t('account.warehouse') }}</label>
      <ListPicker id="acc-wh" v-model="warehouse" :options="warehouseOptions" empty-value="0"
                  :placeholder="t('picker.none')"/>
    </template>
    <template v-if="isGroup">
      <label for="acc-pk">{{ t('account.purposeKind') }}</label>
      <KindSelect id="acc-pk" v-model="purposeKind" table="account_purpose_kinds" :empty-label="t('picker.none')"
                  @error="error = errorText($event)"/>
      <template v-if="purposeKind">
        <label for="acc-pid">{{ t('account.purposeObject') }}</label>
        <ListPicker id="acc-pid" v-model="purposeId" :options="purposeOptions" empty-value="0"
                    :placeholder="t('picker.none')"/>
      </template>
    </template>
    <template v-if="!account">
      <label for="acc-opened">{{ t('account.openedOn') }}</label>
      <DateField id="acc-opened" v-model="openedOn"/>
    </template>
    <label for="acc-note">{{ t('account.note') }}</label>
    <input id="acc-note" v-model="note" autocomplete="off"/>
  </BaseDialog>
</template>
