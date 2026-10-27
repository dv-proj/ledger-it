<script lang="ts" setup>
import {computed} from 'vue'
import {commodities} from './api/cache'
import ListPicker, {ListOption} from './ListPicker.vue'
import {t} from './i18n'

// Единое поле выбора: единица учёта (код и название, поиск, кнопка «+ Добавить», Insert). v-model — id (int64 как строка API);
// emptyValue — значение «не выбрано» ('0' по умолчанию); emptyLabel добавляет первым пунктом пустой выбор;
// exclude — id, которые не предлагать. Справочник читает из кэша (его загружает вызывающий экран).
const props = withDefaults(defineProps<{ id?: string, emptyValue?: string, emptyLabel?: string, placeholder?: string, exclude?: string[],
  disabled?: boolean }>(), {emptyValue: '0'})

const model = defineModel<string>({required: true})

const options = computed((): ListOption[] => (commodities.data.value ?? []).filter(c => !props.exclude?.includes(c.id))
    .map(c => ({value: c.id, code: c.code, title: c.name})))
</script>

<template>
  <ListPicker :id="id" v-model="model" :create="['commodity']" :options="options" :empty-value="emptyValue" :empty-label="emptyLabel"
              :placeholder="placeholder ?? t('account.chooseCommodity')" :disabled="disabled"/>
</template>
