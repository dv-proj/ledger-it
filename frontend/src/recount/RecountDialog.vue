<script setup lang="ts">
import {useId} from 'vue'
import BaseDialog from '@/dialogs/BaseDialog.vue'
import {hotkeyHint} from '@/dialogs/hotkeyHint'
import {useI18n} from '@/i18n'
import {type RecountPreset, useRecountForm} from './recountForm'

// Диалог «Пересчет остатков»: объяснение, выбор пересчетов (остатки счетов, остатки ТМЦ) и режима, итог по каждому пересчету
const props = defineProps<{ preset: RecountPreset }>()
const emit = defineEmits<{ close: [] }>()

const {t} = useI18n()
const form = useRecountForm(props.preset)
const formId = useId()
const modeName = `recount-mode-${formId}`
</script>

<template>
  <BaseDialog :title="t('recount.dialog.title')" resizable bounds-key="recount" submit-on-ctrl-enter default-width="min(900px, 90vw)"
              default-height="min(620px, 85vh)" @close="emit('close')" @submit="form.run">
    <form :id="formId" class="recount-form" novalidate @submit.prevent="form.run">
      <p data-test="explain-what">{{ t('recount.explain.what') }}</p>
      <p data-test="explain-safe">{{ t('recount.explain.safe') }}</p>
      <fieldset>
        <legend>{{ t('recount.field.sections') }}</legend>
        <label><input v-model="form.balances.value" type="checkbox" data-test="balances"> {{ t('recount.section.balances') }}</label>
        <label><input v-model="form.stocks.value" type="checkbox" data-test="stocks"> {{ t('recount.section.stocks') }}</label>
      </fieldset>
      <fieldset role="radiogroup">
        <legend>{{ t('recount.field.mode') }}</legend>
        <label><input v-model="form.fix.value" :name="modeName" type="radio" :value="false" data-test="mode-check"> {{ t('recount.mode.check') }}</label>
        <label><input v-model="form.fix.value" :name="modeName" type="radio" :value="true" data-test="mode-fix"> {{ t('recount.mode.fix') }}</label>
      </fieldset>

      <template v-if="form.result.value">
        <section v-if="form.result.value.balances" data-test="balances-result">
          <h3 class="caption">{{ t('recount.result.balances') }}</h3>
          <p data-test="checked">{{ t('recount.result.checked', {count: form.result.value.balances.checked}) }}</p>
          <p v-if="form.result.value.balances.diffs.length === 0" data-test="none">{{ t('recount.result.none') }}</p>
          <template v-else>
            <p data-test="found">{{ t(form.result.value.fix ? 'recount.result.found_fix' : 'recount.result.found_check', {count: form.result.value.balances.diffs.length}) }}</p>
            <div class="table-wrap">
              <table class="grid">
                <thead>
                <tr>
                  <th>{{ t('recount.column.account') }}</th>
                  <th class="num">{{ t('recount.column.was') }}</th>
                  <th class="num">{{ t('recount.column.became') }}</th>
                </tr>
                </thead>
                <tbody>
                <tr v-for="d in form.result.value.balances.diffs" :key="d.account_id" data-test="diff">
                  <td>{{ d.full_code }}</td>
                  <td class="num">{{ d.was }}</td>
                  <td class="num">{{ d.became }}</td>
                </tr>
                </tbody>
              </table>
            </div>
          </template>
        </section>
        <section v-if="form.result.value.stocks" data-test="stocks-result">
          <h3 class="caption">{{ t('recount.result.stocks') }}</h3>
          <p data-test="checked">{{ t('recount.result.checked', {count: form.result.value.stocks.checked}) }}</p>
          <p v-if="form.result.value.stocks.diffs.length === 0" data-test="none">{{ t('recount.result.none') }}</p>
          <template v-else>
            <p data-test="found">{{ t(form.result.value.fix ? 'recount.result.found_fix' : 'recount.result.found_check', {count: form.result.value.stocks.diffs.length}) }}</p>
            <div class="table-wrap">
              <table class="grid">
                <thead>
                <tr>
                  <th>{{ t('recount.column.item') }}</th>
                  <th>{{ t('recount.column.location') }}</th>
                  <th>{{ t('recount.column.lot') }}</th>
                  <th class="num">{{ t('recount.column.qty_was') }}</th>
                  <th class="num">{{ t('recount.column.qty_became') }}</th>
                  <th class="num">{{ t('recount.column.amount_was') }}</th>
                  <th class="num">{{ t('recount.column.amount_became') }}</th>
                </tr>
                </thead>
                <tbody>
                <tr v-for="d in form.result.value.stocks.diffs" :key="`${d.item_id}/${d.location_id}/${d.lot_id}`" data-test="diff">
                  <td>{{ d.item_id }}</td>
                  <td>{{ d.location_id }}</td>
                  <td>{{ d.lot_id === '0' ? '' : d.lot_id }}</td>
                  <td class="num">{{ d.was_qty }}</td>
                  <td class="num">{{ d.became_qty }}</td>
                  <td class="num">{{ d.was_amount }}</td>
                  <td class="num">{{ d.became_amount }}</td>
                </tr>
                </tbody>
              </table>
            </div>
          </template>
        </section>
        <p class="hint">{{ t('recount.result.units') }}</p>
      </template>
    </form>
    <template #footer>
      <button type="submit" class="btn" :form="formId" data-test="run" :disabled="!form.canRun.value" :title="hotkeyHint(t, 'recount.hint.run', 'Ctrl+Enter')">{{ t('recount.button.run') }}</button>
      <button type="button" class="btn" data-test="close" :title="hotkeyHint(t, 'dialog.hint.close', 'Esc')" @click="emit('close')">{{ t('dialog.close') }}</button>
    </template>
  </BaseDialog>
</template>

<style scoped>
.recount-form { flex: 1; display: flex; flex-direction: column; gap: 6px; min-width: 520px; }
p { margin: 0; }
fieldset { display: flex; flex-wrap: wrap; gap: 4px 16px; margin: 0; padding: 4px 8px 6px; border: 1px solid var(--border); }
legend { padding: 0 4px; }
.caption { margin: 8px 0 2px; font-size: inherit; font-weight: 600; }
.table-wrap { max-height: 220px; overflow: auto; }
.grid { width: 100%; border-collapse: collapse; }
th, td { padding: 3px 6px; text-align: left; vertical-align: top; border-bottom: 1px solid var(--border); }
th { position: sticky; top: 0; background: var(--chrome-bg); }
.num { text-align: right; font-variant-numeric: tabular-nums; white-space: nowrap; }
.hint { color: var(--text-disabled); }
</style>
