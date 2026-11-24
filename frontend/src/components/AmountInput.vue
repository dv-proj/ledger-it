<script setup lang="ts">
import {limitAmountInput} from '@/rates/amount'

// Поле суммы в целых единицах валюты: только цифры и разделитель дроби БД, не больше digits знаков дроби.
// signed - допустим ведущий минус (суммы корректировки со знаком).
// Это ограничение ввода; допустимость значения проверяет backend.
const props = defineProps<{ digits: number; separator: string; invalid?: boolean; signed?: boolean }>()
const model = defineModel<string>({required: true})

function onInput(e: Event): void {
  const input = e.target as HTMLInputElement
  const body = limitAmountInput(input.value, props.digits, props.separator)
  const limited = props.signed && input.value.trimStart().startsWith('-') ? `-${body}` : body
  // значение в поле правится явно: модель может остаться прежней, и Vue не перерисует поле
  if (limited !== input.value) input.value = limited
  model.value = limited
}
</script>

<template>
  <input :value="model" type="text" inputmode="decimal" autocomplete="off" class="amount" :aria-invalid="invalid || undefined"
         @input="onInput">
</template>

<style scoped>
.amount { text-align: right; }
</style>
