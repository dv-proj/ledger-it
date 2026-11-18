import {nextTick, onBeforeUnmount, ref, type Ref} from 'vue'

// Выпадающее окно у поля: fixed-позиция по прямоугольнику якоря (не обрезается прокруткой диалогов),
// закрытие по клику снаружи, прокрутке страницы и изменению размера окна.
export function usePopup(anchor: Ref<HTMLElement | null>, popup: Ref<HTMLElement | null>) {
  const open = ref(false)
  const style = ref<Record<string, string>>({})

  function place(): void {
    const a = anchor.value
    if (!a) return
    const r = a.getBoundingClientRect()
    style.value = {top: `${r.bottom + 1}px`, left: `${r.left}px`}
    void nextTick(() => {
      const p = popup.value
      if (!p) return
      const h = p.offsetHeight
      const w = p.offsetWidth
      const top = r.bottom + 1 + h > window.innerHeight && r.top - h - 1 >= 0 ? r.top - h - 1 : r.bottom + 1
      const left = Math.max(0, Math.min(r.left, window.innerWidth - w))
      style.value = {top: `${top}px`, left: `${left}px`}
    })
  }

  const onPointerdown = (e: Event): void => {
    const target = e.target as Node | null
    if (target && (anchor.value?.contains(target) || popup.value?.contains(target))) return
    hide()
  }
  const onScroll = (e: Event): void => {
    // прокрутка внутри самого окна (списки времени) не закрывает его
    if (e.target instanceof Node && popup.value?.contains(e.target)) return
    hide()
  }
  const onResize = (): void => hide()

  function show(): void {
    if (open.value) return
    open.value = true
    place()
    document.addEventListener('pointerdown', onPointerdown, true)
    window.addEventListener('scroll', onScroll, true)
    window.addEventListener('resize', onResize)
  }

  function hide(): void {
    if (!open.value) return
    open.value = false
    document.removeEventListener('pointerdown', onPointerdown, true)
    window.removeEventListener('scroll', onScroll, true)
    window.removeEventListener('resize', onResize)
  }

  onBeforeUnmount(hide)
  return {open, style, show, hide, place, toggle: () => (open.value ? hide() : show())}
}
