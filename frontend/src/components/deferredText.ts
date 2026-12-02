import {type Ref, ref, watch} from 'vue'

// Клавиши, после которых введенный текст должен быть уже в модели: ввод, отмена и горячие клавиши
const isCommitKey = (e: KeyboardEvent): boolean => e.key === 'Enter' || e.key === 'Escape' || e.ctrlKey || e.metaKey || e.altKey || /^F\d+$/.test(e.key)

/**
 * Отложенная передача набираемого текста в модель (поля фильтров), чтобы по недописанному значению не шли запросы: при
 * deferred модель во время ввода меняется, только когда текст полностью соответствует формату (complete); иначе - по
 * завершении ввода (change, уход из поля, Enter, горячая клавиша). Без deferred модель следует за каждым нажатием.
 * draft - текст в поле.
 */
export function useDeferredText(model: Ref<string>, complete: (text: string) => boolean, deferred: () => boolean) {
  const draft = ref(model.value)
  watch(model, (value) => (draft.value = value))

  const commit = (): void => {
    if (draft.value !== model.value) model.value = draft.value
  }

  return {
    draft,
    commit,
    /** Задает значение сразу (выбор в календаре, очистка, приведение к формату). */
    set(value: string): void {
      draft.value = value
      model.value = value
    },
    onInput(): void {
      if (!deferred() || complete(draft.value)) commit()
    },
    onKeydown(e: KeyboardEvent): void {
      if (isCommitKey(e)) commit()
    },
  }
}
