import {ref} from 'vue'
import type {EnumCode} from '@/enums/codes'
import {t} from '@/i18n'
import type {RecountPreset} from '@/recount/recountForm'

export interface MessageState {
  title: string
  text: string
}

// Запрос подтверждения: диалог отвечает через answerConfirm
export interface ConfirmState {
  title: string
  text: string
  confirmLabel?: string
  resolve: (ok: boolean) => void
}

const message = ref<MessageState | null>(null)
const confirm = ref<ConfirmState | null>(null)
const aboutOpen = ref(false)
const createDbOpen = ref(false)
const settingsOpen = ref(false)
const ratesOpen = ref(false)
const currenciesOpen = ref(false)
const locationsOpen = ref(false)
const unitsOpen = ref(false)
const itemsOpen = ref(false)
const salaryAccountsOpen = ref(false)
const analyticsOpen = ref(false)
const analyticValuesOpen = ref(false)
const analyticSetsOpen = ref(false)
// Открытое окно пересчета остатков: какие пересчеты отмечены при открытии, или null
const recountPreset = ref<RecountPreset | null>(null)
// Открытое окно правки перечисления: код перечисления или null
const enumCode = ref<EnumCode | null>(null)

// Окно справочника, открытое для выбора записи: units - единицы измерения, currencies - валюты,
// itemGroups - группы номенклатуры, items - сама номенклатура, locations - места хранения, accounts - счета учета,
// salaryAccounts - начисления и удержания по зарплате, analyticValues - значения аналитики (какой - в context запроса),
// analyticSets - комбинация (набор) значений аналитик: окно ввода значения по каждой аналитике (analytics/AnalyticSetPickDialog.vue),
// itemLots - партии FIFO номенклатуры строки операции (параметры - в context запроса, itemlots/itemLotsList.ts encodeLotPickContext;
// itemlots/ItemLotPickDialog.vue)
export type PickKind = 'units' | 'currencies' | 'itemGroups' | 'items' | 'locations' | 'accounts' | 'salaryAccounts' | 'analyticValues' | 'analyticSets' | 'itemLots'

// Запрос выбора: окно показывается поверх всех остальных; resolve получает id записи или null (окно закрыто без выбора)
export interface PickRequest {
  key: number
  kind: PickKind
  // Параметр окна выбора: для analyticValues - id аналитики, значения которой показываются; для analyticSets - id текущего набора поля;
  // для itemLots - JSON параметров окна: номенклатура, склад и операция строки
  context?: string
  resolve: (id: string | null) => void
}

// Стек запросов: из окна выбора можно открыть следующее (например, из редактора внутри него)
const pickers = ref<PickRequest[]>([])
let pickKey = 0

function errorText(err: unknown): string {
  return err instanceof Error ? err.message : String(err)
}

// Общее состояние диалогов: сообщение (ошибки), подтверждение, "О программе", создание БД, параметры БД, курсы валют, справочники валют, мест хранения, единиц измерения и номенклатуры
export function useDialogs() {
  return {
    message,
    confirm,
    aboutOpen,
    createDbOpen,
    settingsOpen,
    ratesOpen,
    currenciesOpen,
    locationsOpen,
    unitsOpen,
    itemsOpen,
    salaryAccountsOpen,
    analyticsOpen,
    analyticValuesOpen,
    analyticSetsOpen,
    enumCode,
    recountPreset,
    pickers,
    // Открыт ли какой-либо диалог (горячие клавиши вкладок при этом не работают)
    anyOpen(): boolean {
      return (
        aboutOpen.value || createDbOpen.value || settingsOpen.value || ratesOpen.value || currenciesOpen.value ||
        locationsOpen.value || unitsOpen.value || itemsOpen.value || salaryAccountsOpen.value || analyticsOpen.value ||
        analyticValuesOpen.value || analyticSetsOpen.value || !!enumCode.value || !!recountPreset.value || pickers.value.length > 0 || !!message.value || !!confirm.value
      )
    },
    // Открывает окно справочника в режиме выбора; результат - id выбранной записи или null, если окно закрыли без выбора.
    // Обычное открытие окна (из меню) это не затрагивает: окна выбора выводятся отдельным слоем поверх остальных
    pick(kind: PickKind, context?: string): Promise<string | null> {
      return new Promise((resolve) => {
        pickers.value = [...pickers.value, {key: ++pickKey, kind, context, resolve}]
      })
    },
    finishPick(key: number, id: string | null): void {
      const request = pickers.value.find((p) => p.key === key)
      if (!request) return
      pickers.value = pickers.value.filter((p) => p.key !== key)
      request.resolve(id)
    },
    showMessage(title: string, text: string): void {
      message.value = {title, text}
    },
    showError(err: unknown): void {
      message.value = {title: t('dialog.error.title'), text: errorText(err)}
    },
    closeMessage(): void {
      message.value = null
    },
    // Спрашивает подтверждение; true - пользователь согласился. Повторный запрос отменяет предыдущий
    askConfirm(title: string, text: string, confirmLabel?: string): Promise<boolean> {
      confirm.value?.resolve(false)
      return new Promise((resolve) => {
        confirm.value = {title, text, confirmLabel, resolve}
      })
    },
    answerConfirm(ok: boolean): void {
      const pending = confirm.value
      confirm.value = null
      pending?.resolve(ok)
    },
    openAbout(): void {
      aboutOpen.value = true
    },
    closeAbout(): void {
      aboutOpen.value = false
    },
    openCreateDatabase(): void {
      createDbOpen.value = true
    },
    closeCreateDatabase(): void {
      createDbOpen.value = false
    },
    openSettings(): void {
      settingsOpen.value = true
    },
    closeSettings(): void {
      settingsOpen.value = false
    },
    openRates(): void {
      ratesOpen.value = true
    },
    closeRates(): void {
      ratesOpen.value = false
    },
    openCurrencies(): void {
      currenciesOpen.value = true
    },
    closeCurrencies(): void {
      currenciesOpen.value = false
    },
    openLocations(): void {
      locationsOpen.value = true
    },
    closeLocations(): void {
      locationsOpen.value = false
    },
    openUnits(): void {
      unitsOpen.value = true
    },
    closeUnits(): void {
      unitsOpen.value = false
    },
    openItems(): void {
      itemsOpen.value = true
    },
    closeItems(): void {
      itemsOpen.value = false
    },
    openSalaryAccounts(): void {
      salaryAccountsOpen.value = true
    },
    closeSalaryAccounts(): void {
      salaryAccountsOpen.value = false
    },
    openAnalytics(): void {
      analyticsOpen.value = true
    },
    closeAnalytics(): void {
      analyticsOpen.value = false
    },
    openAnalyticValues(): void {
      analyticValuesOpen.value = true
    },
    closeAnalyticValues(): void {
      analyticValuesOpen.value = false
    },
    openAnalyticSets(): void {
      analyticSetsOpen.value = true
    },
    closeAnalyticSets(): void {
      analyticSetsOpen.value = false
    },
    openRecount(preset: RecountPreset): void {
      recountPreset.value = preset
    },
    closeRecount(): void {
      recountPreset.value = null
    },
    openEnum(code: EnumCode): void {
      enumCode.value = code
    },
    closeEnum(): void {
      enumCode.value = null
    },
  }
}
