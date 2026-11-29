<script setup lang="ts">
import {computed, type Component} from 'vue'
import type {Contract} from '@/api/gen/contract'
import {DEPOSIT_KIND, LOAN_KIND, VENDOR_KIND, WORK_KIND} from './contractForm'
import DepositContractDialog from './DepositContractDialog.vue'
import LoanContractDialog from './LoanContractDialog.vue'
import VendorContractDialog from './VendorContractDialog.vue'
import WorkContractDialog from './WorkContractDialog.vue'

// Открывает диалог договора его вида: у нового - вида, выбранного в меню (kind), у изменяемого - вида договора.
// Вид в диалоге не меняется; общая часть диалогов - ContractDialogFrame и ContractRemindRules
const props = withDefaults(defineProps<{ contract?: Contract; kind?: string }>(), {contract: undefined, kind: ''})
const emit = defineEmits<{ close: []; saved: [id: string]; amend: [] }>()

const dialogs: Record<string, Component> = {
  [DEPOSIT_KIND]: DepositContractDialog,
  [WORK_KIND]: WorkContractDialog,
  [LOAN_KIND]: LoanContractDialog,
  [VENDOR_KIND]: VendorContractDialog,
}
const dialog = computed(() => dialogs[props.contract?.kind?.id ?? props.kind])
</script>

<template>
  <component :is="dialog" v-if="dialog" :contract="contract" @close="emit('close')" @saved="emit('saved', $event)" @amend="emit('amend')"/>
</template>
