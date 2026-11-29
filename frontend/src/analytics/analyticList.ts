import type {Analytic} from '@/api/gen/analytic'
import {analyticService} from '@/api/rpc'
import {useFlatCatalog} from '@/catalog/flatList'
import {textMatches} from '@/catalog/filter'
import {bumpRevision} from '@/catalog/revisions'
import {useDialogs} from '@/dialogs/store'
import {t} from '@/i18n'
import {analyticLabel} from './options'

// Состояние окна аналитик: список в порядке приоритета, выбор, удаление, перемещение выше/ниже
export function useAnalyticList() {
  const dialogs = useDialogs()
  const list = useFlatCatalog<Analytic>({
    idOf: (a) => a.id,
    load: async () => (await analyticService.listAnalytics({})).analytics,
    remove: async (id) => {
      const {violations} = await analyticService.deleteAnalytic({id})
      // Вместе с аналитикой удалены ее значения
      if (violations.length === 0) bumpRevision('analyticValues')
      return violations
    },
    revision: 'analytics',
    deleteTitle: 'dialog.analytic_delete.title',
    deleteErrorTitle: 'dialog.analytic_delete.error_title',
    deleteText: (a) => t('dialog.analytic_delete.text', {analytic: analyticLabel(a)}),
    matches: (a, text) => textMatches(text, a.code, a.name),
  })

  // Меняет выбранную аналитику местами с соседней (up - выше по приоритету); выбор остается на ней
  async function moveSelected(up: boolean): Promise<void> {
    const item = list.selected.value
    if (!item) return
    try {
      await analyticService.moveAnalytic({id: item.id, up})
    } catch (err) {
      dialogs.showError(err)
      return
    }
    bumpRevision('analytics')
    await list.reload(item.id)
  }

  // Можно ли переместить выбранную выше/ниже (на краю полного списка - нет)
  const canMove = (up: boolean): boolean => {
    const item = list.selected.value
    if (!item) return false
    const index = list.items.value.indexOf(item)
    return up ? index > 0 : index >= 0 && index < list.items.value.length - 1
  }

  return {...list, moveSelected, canMove}
}
