import {ref} from 'vue'
import type {Analytic} from '@/api/gen/analytic'
import {analyticService} from '@/api/rpc'
import {bumpRevision} from '@/catalog/revisions'
import {useDialogs} from '@/dialogs/store'
import {useViolations} from '@/dialogs/violations'
import {type MessageParams, translate, useI18n} from '@/i18n'

export type AnalyticFieldName = 'code' | 'name'

// Соответствие поля нарушения (backend) полю формы
const FIELD_MAP: Record<string, AnalyticFieldName> = {code: 'code', name: 'name'}

// Состояние и отправка формы аналитики (создание, если analytic не задана); без привязки к компоненту
export function useAnalyticForm(edited: Analytic | undefined) {
  const {language} = useI18n()
  const dialogs = useDialogs()
  const tr = (key: string, params?: MessageParams): string => translate(language.value, key, params)

  const codeValue = ref(edited?.code ?? '')
  const nameValue = ref(edited?.name ?? '')
  const checkHierarchy = ref(edited?.check_hierarchy ?? false)
  const busy = ref(false)

  const {clear, editable, errors, generalError, violations} = useViolations(FIELD_MAP, () => language.value)
  const code = editable(codeValue, 'code')
  const name = editable(nameValue, 'name')

  // id сохраненной аналитики или undefined (нарушения показаны у полей либо показана ошибка)
  async function submit(): Promise<string | undefined> {
    if (busy.value) return undefined
    busy.value = true
    try {
      const input = {code: codeValue.value.trim(), name: nameValue.value.trim(), check_hierarchy: checkHierarchy.value}
      const result = edited
        ? await analyticService.updateAnalytic({id: edited.id, analytic: input})
        : await analyticService.createAnalytic(input)
      violations.value = result.violations
      if (result.violations.length > 0) return undefined
      // Смена кода меняет полные коды значений
      bumpRevision('analytics', 'analyticValues')
      return result.analytic?.id ?? edited?.id
    } catch (err) {
      dialogs.showError(err)
      return undefined
    } finally {
      busy.value = false
    }
  }

  return {code, name, checkHierarchy, busy, errors, generalError, tr, clear, submit}
}
