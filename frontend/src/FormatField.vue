<script lang="ts" setup>
import {computed, ref} from 'vue'
import {dateFormatPresets, formatPattern, timeFormatPresets} from './datefmt'
import {t} from './i18n'

// Поле шаблона даты или времени: шаблон вводится вручную (проверку делает API) либо выбирается из списка
// типичных шаблонов; рядом пример на текущий момент, под полем — подсказка по символам шаблона.
// v-model — текст шаблона.
const props = defineProps<{ id?: string, kind: 'date' | 'time' }>()
const model = defineModel<string>({required: true})

const input = ref<HTMLInputElement | null>(null)
const presets = computed(() => (props.kind === 'date' ? dateFormatPresets : timeFormatPresets))
const example = (p: string) => formatPattern(p, new Date())
// В списке показан текущий шаблон, если он типичный; иначе — пункт «Свой формат».
const chosen = computed({
  get: () => (presets.value.includes(model.value) ? model.value : ''),
  set: (v: string) => {
    if (v) model.value = v
  },
})

defineExpose({focus: () => input.value?.focus()})
</script>

<template>
  <div class="format-field">
    <div class="line">
      <input :id="id" ref="input" v-model="model" autocomplete="off" spellcheck="false"/>
      <select v-model="chosen" :title="t('format.presets')">
        <option value="">{{ t('format.custom') }}</option>
        <option v-for="p in presets" :key="p" :value="p">{{ p }} — {{ example(p) }}</option>
      </select>
    </div>
    <div class="example">{{ t('format.example') }}: {{ example(model) }}</div>
    <div class="hint">{{ t(kind === 'date' ? 'format.hintDate' : 'format.hintTime') }}</div>
  </div>
</template>

<style scoped>
.format-field {
  display: flex;
  flex-direction: column;
  gap: 0.2rem;
  min-width: 0;
}

.line {
  display: flex;
  gap: 0.4rem;
}

.line > input {
  flex: 1;
  min-width: 0;
}

.line > select {
  width: 15rem;
}

.example,
.hint {
  color: var(--muted);
  font-size: 0.85rem;
}
</style>
