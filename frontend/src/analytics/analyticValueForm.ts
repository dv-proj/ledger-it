import {computed, ref} from 'vue'
import type {Analytic, AnalyticValue} from '@/api/gen/analytic'
import {analyticService} from '@/api/rpc'
import {isTopId, parentCandidates} from '@/accounts/accountForm'
import {bumpRevision} from '@/catalog/revisions'
import type {PickerOption} from '@/components/PickerSelect.vue'
import {useDialogs} from '@/dialogs/store'
import {useViolations} from '@/dialogs/violations'
import {type MessageParams, translate, useI18n} from '@/i18n'
import {useShell} from '@/shell/store'
import {valueChoices, valueCode} from './options'

export type AnalyticValueFieldName = 'parent' | 'code' | 'name'

// Соответствие поля нарушения (backend) полю формы; нарушения по analytic_id и id - общие
const FIELD_MAP: Record<string, AnalyticValueFieldName> = {parent_id: 'parent', code: 'code', name: 'name'}

/** Ограничение ввода кода: разделитель '~' в сегменте недопустим (остальное проверяет backend). */
export const limitAnalyticValueCode = (text: string): string => text.replaceAll('~', '')

export interface AnalyticValueFormInit {
  analytic: Analytic
  value?: AnalyticValue
  // Родитель нового значения
  parentId?: string
}

// Состояние и отправка формы значения аналитики (создание, если value не задано). items - значения той же аналитики
export function useAnalyticValueForm(init: AnalyticValueFormInit, items: () => readonly AnalyticValue[]) {
  const {language} = useI18n()
  const dialogs = useDialogs()
  const shell = useShell()
  const edited = init.value
  const tr = (key: string, params?: MessageParams): string => translate(language.value, key, params)

  // Родителем может быть значение той же аналитики, кроме самого значения и его поддерева
  const parentOptions = computed<PickerOption[]>(() => valueChoices(parentCandidates(items(), edited?.id), shell.codeSeparator.value))

  const initialParent = edited ? edited.parent_id : (init.parentId ?? '0')
  const parentValue = ref(isTopId(initialParent) ? '' : initialParent)
  const codeValue = ref(edited?.code ?? '')
  const nameValue = ref(edited?.name ?? '')
  const busy = ref(false)

  const {clear, editable, errors, generalError, violations} = useViolations(FIELD_MAP, () => language.value)
  const parent = editable(parentValue, 'parent')
  const code = editable(codeValue, 'code', limitAnalyticValueCode)
  const name = editable(nameValue, 'name')

  // Полный код только для чтения: полный код родителя (или код аналитики) и сегмент через разделитель БД; окончательный назначает backend
  const fullCode = computed(() => {
    const segment = codeValue.value.trim()
    const p = items().find((v) => v.id === parentValue.value)
    return `${p ? valueCode(p, shell.codeSeparator.value) : init.analytic.code}${shell.codeSeparator.value}${segment}`
  })

  // id сохраненного значения или undefined (нарушения показаны у полей либо показана ошибка)
  async function submit(): Promise<string | undefined> {
    if (busy.value) return undefined
    busy.value = true
    try {
      const input = {analytic_id: init.analytic.id, parent_id: parentValue.value || '0', code: codeValue.value.trim(), name: nameValue.value.trim()}
      const result = edited
        ? await analyticService.updateAnalyticValue({id: edited.id, value: input})
        : await analyticService.createAnalyticValue(input)
      violations.value = result.violations
      if (result.violations.length > 0) return undefined
      bumpRevision('analyticValues')
      return result.value?.id ?? edited?.id
    } catch (err) {
      dialogs.showError(err)
      return undefined
    } finally {
      busy.value = false
    }
  }

  return {parent, code, name, fullCode, parentOptions, busy, errors, generalError, tr, clear, submit}
}
