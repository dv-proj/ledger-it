import * as api from '@/api/shell'
import {addDictionaries} from '.'

// Загружает внешние переводы из бэкенда; без бэкенда (браузер, тесты) остаются встроенные
export async function loadExternalLocales(): Promise<void> {
  try {
    addDictionaries(await api.externalLocales())
  } catch (err) {
    console.warn('external locales are unavailable', err)
  }
}
