<script lang="ts" setup>
import {onMounted, reactive, ref} from 'vue'
import {errorText, operationApi, Transaction, TransactionResponse} from './api'
import BaseDialog from './BaseDialog.vue'
import OperationResult from './OperationResult.vue'
import OpBaseBlock, {OpBaseForm} from './OpBaseBlock.vue'
import OpField from './OpField.vue'
import {loadAll} from './lookup'
import {today} from './format'
import Icon from './Icon.vue'
import type {Field, OpSpec} from './operations'
import {t} from './i18n'
import {docParams, useDocSubmit} from './draft'

// Диалог бизнес-операции по описанию OpSpec (operations.ts): общие поля OpBase, поля операции и таблица строк
// (покупка, списание, перемещение). «Только рассчитать» (dry_run) показывает проводки и предупреждения под формой
// и ничего не сохраняет; после настоящего проведения диалог показывает результат. «Записать» сохраняет черновик
// без проведения и оставляет диалог открытым. draft — черновик: форма заполняется его параметрами, «Провести»
// проводит его (id сохраняется). Введённое отправляется как есть, проверки — на API.
const props = defineProps<{ spec: OpSpec, draft?: Transaction }>()
const emit = defineEmits<{ close: [], done: [] }>()

const src: Record<string, any> = (props.draft && docParams(props.draft)?.params) || {}
const base = reactive<OpBaseForm>({
  date: src.op?.date ?? props.draft?.date ?? today(), counterparty_id: src.op?.counterparty_id ?? '0',
  description: src.op?.description ?? '', dry_run: false,
})
const doc = useDocSubmit(props.draft)

const initial = (f: Field): string | boolean => (f.type === 'flag' ? false : '')
const makeRow = (fields: Field[], from: Record<string, any> = {}): Record<string, any> =>
    Object.fromEntries(fields.map(f => [f.key, from[f.key] === undefined ? initial(f) : fromRequest(f, from[f.key])]))
const values = reactive<Record<string, any>>(makeRow(props.spec.fields, src))
const srcRows: Record<string, any>[] = (props.spec.lines && src[props.spec.lines.key]) || []
const rows = reactive<Record<string, any>[]>(!props.spec.lines ? []
    : srcRows.length ? srcRows.map(r => makeRow(props.spec.lines!.fields, r)) : [makeRow(props.spec.lines.fields)])

const error = ref('')
const busy = ref(false)
const result = ref<TransactionResponse | null>(null)
const resultDry = ref(false)

onMounted(() => loadAll().catch(e => error.value = errorText(e)))

// Значение поля для запроса: «не задано» → '0' (идентификаторы и суммы), для необязательной оценки — не передаётся.
function toRequest(f: Field, v: any): unknown {
  switch (f.type) {
    case 'value':
      return v === '' ? undefined : v
    case 'flag':
      return !!v
    case 'text':
      return v
    case 'list':
      return String(v).split(',').map(x => x.trim()).filter(Boolean)
    default:
      return v === '' ? '0' : v
  }
}

// Значение поля из сохранённого запроса (обратно toRequest).
function fromRequest(f: Field, v: any): string | boolean {
  switch (f.type) {
    case 'flag':
      return !!v
    case 'list':
      return (v ?? []).join(', ')
    case 'value':
    case 'text':
      return String(v)
    default:
      return String(v) === '0' ? '' : String(v)
  }
}

const isBlank = (fields: Field[], row: Record<string, any>) => fields.every(f => row[f.key] === initial(f))

function buildRequest(save: boolean): Record<string, unknown> {
  const req: Record<string, unknown> = {
    op: {date: base.date, counterparty_id: base.counterparty_id || '0', description: base.description, ...doc.op(save, base.dry_run)},
  }
  for (const f of props.spec.fields) req[f.key] = toRequest(f, values[f.key])
  const lines = props.spec.lines
  if (lines) {
    // Полностью пустые строки таблицы отбрасываются.
    req[lines.key] = rows.filter(r => !isBlank(lines.fields, r)).map(r => Object.fromEntries(lines.fields.map(f => [f.key, toRequest(f, r[f.key])])))
  }
  return req
}

async function submit(save = false) {
  busy.value = true
  error.value = ''
  try {
    const call = (operationApi as unknown as Record<string, (r: unknown) => Promise<TransactionResponse>>)[props.spec.method]
    const dry = base.dry_run && !save
    const r = await call(buildRequest(save))
    if (save) {
      doc.wasSaved(r)
      result.value = null
    } else {
      result.value = r
      resultDry.value = dry
    }
    if (!dry) emit('done')
  } catch (e) {
    error.value = errorText(e)
  } finally {
    busy.value = false
  }
}

const finished = () => result.value !== null && !resultDry.value
</script>

<template>
  <BaseDialog :name="'op-' + spec.id" icon="operations" :wide="!!spec.lines" :full="!!spec.lines" :title="t(spec.title)"
              :busy="busy" :error="error" :close-only="finished()" :ok-label="base.dry_run ? t('op.calculate') : t('op.post')"
              :secondary-label="finished() ? undefined : t('op.save')" @ok="submit()" @secondary="submit(true)" @cancel="emit('close')">
    <template v-if="!finished()">
      <p v-if="doc.saved.value || doc.draftId.value !== '0'" class="draft-note">
        {{ doc.saved.value || t('txn.draftEditing', {id: doc.draftId.value}) }}</p>
      <OpBaseBlock v-model="base" :counterparty-label="spec.counterpartyLabel ? t(spec.counterpartyLabel) : undefined"/>
      <template v-for="f in spec.fields" :key="f.key">
        <label>{{ t(f.label) }}</label>
        <div class="cell">
          <OpField :field="f" :values="values" :top="values"/>
          <small v-if="f.hint" class="hint">{{ t(f.hint) }}</small>
        </div>
      </template>
      <div v-if="spec.lines" class="lines">
        <h3>{{ t(spec.lines.title) }}</h3>
        <table>
          <thead>
          <tr>
            <th v-for="f in spec.lines.fields" :key="f.key">{{ t(f.label) }}</th>
            <th></th>
          </tr>
          </thead>
          <tbody>
          <tr v-for="(r, i) in rows" :key="i">
            <td v-for="f in spec.lines.fields" :key="f.key"><OpField :field="f" :values="r" :top="values" compact/></td>
            <td><button type="button" class="icon" @click="rows.splice(i, 1)"><Icon name="trash"/></button></td>
          </tr>
          </tbody>
        </table>
        <button type="button" @click="rows.push(makeRow(spec.lines!.fields))"><Icon name="plus"/>{{ t('op.addLine') }}</button>
      </div>
    </template>
    <OperationResult v-if="result" :result="result" :dry-run="resultDry"/>
  </BaseDialog>
</template>

<style scoped>
.draft-note {
  grid-column: 1 / -1;
  margin: 0;
  color: var(--muted);
}

.cell {
  display: flex;
  flex-direction: column;
  gap: 0.2rem;
}

.hint {
  color: var(--muted);
}

.lines {
  grid-column: 1 / -1;
}

.lines h3 {
  margin: 0.5rem 0 0.25rem;
  font-size: 1rem;
}

.lines table {
  width: 100%;
  border-collapse: collapse;
  margin-bottom: 0.5rem;
}

.lines th {
  padding: 0.2rem 0.4rem;
  color: var(--muted);
  font-weight: 500;
  text-align: left;
  white-space: nowrap;
}

.lines td {
  padding: 0.15rem 0.2rem;
  min-width: 7rem;
}

.icon {
  padding: 0.2rem 0.4rem;
}
</style>
