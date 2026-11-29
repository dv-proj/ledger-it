import {computed, ref, shallowRef} from 'vue'
import type {Analytic, AnalyticValue} from '@/api/gen/analytic'
import {analyticService} from '@/api/rpc'
import {reloadOnRevision} from '@/catalog/revisions'
import {useDialogs} from '@/dialogs/store'
import {byPriority, valuesByAnalytic} from './options'

// Аналитики (в порядке приоритета) для полей выбора; перечитываются при изменении справочника аналитик.
// withValues - загрузить и значения всех аналитик (для полей выбора значений). Вызывать в setup компонента
export function useAnalyticData(withValues = false) {
  const dialogs = useDialogs()
  const analytics = shallowRef<Analytic[]>([])
  const values = shallowRef<AnalyticValue[]>([])
  const loaded = ref(false)
  const byAnalytic = computed(() => valuesByAnalytic(values.value))
  let seq = 0

  const reload = reloadOnRevision(withValues ? ['analytics', 'analyticValues'] : ['analytics'], async (): Promise<void> => {
    const my = ++seq
    try {
      const [a, v] = await Promise.all([
        analyticService.listAnalytics({}),
        withValues ? analyticService.listAnalyticValues({analytic_id: '0'}) : Promise.resolve({values: []}),
      ])
      if (my !== seq) return
      analytics.value = byPriority(a.analytics)
      values.value = v.values
      loaded.value = true
    } catch (err) {
      if (my === seq) dialogs.showError(err)
    }
  })

  /** Значения аналитики в порядке дерева. */
  const valuesOf = (analyticId: string): AnalyticValue[] => byAnalytic.value.get(analyticId) ?? []

  return {analytics, values, loaded, valuesOf, reload}
}
