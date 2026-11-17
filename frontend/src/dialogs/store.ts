import {ref} from 'vue'
import {t} from '@/i18n'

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
const counterpartiesOpen = ref(false)

function errorText(err: unknown): string {
  return err instanceof Error ? err.message : String(err)
}

// Общее состояние диалогов: сообщение (ошибки), подтверждение, "О программе", создание БД, параметры БД, курсы валют, справочники валют и контрагентов
export function useDialogs() {
  return {
    message,
    confirm,
    aboutOpen,
    createDbOpen,
    settingsOpen,
    ratesOpen,
    currenciesOpen,
    counterpartiesOpen,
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
    openCounterparties(): void {
      counterpartiesOpen.value = true
    },
    closeCounterparties(): void {
      counterpartiesOpen.value = false
    },
  }
}
