<script lang="ts" setup>
import {ref} from 'vue'
import {Account, accountApi, errorText} from './api'
import BaseDialog from './BaseDialog.vue'
import DateField from './DateField.vue'
import {today} from './format'
import {t} from './i18n'

// Закрытие счёта на дату (Account.Close); остаток должен быть нулевым — это проверяет API.
const props = defineProps<{ account: Account }>()
const emit = defineEmits<{ close: [], saved: [] }>()

const date = ref(today())
const error = ref('')
const busy = ref(false)

async function submit() {
  busy.value = true
  error.value = ''
  try {
    await accountApi.close({id: props.account.id, date: date.value})
    emit('saved')
  } catch (e) {
    error.value = errorText(e)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <BaseDialog name="account-close" icon="accounts" :title="t('account.closeTitle')" :busy="busy" :error="error"
              @ok="submit" @cancel="emit('close')">
    <label>{{ t('account.account') }}</label>
    <span>{{ account.display_code }} {{ account.name }}</span>
    <label for="cl-date">{{ t('account.closeDate') }}</label>
    <DateField id="cl-date" v-model="date"/>
  </BaseDialog>
</template>
