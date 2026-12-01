import {effectScope, type EffectScope} from 'vue'

/**
 * Реестр состояний открытых отчетов: каждое открытие отчета - отдельный экземпляр (вкладка) со своим id.
 * Состояние создается в своей отвязанной области эффектов (наблюдатели не привязаны к компоненту вкладки) и живет до dispose - закрытия вкладки.
 */
export function createReportInstances<S>(create: (id: string) => S, onDispose?: (state: S) => void) {
  const instances = new Map<string, {scope: EffectScope; state: S}>()

  return {
    /** Состояние экземпляра; при первом обращении создается. */
    get(id: string): S {
      let entry = instances.get(id)
      if (!entry) {
        const scope = effectScope(true)
        const state = scope.run(() => create(id)) as S
        entry = {scope, state}
        instances.set(id, entry)
      }
      return entry.state
    },
    has: (id: string): boolean => instances.has(id),
    /** Освобождает экземпляр: останавливает его наблюдатели и забывает состояние. */
    dispose(id: string): void {
      const entry = instances.get(id)
      if (!entry) return
      instances.delete(id)
      onDispose?.(entry.state)
      entry.scope.stop()
    },
    get size(): number {
      return instances.size
    },
  }
}
