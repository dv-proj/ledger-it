<script lang="ts" setup>
import {computed, onMounted, ref} from 'vue'
import {Account, accountApi, errorText} from './api'
import {accounts} from './api/cache'
import {accountOptions} from './accountOptions'
import AccountPicker from './AccountPicker.vue'
import BaseDialog from './BaseDialog.vue'
import {t} from './i18n'

// Перенос счёта с поддеревом под другую группу (Account.Move). Предлагаются группы вне поддерева переносимого
// счёта; допустимость (тот же тип и т. п.) проверяет API.
const props = defineProps<{ account: Account }>()
const emit = defineEmits<{ close: [], saved: [] }>()

const target = ref(props.account.parent_id)
const error = ref('')
const busy = ref(false)

onMounted(() => accounts.get().catch(e => error.value = errorText(e)))

const groups = computed(() => {
  const res: Account[] = []
  let skipBelow = Infinity
  for (const x of accounts.data.value ?? []) {
    if (x.depth > skipBelow) continue
    skipBelow = Infinity
    if (x.id === props.account.id) {
      skipBelow = x.depth
      continue
    }
    res.push(x)
  }
  return accountOptions(res.filter(x => x.is_group), true)
})

async function submit() {
  busy.value = true
  error.value = ''
  try {
    await accountApi.move({id: props.account.id, new_parent_id: target.value})
    emit('saved')
  } catch (e) {
    error.value = errorText(e)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <BaseDialog name="account-move" icon="accounts" :title="t('account.move')" :busy="busy" :error="error" @ok="submit"
              @cancel="emit('close')">
    <label>{{ t('account.moveWhat') }}</label>
    <span>{{ account.display_code }} {{ account.name }}</span>
    <label for="mv-target">{{ t('account.newParent') }}</label>
    <AccountPicker id="mv-target" v-model="target" :accounts="groups" top-level-id="0"/>
  </BaseDialog>
</template>
