import {ref} from 'vue'
import {t} from '@/i18n'

export interface MessageState {
  title: string
  text: string
}

const message = ref<MessageState | null>(null)
const aboutOpen = ref(false)

function errorText(err: unknown): string {
  return err instanceof Error ? err.message : String(err)
}

// Общее состояние диалогов: сообщение (ошибки, "не реализовано") и "О программе"
export function useDialogs() {
  return {
    message,
    aboutOpen,
    showMessage(title: string, text: string): void {
      message.value = {title, text}
    },
    showError(err: unknown): void {
      message.value = {title: t('dialog.error.title'), text: errorText(err)}
    },
    showNotImplemented(): void {
      message.value = {title: t('dialog.not_implemented.title'), text: t('dialog.not_implemented.text')}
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
  }
}
