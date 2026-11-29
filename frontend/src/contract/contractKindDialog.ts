import {computed} from 'vue'
import {useBrowse} from '@/catalog/browse'
import {useShell} from '@/shell/store'
import type {useContractForm} from './contractForm'

// Общие помощники диалогов договора отдельных видов: подпись пустого выбора, выбор счета и склада через окно справочника
export function useContractKindDialog(form: ReturnType<typeof useContractForm>) {
  const shell = useShell()
  const browse = useBrowse()
  const noneLabel = computed(() => form.tr('picker.not_set'))
  const browseAccount = (set: (id: string) => void): Promise<void> => browse('accounts', form.accounts.load, set)
  const browseLocation = (): Promise<void> => browse('locations', form.refs.loadLocations, (id) => (form.location.value = id))
  return {shell, noneLabel, browseAccount, browseLocation}
}
