import {ref} from 'vue'

// Запрос на создание журнала от команды реестра (меню, панель): вкладка складских журналов, открывшись или уже будучи открытой, забирает его и открывает редактор
export interface InventNewRequest {
  operation: string
  seq: number
}

export const inventNewRequest = ref<InventNewRequest | null>(null)
let seq = 0

export function postInventNewRequest(operation: string): void {
  inventNewRequest.value = {operation, seq: ++seq}
}
