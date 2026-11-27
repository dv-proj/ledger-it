import type {Unit} from '@/api/gen/unit'
import {unitService} from '@/api/rpc'
import {useFlatCatalog} from '@/catalog/flatList'
import {textMatches} from '@/catalog/filter'
import {t} from '@/i18n'

// Состояние окна единиц измерения: плоский список с сервера, выбор, удаление
export function useUnitList() {
  return useFlatCatalog<Unit>({
    idOf: (u) => u.id,
    load: async () => (await unitService.listUnits({})).units,
    remove: async (id) => (await unitService.deleteUnit({id})).violations,
    revision: 'units',
    deleteTitle: 'dialog.unit_delete.title',
    deleteErrorTitle: 'dialog.unit_delete.error_title',
    deleteText: (u) => t('dialog.unit_delete.text', {unit: [u.code, u.name].filter(Boolean).join(' ')}),
    matches: (u, text) => textMatches(text, u.code, u.name),
  })
}
