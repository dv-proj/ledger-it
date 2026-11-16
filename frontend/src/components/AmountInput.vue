<script setup lang="ts">
import {limitAmountInput} from '@/rates/amount'

// Поле суммы в целых единицах валюты: только цифры и разделитель дроби БД, не больше digits знаков дроби.
// Это ограничение ввода; допустимость значения проверяет backend.
const props = defineProps<{ digits: number; separator: string; invalid?: boolean }>()
const model = defineModel<string>({required: true})

function onInput(e: Event): void {
  const input = e.target as HTMLInputElement
  const limited = limitAmountInput(input.value, props.digits, props.separator)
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
