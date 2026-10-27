<script lang="ts" setup>
import AccountDialog from './AccountDialog.vue'
import CounterpartyKindDialog from './CounterpartyKindDialog.vue'
import DictDialog from './DictDialog.vue'
import {QuickEntity} from './quickCreate'

// Диалог добавления элемента справочника поверх текущего диалога (из поля выбора): выбирает существующий диалог
// создания по сущности entity, выводится в body (над диалогом-хозяином). created — id нового элемента,
// поле выбора выбирает его.
defineProps<{ entity: QuickEntity }>()

const emit = defineEmits<{ close: [], created: [id: string] }>()
</script>

<template>
  <Teleport to="body">
    <AccountDialog v-if="entity === 'account'" parent-id="0" @close="emit('close')" @saved="emit('created', $event)"/>
    <CounterpartyKindDialog v-else-if="entity === 'counterparty_kind'" @close="emit('close')" @saved="(_, code) => emit('created', code)"/>
    <DictDialog v-else :kind="entity" @close="emit('close')" @saved="(_, id) => emit('created', id)"/>
  </Teleport>
</template>
