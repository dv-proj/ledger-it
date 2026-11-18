import type {ItemGroup} from '@/api/gen/itemgroup'
import type {PickerOption} from '@/components/PickerSelect.vue'

/** Полный код в тексте: разделитель сегментов "~" с сервера заменяется разделителем кодов БД. */
export const fullCodeText = (fullCode: string, separator: string): string => fullCode.split('~').join(separator)

/** Группы для выбора в списке-дереве: порядок сервера, отступ по уровню, подпись - полный код, пояснение - название. */
export function groupOptions(groups: readonly ItemGroup[], separator: string): PickerOption[] {
  return groups.map((g) => ({value: g.id, level: g.level, label: fullCodeText(g.full_code, separator), detail: g.name}))
}
