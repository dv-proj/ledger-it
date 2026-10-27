<script lang="ts" setup>
import {ref, watch} from 'vue'
import {amountToInput, parseAmount} from './format'
import {t} from './i18n'

// Поле ввода суммы или количества. Показывает и принимает десятичный текст («1 234,50»), а v-model — целое в
// минимальных единицах единицы учёта (строка, как int64 в JSON API); scale — число знаков после запятой единицы
// учёта (commodity), перевод — format.ts без float. Текст, который не разобрался в число (не число, знаков
// больше scale), даёт пустой v-model и подсвечивается как ошибочный; проверки значения (знак, диапазон,
// обязательность) делает API. Число выравнивается вправо, цифры одной ширины, на сенсорной клавиатуре — цифры;
// при входе в поле текст выделяется.
const props = defineProps<{ id?: string, scale: number }>()

const model = defineModel<string>({required: true})

const text = ref(model.value === '' ? '' : amountToInput(model.value, props.scale))

// Значение, заданное снаружи (или смена scale), показывается в поле; собственный ввод не перезаписывается.
watch([model, () => props.scale], () => {
  if (model.value !== (parseAmount(text.value, props.scale) ?? '')) {
    text.value = model.value === '' ? '' : amountToInput(model.value, props.scale)
  }
})

const invalid = () => text.value.trim() !== '' && parseAmount(text.value, props.scale) === null

function onInput() {
  model.value = parseAmount(text.value, props.scale) ?? ''
}

// При уходе из поля разобранное значение показывается в нормализованном виде.
function onBlur() {
  if (model.value !== '') text.value = amountToInput(model.value, props.scale)
}
</script>

<template>
  <input :id="id" v-model="text" class="amount" :class="{invalid: invalid()}" inputmode="decimal" autocomplete="off"
         spellcheck="false" :title="invalid() ? t('amount.invalid') : ''" @input="onInput" @blur="onBlur"
         @focus="($event.target as HTMLInputElement).select()"/>
</template>

<style scoped>
.amount {
  text-align: right;
  font-variant-numeric: tabular-nums;
}

.invalid {
  border-color: var(--danger-text);
}
</style>
