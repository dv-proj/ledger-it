<script setup lang="ts">
import AmountInput from '@/components/AmountInput.vue'
import FormField from '@/components/FormField.vue'

// Две суммы шапки документа (см. twoSums.ts): сумма строк в валюте документа (только чтение) и сумма во второй валюте - поле видно,
// только если вторая валюта отличается от валюты документа (visible)
defineProps<{
  amountLabel: string
  // Сумма строк, готовый текст, и обозначение валюты документа
  amountText: string
  amountMark: string
  amountError?: string
  secondLabel: string
  secondText: string
  secondMark: string
  secondDigits: number
  secondError?: string
  visible: boolean
  readonly: boolean
  separator: string
  // signed - вторая сумма со знаком (корректировка)
  signed?: boolean
}>()
const emit = defineEmits<{ 'update:second': [value: string] }>()
</script>

<template>
  <div class="doc-sums">
    <FormField v-slot="f" :label="amountLabel" :error="amountError">
      <span class="amount-row">
        <input :id="f.id" :value="amountText" type="text" class="amount" readonly tabindex="-1" data-test="amount-sum">
        <span class="mark" data-test="sum-mark">{{ amountMark }}</span>
      </span>
    </FormField>
    <FormField v-if="visible" v-slot="f" :label="secondLabel" :error="secondError">
      <span class="amount-row">
        <input v-if="readonly" :id="f.id" :value="secondText" type="text" class="amount" readonly data-test="second-sum">
        <AmountInput v-else :id="f.id" :model-value="secondText" :digits="secondDigits" :separator="separator" :signed="signed" :invalid="f.invalid"
                     :aria-describedby="f.describedBy" data-test="second-sum" @update:model-value="emit('update:second', $event)"/>
        <span class="mark" data-test="second-mark">{{ secondMark }}</span>
      </span>
    </FormField>
  </div>
</template>

<style scoped>
.doc-sums { display: grid; grid-template-columns: 1fr 1fr; gap: 0 16px; }
.amount-row { display: flex; align-items: center; gap: 8px; }
.amount-row .mark { min-width: 3em; white-space: nowrap; }
.amount-row .amount { text-align: right; }
</style>
