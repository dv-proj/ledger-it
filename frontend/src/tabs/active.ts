import {computed, inject, type InjectionKey, onBeforeUnmount, onMounted, type Ref, watch, type WatchStopHandle} from 'vue'

// Показана ли вкладка, в которой живет компонент. Панель вкладок передает его в сохраняемые вкладки (keepAlive):
// они не размонтируются при переключении, а только скрываются
export const TAB_ACTIVE: InjectionKey<Readonly<Ref<boolean>>> = Symbol('tabActive')

const ALWAYS = computed(() => true)

/** Показана ли вкладка компонента; вне сохраняемой вкладки (обычная вкладка, тест) - всегда да. */
export function useTabActive(): Readonly<Ref<boolean>> {
  return inject(TAB_ACTIVE, ALWAYS)
}

/**
 * Пока вкладка компонента показана и компонент смонтирован, действует attach (слушатели окна, горячие клавиши и т. п.):
 * при скрытии вкладки и размонтировании вызывается detach, при повторном показе - снова attach.
 */
export function whileTabShown(attach: () => void, detach: () => void): void {
  const active = useTabActive()
  let attached = false
  let stop: WatchStopHandle | undefined
  const sync = (want: boolean): void => {
    if (want === attached) return
    attached = want
    if (want) attach()
    else detach()
  }
  onMounted(() => {
    sync(active.value)
    stop = watch(active, sync)
  })
  onBeforeUnmount(() => {
    stop?.()
    sync(false)
  })
}
