<script lang="ts" setup>
import {computed, onMounted, ref} from 'vue'
import {AccountTemplate, errorText, SettingItem, settingsApi} from './api'
import {commodities, counterparties, warehouses} from './api/cache'
import BaseDialog from './BaseDialog.vue'
import FlagField from './FlagField.vue'
import ListPicker, {ListOption} from './ListPicker.vue'
import {t} from './i18n'

// Настройки (Settings.List / Set) и шаблоны кодов и наименований автосчетов (ListAccountTemplates /
// SetAccountTemplates / PreviewAccountCode). Меняются и отправляются только изменённые значения; проверки — на API.
// Существующие счета при смене шаблонов не меняются — это правило API, здесь оно только поясняется.
const emit = defineEmits<{ close: [] }>()

interface Row {
  item: SettingItem
  value: string
}

interface Tpl {
  orig: AccountTemplate
  groupCode: string
  groupName: string
  itemCode: string
  itemName: string
}

const rows = ref<Row[]>([])
const tpls = ref<Tpl[]>([])
const error = ref('')
const busy = ref(false)
const info = ref('')

// Предпросмотр шаблонов: вид, объект и единица учёта.
const pvKind = ref('')
const pvObject = ref('0')
const pvCommodity = ref('0')
const pvResult = ref<{ group: string, item: string } | null>(null)

onMounted(async () => {
  try {
    await Promise.all([commodities.get(), warehouses.get(), counterparties.get()])
    rows.value = (await settingsApi.list()).items.map(item => ({item, value: item.value}))
    tpls.value = (await settingsApi.listAccountTemplates()).items.map(orig => ({
      orig, groupCode: orig.group_code_template, groupName: orig.group_name_template,
      itemCode: orig.item_code_template, itemName: orig.item_name_template,
    }))
    pvKind.value = tpls.value[0]?.orig.purpose_kind ?? ''
  } catch (e) {
    error.value = errorText(e)
  }
})

const toOptions = (list: { id: string, code: string, name: string }[]): ListOption[] => list.map(c => ({value: c.id, code: c.code, title: c.name}))
const commodityOptions = computed(() => toOptions(commodities.data.value ?? []))
const objectOptions = computed(() => {
  const table = tpls.value.find(x => x.orig.purpose_kind === pvKind.value)?.orig.ref_table
  return toOptions((table === 'warehouses' ? warehouses.data.value : counterparties.data.value) ?? [])
})

const commodityCode = (id: string) => commodities.data.value?.find(c => c.id === id)?.code ?? id
const boolValue = (r: Row) => r.value === 'true' || r.value === '1'

async function preview() {
  error.value = ''
  try {
    const r = await settingsApi.previewAccountCode({purpose_kind: pvKind.value, purpose_id: pvObject.value, commodity_id: pvCommodity.value})
    pvResult.value = {
      group: r.group_code ? `${r.group_code} — ${r.group_name}` : t('settings.noGroup'),
      item: `${r.item_code} — ${r.item_name}`,
    }
  } catch (e) {
    error.value = errorText(e)
  }
}

async function submit() {
  busy.value = true
  error.value = ''
  info.value = ''
  try {
    for (const r of rows.value) {
      if (!r.item.is_readonly && r.value !== r.item.value) await settingsApi.set({key: r.item.key, value: r.value})
    }
    for (const x of tpls.value) {
      const o = x.orig
      const clear = o.group_code_template !== '' && x.groupCode === '' && x.groupName === ''
      const changed = (now: string, was: string) => (now !== was ? now : undefined)
      const req = {
        purpose_kind: o.purpose_kind, clear_group_templates: clear,
        group_code_template: clear ? undefined : changed(x.groupCode, o.group_code_template),
        group_name_template: clear ? undefined : changed(x.groupName, o.group_name_template),
        item_code_template: changed(x.itemCode, o.item_code_template),
        item_name_template: changed(x.itemName, o.item_name_template),
      }
      if (clear || req.group_code_template !== undefined || req.group_name_template !== undefined ||
          req.item_code_template !== undefined || req.item_name_template !== undefined) {
        await settingsApi.setAccountTemplates(req)
      }
    }
    emit('close')
  } catch (e) {
    error.value = errorText(e)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <BaseDialog name="settings" wide :title="t('settings.title')" :busy="busy" :error="error" @ok="submit" @cancel="emit('close')">
    <h3 class="section">{{ t('settings.general') }}</h3>
    <template v-for="r in rows" :key="r.item.key">
      <label :for="'set-' + r.item.key">{{ r.item.name }}</label>
      <span v-if="r.item.is_readonly">{{ r.item.value_type === 'ref_commodity' ? commodityCode(r.value) : r.value }}</span>
      <FlagField v-else-if="r.item.value_type === 'bool'" :id="'set-' + r.item.key" :model-value="boolValue(r)"
                 @update:model-value="r.value = $event ? 'true' : 'false'"/>
      <input v-else :id="'set-' + r.item.key" v-model="r.value" autocomplete="off"/>
    </template>

    <h3 class="section">{{ t('settings.templates') }}</h3>
    <p class="hint">{{ t('settings.templatesHint') }}</p>
    <template v-for="x in tpls" :key="x.orig.purpose_kind">
      <label class="kind">{{ x.orig.name }}</label>
      <div class="tpl">
        <template v-if="x.orig.group_code_template || x.groupCode">
          <input v-model="x.groupCode" :placeholder="t('settings.groupCode')" autocomplete="off"/>
          <input v-model="x.groupName" :placeholder="t('settings.groupName')" autocomplete="off"/>
        </template>
        <input v-model="x.itemCode" :placeholder="t('settings.itemCode')" autocomplete="off"/>
        <input v-model="x.itemName" :placeholder="t('settings.itemName')" autocomplete="off"/>
      </div>
    </template>

    <h3 class="section">{{ t('settings.preview') }}</h3>
    <label for="pv-kind">{{ t('settings.purposeKind') }}</label>
    <select id="pv-kind" v-model="pvKind" @change="pvObject = '0'">
      <option v-for="x in tpls" :key="x.orig.purpose_kind" :value="x.orig.purpose_kind">{{ x.orig.name }}</option>
    </select>
    <label for="pv-obj">{{ t('settings.purposeObject') }}</label>
    <ListPicker id="pv-obj" v-model="pvObject" :options="objectOptions" empty-value="0" :placeholder="t('picker.none')"/>
    <label for="pv-com">{{ t('account.commodity') }}</label>
    <ListPicker id="pv-com" v-model="pvCommodity" :options="commodityOptions" empty-value="0" :placeholder="t('account.chooseCommodity')"/>
    <span></span>
    <div class="pv">
      <button type="button" @click="preview">{{ t('settings.previewButton') }}</button>
      <div v-if="pvResult">
        <div>{{ t('settings.group') }}: {{ pvResult.group }}</div>
        <div>{{ t('settings.item') }}: {{ pvResult.item }}</div>
      </div>
    </div>
  </BaseDialog>
</template>

<style scoped>
.section {
  grid-column: 1 / -1;
  margin: 0.5rem 0 0;
  font-size: 1rem;
}

.hint {
  grid-column: 1 / -1;
  margin: 0;
  color: var(--muted);
  font-size: 0.9rem;
}

.tpl {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 0.5rem;
}

.kind {
  align-self: start;
  padding-top: 0.5rem;
}

.pv {
  display: flex;
  align-items: center;
  gap: 1rem;
}
</style>
