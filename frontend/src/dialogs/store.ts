import {ref} from 'vue'
import {t} from '@/i18n'

export interface MessageState {
  title: string
  text: string
}

const message = ref<MessageState | null>(null)
const aboutOpen = ref(false)
const createDbOpen = ref(false)
const settingsOpen = ref(false)

function errorText(err: unknown): string {
  return err instanceof Error ? err.message : String(err)
}

// Общее состояние диалогов: сообщение (ошибки), "О программе", создание БД и параметры БД
export function useDialogs() {
  return {
    message,
    aboutOpen,
    createDbOpen,
    settingsOpen,
    showMessage(title: string, text: string): void {
      message.value = {title, text}
    },
    showError(err: unknown): void {
      message.value = {title: t('dialog.error.title'), text: errorText(err)}
    },
    closeMessage(): void {
      message.value = null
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
  }
}
