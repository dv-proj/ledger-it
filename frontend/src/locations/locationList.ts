import type {Location} from '@/api/gen/location'
import {locationService} from '@/api/rpc'
import {useFlatCatalog} from '@/catalog/flatList'
import {textMatches} from '@/catalog/filter'
import {t} from '@/i18n'

// Состояние окна мест хранения: плоский список с сервера, выбор, удаление
export function useLocationList() {
  return useFlatCatalog<Location>({
    idOf: (l) => l.id,
    load: async () => (await locationService.listLocations({})).locations,
    remove: async (id) => (await locationService.deleteLocation({id})).violations,
    revision: 'locations',
    deleteTitle: 'dialog.location_delete.title',
    deleteErrorTitle: 'dialog.location_delete.error_title',
    deleteText: (l) => t('dialog.location_delete.text', {location: [l.code, l.name].filter(Boolean).join(' ')}),
    matches: (l, text) => textMatches(text, l.code, l.name),
  })
}
