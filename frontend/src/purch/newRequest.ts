import {ref} from 'vue'

// Запрос на создание закупки от команды реестра (меню, панель): вкладка закупок, открывшись или уже будучи открытой, забирает его и открывает редактор
export interface PurchNewRequest {
  seq: number
}

export const purchNewRequest = ref<PurchNewRequest | null>(null)
let seq = 0

export function postPurchNewRequest(): void {
  purchNewRequest.value = {seq: ++seq}
}
