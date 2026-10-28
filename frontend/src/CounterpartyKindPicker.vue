<script lang="ts" setup>
import {computed, onMounted} from 'vue'
import {counterpartyKinds} from './api/cache'
import ListPicker, {ListOption} from './ListPicker.vue'
import {t} from './i18n'

// Единое поле выбора: вид контрагента (поиск, кнопка «+ Добавить», Insert). v-model — id вида (int64 как строка API);
// emptyValue — значение «не выбрано» ('0' по умолчанию); emptyLabel добавляет первым пунктом пустой выбор.
// Ошибку загрузки справочника показывает вызывающий через @error.
const props = withDefaults(defineProps<{ id?: string, emptyValue?: string, emptyLabel?: string, placeholder?: string,
  disabled?: boolean }>(), {emptyValue: '0'})
const model = defineModel<string>({required: true})
const emit = defineEmits<{ error: [e: unknown] }>()

const options = computed((): ListOption[] => (counterpartyKinds.data.value ?? []).map(k => ({value: k.id, code: '', title: k.name})))

onMounted(() => counterpartyKinds.get().catch(e => emit('error', e)))
</script>

<template>
  <ListPicker :id="id" v-model="model" :create="['counterparty_kind']" :options="options" :empty-value="props.emptyValue"
              :empty-label="emptyLabel" :placeholder="placeholder ?? t('picker.none')" :disabled="disabled"/>
</template>
